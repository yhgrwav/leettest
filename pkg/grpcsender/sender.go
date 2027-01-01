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
	"fmt"
	"io"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding/gzip"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/internal/authority"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// rawCall moves bytes through a call untouched, with no size check: the
// connection probe's. Calls of the run use Sender.call. Both are set per call,
// not on the connection: reflection shares the connection and needs the proto
// codec. A ready slice passed with ... costs no allocation per call, a fresh
// variadic one escapes to the heap.
var rawCall = []grpc.CallOption{grpc.ForceCodec(rawCodec{})}

// DefaultIdleTimeout is the idle timeout the sender passes to grpc-go when
// Options.IdleTimeout is 0: grpc-go's own 30 minutes, said out loud so that
// our own idle close is told from the other side's.
const DefaultIdleTimeout = 30 * time.Minute

// defaultIdle is DefaultIdleTimeout as the sender reads it; a variable only so
// a test can shorten it.
var defaultIdle = DefaultIdleTimeout

var (
	ErrNotConnected = errors.New("sender is not connected, call Connect before the run")
	ErrClosed       = errors.New("sender is closed")
	// ErrMaxResponseOutOfRange is a MaxResponseBytes grpc-go cannot hold: its
	// limits are int32.
	ErrMaxResponseOutOfRange = errors.New("max response size must be between 0 and 2147483647 bytes")
	// ErrClosedAfterHandshake is a target that completed the TLS handshake and
	// closed before its first SETTINGS: under TLS 1.3 that is how a refused
	// client certificate looks from the client.
	ErrClosedAfterHandshake = errors.New("the target closed the connection right after the TLS handshake; " +
		"it may require a client certificate or refuse the one given")
	// ErrIdleShorterThanConnect is an IdleTimeout shorter than the time
	// Connect has: the idle timer would cut the first dial before it ends.
	ErrIdleShorterThanConnect = errors.New("idle timeout is shorter than the time to connect")
	// ErrInvalidAuthority is an Options.Authority that cannot be an HTTP/2
	// :authority: not a host, nor a host with a port. Connect refuses it before
	// any dial, and the message does not print the value.
	ErrInvalidAuthority = errors.New("invalid authority: must be a host name, an IPv4 or a bracketed IPv6 address, optionally with a port")
	// ErrAuthorityNeedsServerName is an Options.Authority under TLS with no
	// Options.ServerName: which certificate to trust stays ServerName's decision.
	ErrAuthorityNeedsServerName = errors.New("an authority override needs ServerName when TLS is on: the certificate is checked against ServerName alone")
)

// Options describes the target and how to reach it.
type Options struct {
	// Target is the address to dial, as host:port.
	Target string
	// TLS turns on transport credentials; without it the connection is
	// insecure, which is the usual case for a service behind a mesh.
	TLS bool
	// RequestID adds a fresh x-request-id to each logical workload RPC.
	// Custom DialOptions and credentials must not add the same header.
	// It uses the padding next to TLS; no per-call structures are changed.
	RequestID bool
	// SlowestCalls captures raw transport evidence only when explicitly enabled.
	SlowestCalls bool
	// RootCAs verifies the target under TLS; nil means the system pool.
	RootCAs *x509.CertPool
	// Certificates are presented to a target that asks for a client
	// certificate (mutual TLS). Used only with TLS.
	Certificates []tls.Certificate
	// ServerName is checked against the target's certificate and sent as SNI
	// instead of the host in Target; :authority stays Target's. Used only with
	// TLS.
	ServerName string
	// Authority replaces the HTTP/2 :authority of every call, for a target
	// reached by an address whose name an ingress does not route on. It is a
	// header only: nothing here resolves or dials it, and the address, the
	// connection count and what TLS verifies stay as Options describes them —
	// ServerName alone decides which certificate is trusted. Empty keeps
	// :authority the host of Target.
	//
	// It must be a host name, an IPv4 literal or a bracketed IPv6 literal with
	// an optional port from 1 to 65535; Connect refuses anything else before it
	// dials. Under TLS it is refused without ServerName: trusting the override
	// would decide the certificate silently. A grpc.WithAuthority in DialOptions
	// wins over it.
	Authority string
	// Metadata is sent with every call, such as authorization or x-api-key.
	// Keys must already be lowercase; nil adds nothing to a call. A user-agent
	// is sent as the connection's user-agent, the value first and grpc-go's
	// own name after it. Keys the transport writes itself (content-type, te)
	// and the connection-specific ones HTTP/2 forbids are not checked here:
	// pkg/config refuses them.
	Metadata map[string]string
	// MetadataRefresh reads the metadata again every Every during the run, for a
	// token in a file that is rewritten. nil keeps Metadata as it is, with
	// nothing added to a call or to the process.
	MetadataRefresh *MetadataRefresh
	// MaxResponseBytes raises or lowers the largest reply a call accepts;
	// 0 keeps grpc-go's default of 4 MiB, above math.MaxInt32 fails Connect.
	// A larger reply fails the call as a bad response with
	// ErrResponseTooLarge. A call in flight may buffer up to twice this.
	MaxResponseBytes int
	// IdleTimeout closes the connection after this long without calls
	// (grpc.WithIdleTimeout); 0 passes DefaultIdleTimeout, grpc-go's own
	// default, so that our close is told from the other side's; the default is
	// not checked below. Connect refuses one set shorter than the time its ctx
	// leaves it, or set without a deadline: the idle timer would cut the first
	// dial before it ends, and Connect would hang to its deadline. An idle
	// timeout given in DialOptions is not seen by this check; with both set,
	// this one is applied after DialOptions and wins.
	IdleTimeout time.Duration
	// Keepalive passes grpc.WithKeepaliveParams to every load connection when
	// set; nil adds nothing: no observer, no timer, no per-call branch, exactly
	// the behaviour of a sender without it. Only Time, Timeout and
	// PermitWithoutStream go on the wire; a server_min_time hint is a local
	// validation bound (pkg/config), never a dial option. Reflection shares the
	// first connection, so its transport pings too; deadlines and the proto
	// codec are untouched. Applied after DialOptions, like an explicit
	// IdleTimeout: with both set, this one wins. A peer that refuses the ping
	// policy answers GOAWAY ENHANCE_YOUR_CALM "too_many_pings";
	// KeepaliveRejected reports whether that was read.
	Keepalive *keepalive.ClientParameters
	// DialOptions are passed through for cases the fields above do not cover,
	// such as custom credentials or an in-process dialer in tests. Custom
	// transport credentials replace the sender's own, which read the stream
	// limit the target announces; Connections then reports nothing.
	//
	// The service config the target hands out through its resolver is
	// ignored: each connection of the sender is to one address, pick_first,
	// and with several addresses in DNS and one connection it loads that one
	// backend only: see Connections. A config given here with
	// grpc.WithDefaultServiceConfig still applies: that is the caller's own
	// choice, and the CLI offers none. With a load balancing policy other
	// than pick_first the connection lines and the "limited by the run"
	// verdict are wrong: they assume one address a connection.
	DialOptions []grpc.DialOption
	// Connections is how many connections the sender opens; 0 means 1. With one,
	// grpc-go's own resolver and pick_first take Target as they always did.
	// With two or more the sender resolves Target itself, once, and gives
	// connection i the address i mod M of the M it got: three connections over
	// two addresses are 2 + 1. It never looks the name up again, and a reconnect
	// goes to the same address. Calls take the connections in turn, whatever
	// their state: a slow, failed or full connection is not skipped, a skip
	// would be a hidden retry.
	//
	// Target must then be host:port. A Target with a scheme (dns:///host:443)
	// is not resolved by the sender: every connection dials it with its own
	// resolver and pick_first, so all of them may land on one backend. Behind a
	// name that resolves to an address that does not serve (localhost to ::1,
	// the server on 127.0.0.1 only) Connect fails and names the address.
	Connections int
	// Compression is "gzip" to compress every request body, empty for none.
	// One call option is built at Connect; empty adds nothing to a call.
	Compression string
	// DNSRefresh looks the target's name up again every Interval during the
	// run and moves the connections to the addresses it stands for now, one
	// slot at a time. nil keeps the addresses fixed, with nothing added to a
	// call or to the process. Only for two or more connections to a bare
	// hostname:port; anything else fails Connect with ErrDNSRefresh.
	DNSRefresh *DNSRefresh
	// Lookup resolves Target (host:port) to host:port addresses, in the order
	// to use them; none or an error fails Connect. nil resolves by DNS, each
	// address once, in the resolver's order. It is asked once, and only for two
	// or more connections and a Target that has no scheme and is no IP literal.
	//
	// With two or more connections connection i dials its address with
	// grpc.WithAuthority(Target), placed before DialOptions: :authority and
	// the name TLS verifies stay the one the user wrote. DialOptions may
	// replace it, but grpc-go refuses credentials of the caller's that carry a
	// ServerName other than Target (v1.84.0 clientconn.go:1958).
	Lookup func(ctx context.Context, target string) ([]string, error)
}

// Sender delivers calls to a real gRPC target.
type Sender struct {
	opts Options

	mu sync.RWMutex
	// conn is the first connection's, the one reflection goes through; nil
	// before Connect and after Close.
	conn   *grpc.ClientConn
	closed bool

	// link is the first connection, the only one with one connection.
	*link
	// links is every connection, the first among them, when there are two or
	// more; nil with one. resolved is the distinct addresses they go to.
	links    []*link
	resolved []string
	// next numbers the calls that pick among links.
	next atomic.Uint64
	// limit is the largest reply a call accepts, and call the options that
	// check it: both set by Connect.
	limit int
	call  []grpc.CallOption
	// meta is the metadata of every call when Options.MetadataRefresh asks for
	// it to be replaced, set by Connect and only then; nil means static.
	meta *dynamicMetadata
	// refresh is the goroutine that replaces it, started once the connections
	// are published; counters are its numbers, under a lock of their own.
	refresh  *refresher
	counters refreshCounters
	// creds are the transport credentials Connect built, kept so a DNS
	// refresh dials a replacement with the same ones.
	creds credentials.TransportCredentials
	// dns is the goroutine that looks the target's name up again and moves
	// the connections, started once they are published; dnsCounters are its
	// numbers, under a lock of their own.
	dns         *dnsRefresher
	dnsCounters dnsCounters
}

// checkIdle refuses an idle timeout shorter than the time ctx leaves Connect:
// equal or longer, Connect gives up first and the idle timer never cuts its
// dial.
func checkIdle(ctx context.Context, idle time.Duration) error {
	if idle <= 0 {
		return nil
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return fmt.Errorf("%w: idle timeout %v, but connect has no deadline; "+
			"set a connect timeout or drop the idle timeout", ErrIdleShorterThanConnect, idle)
	}
	if left := time.Until(deadline); idle < left {
		return fmt.Errorf("%w: idle timeout %v, connect timeout %v; "+
			"raise the idle timeout or shorten the connect timeout", ErrIdleShorterThanConnect, idle, ceilMillis(left))
	}

	return nil
}

// ceilMillis rounds d up to a whole millisecond: what is left of a timeout
// set in milliseconds reads back as that timeout while under 1ms has passed.
func ceilMillis(d time.Duration) time.Duration {
	if r := d % time.Millisecond; r > 0 {
		return d - r + time.Millisecond
	}

	return d
}

// defaultMaxResponse is grpc-go's own default, kept when no limit is given.
const defaultMaxResponse = 4 << 20

// New prepares a sender. It does not dial: the connection is established by
// Connect, before the run starts, so a wrong address fails immediately rather
// than a minute into the load.
func New(opts Options) *Sender {
	return &Sender{opts: opts, link: newLink("")}
}

// Connect establishes the connection and waits for it to become usable, so an
// unreachable target is reported before any load is scheduled rather than as a
// wall of failures once the run is under way.
//
// The first failed attempt is an error: a refused connection, a name that does
// not resolve, a failed handshake. ctx only bounds a target that neither
// answers nor refuses.
func (s *Sender) Connect(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrClosed
	}
	if s.conn != nil {
		return nil
	}

	if s.opts.SlowestCalls && !s.opts.RequestID {
		return ErrSlowestCallsRequiresRequestID
	}
	if s.opts.RequestID {
		// Freeze the opt-in static metadata at Connect too: the caller's
		// map must not inject a second request ID into a later call or dial.
		s.opts.Metadata = maps.Clone(s.opts.Metadata)
		for k := range s.opts.Metadata {
			if strings.EqualFold(k, requestIDHeader) {
				return ErrRequestIDConflict
			}
		}
	}

	// Before anything is dialled: a name that cannot route belongs to the run's
	// configuration, not to the target.
	if err := checkAuthority(s.opts.Authority, s.opts.TLS, s.opts.ServerName); err != nil {
		return err
	}

	creds := insecure.NewCredentials()
	if s.opts.TLS {
		creds = credentials.NewTLS(tlsConfig(s.opts))
	}

	limit := s.opts.MaxResponseBytes
	if limit == 0 {
		limit = defaultMaxResponse
	}
	if limit < 0 || limit > math.MaxInt32 {
		return fmt.Errorf("%w: %d", ErrMaxResponseOutOfRange, limit)
	}
	if err := checkIdle(ctx, s.opts.IdleTimeout); err != nil {
		return err
	}

	refresh, err := s.newRefresher()
	if err != nil {
		return err
	}

	dns, err := s.newDNSRefresher()
	if err != nil {
		return err
	}

	if refresh != nil {
		s.meta = refresh.meta
	}

	s.creds = creds

	if err = s.connect(ctx, creds, limit); err != nil {
		s.meta = nil

		return err
	}

	// Only now: a Connect that fails leaves no goroutine behind.
	if refresh != nil {
		s.refresh = refresh
		refresh.begin()
	}

	if dns != nil {
		s.dns = dns
		dns.begin()
	}

	return nil
}

// connect dials and publishes the connections.
func (s *Sender) connect(ctx context.Context, creds credentials.TransportCredentials, limit int) error {
	if s.opts.Connections > 1 {
		return s.connectMany(ctx, creds, limit)
	}

	conn, err := grpc.NewClient(s.opts.Target, s.dialOptions(s.link, creds, s.opts.Authority)...)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", s.opts.Target, err)
	}
	s.setLimit(limit)

	// Before conn.Connect, which starts grpc-go's idle timer: our idle count must
	// not start later than its timer (order, not tolerance).
	s.streams.idleFrom(time.Now())

	if err := waitReady(ctx, conn); err != nil {
		_ = conn.Close()

		if s.opts.TLS && s.tracker.handshookSilently() {
			return fmt.Errorf("connect to %s: %w: %w", s.opts.Target, ErrClosedAfterHandshake, err)
		}

		return fmt.Errorf("connect to %s: %w", s.opts.Target, err)
	}

	s.conn = conn
	s.start(s.link, conn)

	return nil
}

// setLimit sets the largest reply a call accepts and the options that check it.
func (s *Sender) setLimit(limit int) {
	s.limit = limit
	// Our codec refuses a reply over the limit; grpc-go's own limit is set
	// twice as high, so it only bounds the memory a reply can take. Past it
	// grpc-go refuses first, in words that also mean the target refused our
	// request. Per call rather than as the connection's default: a default
	// costs grpc-go an allocation per call to merge with these.
	s.call = []grpc.CallOption{
		grpc.ForceCodec(&rawCodec{limit: limit}),
		grpc.MaxCallRecvMsgSize(int(min(2*int64(limit), math.MaxInt32))),
	}
	if s.opts.Compression == gzip.Name {
		s.call = append(s.call, grpc.UseCompressor(gzip.Name))
	}
}

// dialOptions are the options of one connection: its own tracker and gauge,
// the same for every other. A non-empty name is the :authority, and the name
// TLS verifies unless ServerName is set; it is placed before the caller's
// DialOptions so theirs win.
func (s *Sender) dialOptions(l *link, creds credentials.TransportCredentials, name string) []grpc.DialOption {
	var gate *callGate
	if s.opts.DNSRefresh != nil {
		gate = &callGate{}
		l.dialled = gate
	}

	var calmRejected *atomic.Bool
	if s.opts.Keepalive != nil {
		calmRejected = l.calmRejected
	}

	dialOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(trackingCreds{
			TransportCredentials: creds, tracker: l.tracker, serverName: s.opts.ServerName,
			watch: l.closes, idle: s.idleTimeout(), gate: gate, calmRejected: calmRejected,
		}),
		grpc.WithStatsHandler(handler{streams: l.streams}),
		// A retry by a service config policy may follow an attempt the target
		// served, and would count one call for several. Transparent retries
		// stay: they follow only attempts the target never processed.
		grpc.WithDisableRetry(),
		// The target's service config would change what is measured: more
		// connections, a shorter deadline, calls held on a failed connection,
		// a reply limit of its own. See Options.DialOptions.
		grpc.WithDisableServiceConfig(),
	}
	perCall, userAgent, hasUserAgent := splitUserAgent(s.opts.Metadata)
	if hasUserAgent {
		// The transport writes user-agent itself; as per-RPC metadata it would
		// go out as a second field. The dial option puts the value first and
		// grpc-go's own name after it.
		dialOpts = append(dialOpts, grpc.WithUserAgent(userAgent))
	}
	switch {
	case s.meta != nil:
		// One object for every connection: a replacement reaches them all.
		dialOpts = append(dialOpts, grpc.WithPerRPCCredentials(s.meta))
	case len(perCall) > 0:
		// Per-RPC credentials rather than a context per call: gRPC attaches
		// them itself, and a run without metadata has nothing in the send path.
		dialOpts = append(dialOpts, grpc.WithPerRPCCredentials(staticMetadata(perCall)))
	}
	if name != "" {
		dialOpts = append(dialOpts, grpc.WithAuthority(name))
	}
	if s.opts.IdleTimeout == 0 {
		// Said out loud, before the caller's options so theirs win: our own idle
		// close is then told from the other side's.
		dialOpts = append(dialOpts, grpc.WithIdleTimeout(defaultIdle))
	}
	if gate != nil {
		dialOpts = append(dialOpts, grpc.WithChainUnaryInterceptor(gate.intercept(l)))
	}
	dialOpts = append(dialOpts, s.opts.DialOptions...)
	if s.opts.RequestID {
		// Only the opt-in connection has this interceptor. The regular Send
		// path and the context it creates stay exactly as before.
		if s.opts.SlowestCalls {
			dialOpts = append(dialOpts, grpc.WithChainUnaryInterceptor(attachRequestIDWithEvidence), grpc.WithStatsHandler(slowestStats{}))
		} else {
			dialOpts = append(dialOpts, grpc.WithChainUnaryInterceptor(attachRequestID))
		}
	}
	if s.opts.IdleTimeout > 0 {
		dialOpts = append(dialOpts, grpc.WithIdleTimeout(s.opts.IdleTimeout))
	}
	if s.opts.Keepalive != nil {
		// Only when configured: omitted adds no option at all. After the
		// caller's DialOptions, like an explicit IdleTimeout, so ours wins.
		dialOpts = append(dialOpts, grpc.WithKeepaliveParams(*s.opts.Keepalive))
	}

	return dialOpts
}

// checkAuthority refuses an authority override that cannot be an HTTP/2
// :authority, and one under TLS that would leave the certificate's name to
// chance. Nothing is resolved or dialled: name is only looked at. The value is
// never printed — it may hold a credential in the userinfo of what someone
// pasted — so the message says which field is wrong instead.
func checkAuthority(name string, tlsOn bool, serverName string) error {
	if name == "" {
		return nil
	}

	if !authority.Valid(name) {
		return fmt.Errorf("%w: check Authority", ErrInvalidAuthority)
	}

	if tlsOn && serverName == "" {
		return ErrAuthorityNeedsServerName
	}

	return nil
}

// idleTimeout is the idle timeout grpc-go runs with: the one set, else the
// default.
func (s *Sender) idleTimeout() time.Duration {
	if s.opts.IdleTimeout > 0 {
		return s.opts.IdleTimeout
	}

	return defaultIdle
}

// connectMany opens Options.Connections connections, one per address in turn,
// all at once, and returns when every one is ready; one failing closes them
// all. The connections are published only then.
func (s *Sender) connectMany(ctx context.Context, creds credentials.TransportCredentials, limit int) error {
	n := s.opts.Connections

	addrs, resolved, err := s.addresses(ctx, n)
	if err != nil {
		return err
	}

	// The name the user wrote stays the :authority and what TLS verifies,
	// though each connection dials an address. A target with a scheme has an
	// authority of its own. An override replaces either on every connection.
	scheme := hasScheme(s.opts.Target)
	name := s.poolName(scheme)

	links := make([]*link, n)
	conns := make([]*grpc.ClientConn, n)

	closeAll := func() {
		for _, conn := range conns {
			if conn != nil {
				_ = conn.Close()
			}
		}
	}

	for i := range links {
		links[i] = s.link
		if i > 0 {
			links[i] = newLink("")
		}
		links[i].address = addrs[i]

		dial := addrs[i]
		if !scheme {
			dial = "passthrough:///" + dial
		}

		conns[i], err = grpc.NewClient(dial, s.dialOptions(links[i], creds, name)...)
		if err != nil {
			closeAll()

			return fmt.Errorf("connect to %s: connection %d of %d to %s: %w", s.opts.Target, i+1, n, addrs[i], err)
		}
	}

	s.setLimit(limit)

	// Every connection is waited for, so that a start that fails has tried them
	// all: the error is the first failure heard, and ctx bounds the rest.
	var (
		wg     sync.WaitGroup
		once   sync.Once
		failed error
	)

	for i, conn := range conns {
		wg.Go(func() {
			// Before conn.Connect: see connect.
			links[i].streams.idleFrom(time.Now())

			if err := waitReady(ctx, conn); err != nil {
				once.Do(func() { failed = s.connectionError(links[i], i, n, err) })
			}
		})
	}

	wg.Wait()

	if failed != nil {
		closeAll()

		return failed
	}

	for i, l := range links {
		s.start(l, conns[i])
	}

	s.conn, s.links, s.resolved = conns[0], links, resolved

	return nil
}

// connectionError says which connection of n failed to come up and why.
func (s *Sender) connectionError(l *link, i, n int, cause error) error {
	if s.opts.TLS && l.tracker.handshookSilently() {
		cause = fmt.Errorf("%w: %w", ErrClosedAfterHandshake, cause)
	}

	return fmt.Errorf("connect to %s: connection %d of %d to %s: %w", s.opts.Target, i+1, n, l.address, cause)
}

// start makes conn the link's and begins to watch it.
func (s *Sender) start(l *link, conn *grpc.ClientConn) {
	l.client.Store(conn)
	l.gate = l.dialled

	// Recorded here, not by the watcher: the run starts the moment Connect
	// returns, before the watcher's goroutine may have run.
	l.ready.entered(time.Now())

	watchCtx, stop := context.WithCancel(context.Background())
	l.stopWatch, l.watched = stop, make(chan struct{})

	go l.watch(watchCtx, conn, l.watched)
}

// watch records the connection's changes of state from READY, which Connect
// has already recorded, until ctx ends or the connection shuts down.
func (l *link) watch(ctx context.Context, conn *grpc.ClientConn, done chan<- struct{}) {
	defer close(done)

	for state := connectivity.Ready; conn.WaitForStateChange(ctx, state); {
		state = conn.GetState()

		switch state {
		case connectivity.Shutdown:
			return
		case connectivity.Ready:
			l.ready.entered(time.Now())
		default:
			l.ready.left(time.Now())
		}
	}
}

// waitReady blocks until the connection is usable, the first attempt fails, or
// ctx runs out. Waiting past a failure would wait forever: grpc-go backs off and
// retries an unreachable target without end.
func waitReady(ctx context.Context, conn *grpc.ClientConn) error {
	conn.Connect()

	for {
		state := conn.GetState()

		switch state {
		case connectivity.Ready:
			return nil
		case connectivity.TransientFailure:
			if cause := transportCause(ctx, conn); cause != nil {
				return cause
			}

			continue
		case connectivity.Shutdown:
			return ErrClosed
		}

		if !conn.WaitForStateChange(ctx, state) {
			return ctx.Err()
		}
	}
}

// probeMethod is a path no service implements. The probe must not be able to
// do anything if it does reach a target.
const probeMethod = "/leettest.v0.Probe/DoesNotExist"

// transportCause asks the connection why it failed, or returns nil if it works
// after all. grpc-go has no public accessor for the last connection error, but
// a call that does not wait for readiness fails at once with that error's text.
func transportCause(ctx context.Context, conn *grpc.ClientConn) error {
	empty := []byte{}
	probe := &callStats{}

	err := conn.Invoke(context.WithValue(ctx, callKey{}, probe), probeMethod, &empty, &discarded{}, rawCall...)
	if err == nil || probe.read().answered {
		// The connection came up between the failure and the probe. Any status
		// from the target proves it, not only Unimplemented: a service that
		// checks credentials before routing says Unauthenticated instead.
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	return errors.New(transportMessage(status.Convert(err).Message()))
}

// grpc-go renders its local connection error as a quoted description. Keep the
// cause's escapes intact: a quoted newline must not become a new terminal line.
func transportMessage(msg string) string {
	desc, ok := strings.CutPrefix(msg, "connection error: desc = ")
	if !ok {
		return msg
	}
	quoted, err := strconv.QuotedPrefix(desc)
	if err != nil || quoted != desc {
		return msg
	}
	cause, ok := strings.CutPrefix(quoted, `"transport: `)
	if !ok {
		return msg
	}
	cause = strings.TrimSuffix(cause, `"`)
	cause = strings.TrimPrefix(cause, "Error while dialing: ")
	if cause == "" {
		return msg
	}

	return cause
}

// Close releases every connection. Calling it twice is safe.
func (s *Sender) Close() error {
	// The DNS refresh ends first and outside the lock, which it takes to
	// publish: nothing is swapped in or left draining after this.
	s.mu.RLock()
	dns := s.dns
	s.mu.RUnlock()

	if dns != nil {
		dns.stop()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true

	if s.conn == nil {
		return nil
	}

	s.conn = nil

	links := s.links
	if len(links) < 2 {
		links = []*link{s.link}
	}

	var err error

	// Before any transport closes: the run's own end is not a close to count.
	for _, l := range links {
		l.closes.ending.Store(true)
	}

	for _, l := range links {
		// The first error as it is, so that one connection reports what it
		// always did.
		if cerr := l.client.Load().Close(); err == nil {
			err = cerr
		} else if cerr != nil {
			err = errors.Join(err, cerr)
		}

		l.stopWatch()
		<-l.watched
	}

	// After the connections, so a Read stuck on a hung file system delays only
	// this return, by refreshCloseWait at most.
	if s.refresh != nil {
		s.refresh.stop()
		s.refresh = nil
	}

	return err
}

// Send performs one call. See engine.Sender for what the two failure channels
// mean: a returned error says the sender is unusable, while a non-success
// category inside the outcome is data about the target.
func (s *Sender) Send(ctx context.Context, req engine.Request) (engine.Outcome, error) {
	s.mu.RLock()
	conn, closed, callOpts, limit, links := s.conn, s.closed, s.call, s.limit, s.links
	s.mu.RUnlock()

	switch {
	case closed:
		return engine.Outcome{}, ErrClosed
	case conn == nil:
		return engine.Outcome{}, ErrNotConnected
	}

	// With several connections the call takes its own first, before anything
	// can return: every call, a late one too, is a call of the next
	// connection in turn, and none is skipped for its state. A late call put
	// on one connection would make that one look worse than it is.
	l, index := s.link, 0
	if len(links) > 1 {
		index = int((s.next.Add(1) - 1) % uint64(len(links))) //nolint:gosec // the remainder is below len(links), which is an int
		l, conn = links[index], links[index].client.Load()
	}

	// A deadline already in the past is a timeout without touching the network:
	// the call had no budget left by the time it reached the sender.
	if !req.Deadline.IsZero() && !time.Now().Before(req.Deadline) {
		now := time.Now()

		// Nothing on the connection's side had a chance to hold it: the
		// generator handed it over too late.
		return engine.Outcome{
			Link:      index,
			SentAt:    now,
			NotSent:   true,
			NotSentOn: engine.BlockedOnGenerator,
			DoneAt:    now,
			Category:  engine.CategoryTimeout,
			Code:      codes.DeadlineExceeded.String(),
			Err:       context.DeadlineExceeded,
		}, nil
	}

	call := &callStats{}
	callCtx := context.WithValue(ctx, callKey{}, call)

	if !req.Deadline.IsZero() {
		var cancel context.CancelFunc

		// Applied as given: recomputing it from now would hand a request that
		// queued for two seconds a fresh full budget.
		callCtx, cancel = context.WithDeadline(callCtx, req.Deadline)
		defer cancel()
	}

	payload := req.Payload
	if req.KeepResponse {
		call.reply.body = new([]byte)
	}

	// Before Invoke: grpc-go waits for the resolver before its first Begin.
	call.times.invokedAt = time.Now()
	err := conn.Invoke(callCtx, req.Method, &payload, &call.reply, callOpts...)

	// The run was stopped: not a broken sender, but nothing was measured either.
	// gRPC does not wrap ctx.Err(), so the wrapping happens here — without it the
	// engine cannot tell a deliberate stop from a failure, and Ctrl+C would end
	// the run with a non-zero exit code.
	if err != nil && ctx.Err() != nil {
		return engine.Outcome{Link: index}, fmt.Errorf("call aborted with %s: %w", status.Code(err), ctx.Err())
	}

	times := call.read()
	category := categorize(err, times.answered, !times.sentAt.IsZero())
	// A refused stream's UNAVAILABLE is grpc-go's word for the target's
	// REFUSED_STREAM: the refusal came from the target.
	code, fromTarget := status.Code(err), (times.answered && !refusedReply(err, times.answered)) || refusedStream(err)
	if errors.Is(err, io.EOF) && times.retried {
		// grpc-go lost the status of a call it retried transparently
		// (grpc-go#9443): nothing says what the target answered, so no code of
		// the target's is claimed. #75 forbids standing the first attempt's
		// refusal in for it.
		category, code, fromTarget = engine.CategoryCutOff, codes.Unknown, false
	}
	if err != nil && call.reply.over {
		// Our codec refused the reply: whatever status the target sent after
		// it, and whether it had arrived yet, the call is ours to fail.
		err = fmt.Errorf("%w: %d bytes, the limit is %d", ErrResponseTooLarge, call.reply.size, limit)
		category, code, fromTarget = engine.CategoryBadResponse, codes.ResourceExhausted, false
	}
	if echoOfOurDeadline(code, times, req.Deadline) {
		// The target answered our RST at the deadline with CANCELLED, and its
		// trailer beat our own handling of the deadline: the call timed out.
		category, fromTarget = engine.CategoryTimeout, false
	}
	sentAt, doneAt, notSent := timestamps(times, category)

	// A reply the codec refused as too large was never taken: no size.
	replyBytes := call.reply.size
	if call.reply.over {
		replyBytes = 0
	}

	outcome := engine.Outcome{
		Link:       index,
		SentAt:     sentAt,
		NotSent:    notSent,
		StreamWait: times.streamWait(),
		ConnWait:   times.connWait,
		DoneAt:     doneAt,
		RawBytes:   times.rawBytes,
		WireBytes:  times.wireBytes,
		Category:   category,

		ResponseBytes:     replyBytes,
		ResponseWireBytes: times.replyWireBytes,
		Code:              code.String(),
		Err:               err,

		CodeFromTarget: fromTarget,
		// A trailer that only copies or echoes our deadline is grpc-go on the
		// target answering by itself: it does not show the target alive.
		Heard: times.heard || call.reply.over || refusedStream(err) || times.refusedBefore ||
			(times.answered && !expiredCopy(code, times, req.Deadline) && !echoOfOurDeadline(code, times, req.Deadline)),
	}
	if notSent {
		outcome.NotSentOn = l.blocker(conn, times)
	}
	if call.reply.body != nil {
		outcome.Response = *call.reply.body
	}

	return outcome, nil
}

// StatusMessage is the status message of a failed call's error as Send gave
// it, empty when the error is no gRPC status. It is the engine's
// Options.ErrorSamples, which masks what it returns.
func StatusMessage(err error) string {
	if st, ok := status.FromError(err); ok {
		return st.Message()
	}

	return ""
}

// echoOfOurDeadline reports whether a CANCELLED from the target is its answer
// to our own cancel at the deadline: it arrived no earlier than the deadline.
// The target sends one only after our RST, so no threshold short of the
// deadline is needed, and one would take the target's own late cancel for an
// echo. The run stopping is the other cancel of ours; Send has returned by
// then.
func echoOfOurDeadline(code codes.Code, times callTimes, deadline time.Time) bool {
	return code == codes.Canceled && times.answered && !deadline.IsZero() && !times.answeredAt.Before(deadline)
}

// expiredCopy reports whether a trailer is only the target's copy of our
// deadline running out: a DEADLINE_EXCEEDED that is not engine.EarlyAnswer,
// arriving at or after earlyAnswerPercent of the budget the call went out
// with. grpc-go on the target sends it by itself, frozen application or not,
// so it does not show the target alive. One that came earlier is the target's
// own answer, such as a dependency timing out. The 0.9 line has one definition,
// engine.EarlyAnswer; this is its inversion for the Heard flag.
func expiredCopy(code codes.Code, times callTimes, deadline time.Time) bool {
	return code == codes.DeadlineExceeded && !engine.EarlyAnswer(times.sentAt, deadline, times.answeredAt)
}

// Conn is a connection calls go through, for resolving method schemas over
// it before the run: the first one with several. Nil before Connect.
func (s *Sender) Conn() grpc.ClientConnInterface {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.conn
}

// timestamps picks the outcome's SentAt and DoneAt. A timeout whose body never
// went out gets a SentAt anyway: left zero, the pool would fall back to the
// moment Send was called and book the whole wait as the target's service time.
// Without headers the stream was never opened and the deadline expired waiting
// for stream quota, so nothing counts as service; with headers the target saw
// the stream and the rest is its own doing, such as a closed flow-control
// window. An outcome other than unreachable whose body was not reported sent —
// the target answered before it was written — takes headerAt: the moment the
// stream was granted, not a moment anything reached the wire (grpc-go reports
// OutHeader before the headers are queued). Unreachable keeps no SentAt:
// headerAt does not prove anything left.
func timestamps(call callTimes, category engine.Category) (sentAt, doneAt time.Time, notSent bool) {
	sentAt, doneAt = call.sentAt, call.doneAt
	if sentAt.IsZero() && category != engine.CategoryTimeout && category != engine.CategoryUnreachable {
		sentAt = call.headerAt
	}
	if category != engine.CategoryTimeout || !sentAt.IsZero() {
		return sentAt, doneAt, false
	}

	if doneAt.IsZero() {
		doneAt = time.Now()
	}
	if !call.headerAt.IsZero() {
		return call.headerAt, doneAt, false
	}

	return doneAt, doneAt, true
}

// blocker says what an unsent call waited for. A connection not ready for all
// of the call, or not ready now in case the watcher is behind, is the
// connection. On a ready one it is a stream only if the connection was full at
// some moment of the wait; otherwise the delay was ours. Of the connection the
// call was sent on, not of another.
//
// A call grpc-go never began (no Begin: it refused the call at its deadline
// before it picked a transport) is judged from the moment Send handed it over.
// Ready since then it waited for no connection and for no stream, which opens
// only after Begin: the delay was ours. The resolver was done too: a channel
// READY when Send handed the call over has resolved already.
func (l *link) blocker(conn *grpc.ClientConn, t callTimes) engine.Blocker {
	if t.begunAt.IsZero() {
		if !t.invokedAt.IsZero() && l.ready.throughout(t.invokedAt) && conn.GetState() == connectivity.Ready {
			return engine.BlockedOnGenerator
		}

		return engine.BlockedOnConnection
	}

	switch {
	case !l.ready.throughout(t.begunAt) || conn.GetState() != connectivity.Ready:
		return engine.BlockedOnConnection
	case l.streams.fullSince(t.waitFrom()):
		return engine.BlockedOnStream
	default:
		return engine.BlockedOnGenerator
	}
}

// splitUserAgent returns the metadata without user-agent, and its value. A
// map without one is returned as it is, otherwise a copy: the caller's map is
// never changed.
func splitUserAgent(md map[string]string) (rest map[string]string, userAgent string, found bool) {
	userAgent, found = md["user-agent"]
	if !found {
		return md, "", false
	}

	rest = make(map[string]string, len(md)-1)

	for k, v := range md {
		if k != "user-agent" {
			rest[k] = v
		}
	}

	return rest, userAgent, true
}

// staticMetadata is the same metadata for every call.
type staticMetadata map[string]string

func (m staticMetadata) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return m, nil
}

// RequireTransportSecurity is false: a plaintext target behind a mesh takes
// tokens too, and refusing them would be a rule the user has to learn.
func (staticMetadata) RequireTransportSecurity() bool { return false }

// tlsConfig is the one place TLS is configured. Verification stays on: no
// option here turns InsecureSkipVerify on, and a nil RootCAs is the system
// pool while a given one replaces it.
func tlsConfig(opts Options) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		RootCAs:      opts.RootCAs,
		Certificates: opts.Certificates,
	}
}

// poolName is the :authority of a pooled connection, which dials an address:
// the override, else the name the user wrote unless the target has a scheme.
func (s *Sender) poolName(scheme bool) string {
	if s.opts.Authority == "" && !scheme {
		return s.opts.Target
	}

	return s.opts.Authority
}
