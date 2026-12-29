// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package grpcsender

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/test/bufconn"

	"github.com/yhgrwav/leettest/pkg/descriptor"
)

// authorityOf records the :authority of every call it serves.
type authorityOf struct {
	grpc_health_v1.UnimplementedHealthServer

	mu    sync.Mutex
	calls []string
}

func (a *authorityOf) Check(ctx context.Context, _ *grpc_health_v1.HealthCheckRequest) (
	*grpc_health_v1.HealthCheckResponse, error,
) {
	md, _ := metadata.FromIncomingContext(ctx)

	a.mu.Lock()
	a.calls = append(a.calls, strings.Join(md.Get(":authority"), ","))
	a.mu.Unlock()

	return &grpc_health_v1.HealthCheckResponse{}, nil
}

func (a *authorityOf) seen(t *testing.T) []string {
	t.Helper()

	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.calls) == 0 {
		t.Fatal("the target served no call")
	}

	out := make([]string, len(a.calls))
	copy(out, a.calls)

	return out
}

// countingDialer returns options that dial on a bufconn of their own and a count
// of the dials reached: an option refused before any dial must leave it at zero.
// The sender under these options reaches no server, so the tests that use it only
// ever ask whether a dial happened.
func countingDialer(opts Options) (counted Options, dials func() int) {
	var n atomic.Int64

	lis := bufconn.Listen(1024 * 1024)
	opts.DialOptions = []grpc.DialOption{grpc.WithContextDialer(
		func(ctx context.Context, _ string) (net.Conn, error) {
			n.Add(1)

			return lis.DialContext(ctx)
		},
	)}

	return opts, func() int { return int(n.Load()) }
}

// Ground: contract — Options.Authority is the one :authority of the whole
// sender, whatever the target resolves to; the address dialed stays the
// target's. Mutation "drop the override in connect" turns it red.
func TestAuthority_SetsThePseudoHeaderOfOneConnection(t *testing.T) {
	target := &authorityOf{}
	opts := listen(t, target)
	opts.Target = "passthrough:///127.0.0.1:443"
	opts.Authority = "orders.example.test:8443"

	sender := connected(t, opts)
	for range 2 {
		if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
			t.Fatalf("send: %v", err)
		}
	}

	for _, got := range target.seen(t) {
		if got != "orders.example.test:8443" {
			t.Errorf(":authority = %q, want orders.example.test:8443", got)
		}
	}
}

// Ground: contract — without an override the :authority stays the target's own,
// so a run that never sets the key is untouched.
func TestAuthority_LeftOutKeepsTheTargetName(t *testing.T) {
	target := &authorityOf{}
	opts := listen(t, target)
	opts.Target = "passthrough:///127.0.0.1:443"

	sender := connected(t, opts)
	if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
		t.Fatalf("send: %v", err)
	}

	if got := target.seen(t)[0]; got != "127.0.0.1:443" {
		t.Errorf(":authority = %q, want the target's address 127.0.0.1:443", got)
	}
}

// Ground: contract — one value applies to the whole sender: every connection of
// a pool carries it, none keeps the address it dials. Mutation "ignore the
// override on a pool member" turns it red.
func TestAuthority_EveryPoolMemberCarriesIt(t *testing.T) {
	const host = "leettest.test"

	bs := pair(t, slowTarget{}, nil, nil)
	sender := mustConnect(t, 2, bs, Options{Target: host + ":443", Authority: "orders.example.test:8443"})

	for range 4 {
		if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
			t.Fatalf("send: %v", err)
		}
	}

	for _, b := range bs {
		seen := b.seenAuthorities()
		if len(seen) == 0 {
			t.Fatalf("%s saw no call", b.addr)
		}

		for _, a := range seen {
			if a != "orders.example.test:8443" {
				t.Errorf("%s saw :authority %q, want orders.example.test:8443", b.addr, a)
			}
		}
	}
}

// Ground: contract — the override replaces the name the sender would have kept
// for a resolved pool, and a target with a scheme keeps its dial semantics: the
// override is a header only, never an address. An unresolvable virtual host must
// still connect, which is how a wrong dial destination shows up here.
func TestAuthority_ASchemeTargetIsDialledAsGivenWithTheOverride(t *testing.T) {
	target := &authorityOf{}
	opts := listen(t, target)
	opts.Target = "passthrough:///127.0.0.1:443"
	opts.Authority = "nowhere.invalid"

	var looked []string

	opts.Lookup = func(_ context.Context, t string) ([]string, error) {
		looked = append(looked, t)

		return nil, errors.New("the test refuses to look anything up")
	}

	sender := connected(t, opts)
	if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
		t.Fatalf("send: %v", err)
	}

	if got := target.seen(t)[0]; got != "nowhere.invalid" {
		t.Errorf(":authority = %q, want nowhere.invalid", got)
	}
	if len(looked) != 0 {
		t.Errorf("lookup asked for %v, want nothing: the override is never resolved", looked)
	}
}

// Ground: contract — a pool over a target with a scheme dials it as written and
// still carries the override on every connection.
func TestAuthority_APoolOverASchemeTargetCarriesIt(t *testing.T) {
	target := &authorityOf{}
	opts := listen(t, target)
	opts.Target = "passthrough:///127.0.0.1:443"
	opts.Connections = 2
	opts.Authority = "orders.example.test:8443"

	sender := connected(t, opts)
	for range 4 {
		if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
			t.Fatalf("send: %v", err)
		}
	}

	for _, got := range target.seen(t) {
		if got != "orders.example.test:8443" {
			t.Errorf(":authority = %q, want orders.example.test:8443", got)
		}
	}
}

// Ground: contract — a reconnect goes to the same address with the same
// :authority: the override belongs to the sender, not to one transport.
func TestAuthority_AReconnectKeepsIt(t *testing.T) {
	bs := pair(t, slowTarget{}, nil, nil)
	sender := mustConnect(t, 2, bs, Options{Target: name, Authority: "orders.example.test:8443"})

	if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
		t.Fatalf("send: %v", err)
	}

	before := len(bs[0].seenAuthorities())
	bs[0].lis.cut()

	// A connection that lost its transport dials again with the next call it is
	// given; wait until the backend serves a call on the new one.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	for ctx.Err() == nil {
		reconnected, _ := sender.Connections()
		if reconnected.Reconnects >= 1 && len(bs[0].seenAuthorities()) > before {
			break
		}

		// The answer is not the point: the call is what makes it dial.
		_, _ = sender.Send(ctx, request(time.Now()))

		time.Sleep(time.Millisecond)
	}

	if ctx.Err() != nil {
		t.Fatal("the backend served no call after the cut")
	}

	for _, a := range bs[0].seenAuthorities() {
		if a != "orders.example.test:8443" {
			t.Errorf(":authority = %q, want orders.example.test:8443 before and after the reconnect", a)
		}
	}
}

// Ground: contract — reflection goes over the same connection and carries the
// override too, so an ingress that routes by :authority serves the schema the
// load will be sent through.
func TestAuthority_ReflectionGoesThroughIt(t *testing.T) {
	const route = "orders.example.test:8443"

	lis := bufconn.Listen(1024 * 1024)
	var (
		mu   sync.Mutex
		seen []string
	)

	srv := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any,
		_ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error,
	) {
		md, _ := metadata.FromIncomingContext(ctx)

		mu.Lock()
		seen = append(seen, md.Get(":authority")...)
		mu.Unlock()

		return next(ctx, req)
	}), grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream,
		_ *grpc.StreamServerInfo, next grpc.StreamHandler,
	) error {
		md, _ := metadata.FromIncomingContext(stream.Context())

		mu.Lock()
		seen = append(seen, md.Get(":authority")...)
		mu.Unlock()

		return next(srv, stream)
	}))
	grpc_health_v1.RegisterHealthServer(srv, &authorityOf{})
	reflection.Register(srv)

	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	opts := listen(t, &authorityOf{})
	opts.Target = "passthrough:///bufnet"
	opts.Authority = route
	opts.DialOptions = []grpc.DialOption{grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return lis.DialContext(ctx)
	})}

	sender := New(opts)
	t.Cleanup(func() { _ = sender.Close() })

	if err := sender.Connect(bounded(t)); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
		t.Fatalf("send: %v", err)
	}

	if _, err := descriptor.NewReflectionResolver(sender.Conn()).Resolve(bounded(t), "grpc.health.v1.Health/Check"); err != nil {
		t.Fatalf("reflection over the overridden connection: %v", err)
	}

	mu.Lock()
	got := slices.Clone(seen)
	mu.Unlock()

	if len(got) < 2 {
		t.Fatalf("the server recorded %d authorities, want the call and the reflection stream", len(got))
	}

	for _, a := range got {
		if a != route {
			t.Errorf("the server saw :authority %q, want %q on every stream of the connection", a, route)
		}
	}
}

// Ground: contract — the override never selects the trusted identity: SNI and
// the name the certificate is checked against stay ServerName alone, so a
// certificate valid only for the route must fail.
func TestAuthority_TLSVerifiesServerNameAlone(t *testing.T) {
	routeCert, routePool := selfSignedFor(t, "orders.example.test")
	nameCert, namePool := selfSignedFor(t, "api.internal")

	for _, tt := range []struct {
		name   string
		server tls.Certificate
		pool   *x509.CertPool
		wantOK bool
	}{
		{"the route certificate is not enough", routeCert, routePool, false},
		{"server_name verifies, the route only routes", nameCert, namePool, true},
	} {
		for _, connections := range []int{1, 2} {
			t.Run(tt.name, func(t *testing.T) {
				var sni atomic.Value

				target := &authorityOf{}
				opts := listen(t, target, grpc.Creds(credentials.NewTLS(&tls.Config{
					MinVersion: tls.VersionTLS12,
					GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
						sni.Store(hello.ServerName)

						return &tt.server, nil
					},
				})))
				opts.Target = "passthrough:///127.0.0.1:443"
				opts.TLS = true
				opts.Connections = connections
				opts.RootCAs = tt.pool
				opts.ServerName = "api.internal"
				opts.Authority = "orders.example.test:8443"

				sender := New(opts)
				t.Cleanup(func() { _ = sender.Close() })

				err := sender.Connect(bounded(t))
				if got := sni.Load(); got != "api.internal" {
					t.Errorf("SNI = %v, want api.internal", got)
				}
				if tt.wantOK {
					if err != nil {
						t.Fatalf("connect: %v", err)
					}
					if _, sendErr := sender.Send(bounded(t), request(time.Now())); sendErr != nil {
						t.Fatalf("send: %v", sendErr)
					}
					if got := target.seen(t)[0]; got != "orders.example.test:8443" {
						t.Errorf(":authority = %q, want the route", got)
					}

					return
				}

				if err == nil {
					t.Fatal("connect accepted a certificate for the route alone")
				}

				if !strings.Contains(err.Error(), "not api.internal") {
					t.Errorf("connect error %q, want it to check the certificate against server_name", err)
				}
			})
		}
	}
}

// Ground: contract — an override under TLS without an explicit server_name is
// refused before any dial: silently trusting the route would be a verification
// switch the user never asked for.
func TestAuthority_TLSNeedsAnExplicitServerNameBeforeAnyDial(t *testing.T) {
	target := &authorityOf{}
	opts := listen(t, target)
	opts.Target = "passthrough:///127.0.0.1:443"
	opts.TLS = true
	opts.Authority = "orders.example.test:8443"

	counted, count := countingDialer(opts)
	opts = counted

	sender := New(opts)
	t.Cleanup(func() { _ = sender.Close() })

	if err := sender.Connect(bounded(t)); !errors.Is(err, ErrAuthorityNeedsServerName) {
		t.Fatalf("connect: %v, want ErrAuthorityNeedsServerName", err)
	}
	if n := count(); n != 0 {
		t.Errorf("the refused option dialed %d times, want zero", n)
	}
}

// Ground: contract — pkg/grpcsender is a library API: an invalid authority
// fails Connect as its own error, naming nothing but the reason, before dialing.
func TestAuthority_InvalidIsRefusedBeforeAnyDial(t *testing.T) {
	for _, bad := range []string{
		"http://orders.example.test", "user@orders.example.test", "orders.example.test/path",
		"orders.example.test?q=1", "orders.example.test#f", "orders.example.test:", ":8443",
		"orders..test", "-orders.test", "orders-.test", strings.Repeat("a", 64) + ".test",
		"[::1]x", "[127.0.0.1]", "[fe80::1%eth0]", "orders.example.test:0", "orders.example.test:65536",
		"orders.example.test: 8443", "orders.example.test\r\nx", "\x00orders", "::1",
		"256.0.0.1", "127.1", "1.2.3.4.5", "01.2.3.4:80",
	} {
		t.Run(bad, func(t *testing.T) {
			target := &authorityOf{}
			opts := listen(t, target)
			opts.Authority = bad

			counted, count := countingDialer(opts)
			opts = counted

			sender := New(opts)
			t.Cleanup(func() { _ = sender.Close() })

			if err := sender.Connect(bounded(t)); !errors.Is(err, ErrInvalidAuthority) {
				t.Fatalf("connect: %v, want ErrInvalidAuthority", err)
			}
			if n := count(); n != 0 {
				t.Errorf("the refused authority dialed %d times, want zero", n)
			}
		})
	}
}

// Ground: contract — the grammar accepts what HTTP/2 can carry as an authority:
// DNS labels, IPv4, bracketed IPv6, each with or without a port at the
// boundaries 1 and 65535.
func TestAuthority_GoodNamesAreAccepted(t *testing.T) {
	for _, good := range []string{
		"orders.example.test", "orders.example.test:8443", "a", "a-b.test", "xn--80ak6aa92e.test",
		"127.0.0.1", "127.0.0.1:1", "127.0.0.1:65535", "[::1]", "[::1]:443", "[2001:db8::1]:8443",
		strings.Repeat("a", 63) + ".test",
	} {
		t.Run(good, func(t *testing.T) {
			target := &authorityOf{}
			opts := listen(t, target)
			opts.Target = "passthrough:///127.0.0.1:443"
			opts.Authority = good

			sender := connected(t, opts)
			if _, err := sender.Send(bounded(t), request(time.Now())); err != nil {
				t.Fatalf("send: %v", err)
			}

			if got := target.seen(t)[0]; got != good {
				t.Errorf(":authority = %q, want %q", got, good)
			}
		})
	}
}
