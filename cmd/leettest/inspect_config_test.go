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

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/test/stand"
)

// Ground: contract — listing a schema through a protected reflection endpoint
// uses the config's CA, client certificate and header, without invoking the RPC.
func TestInspectConfig_ProtectedReflection(t *testing.T) {
	dir, target := mutual(t)
	path := guardedConfig(t, dir, target.addr, guardedApp, "")
	for _, args := range [][]string{{}, {"-method", checkMethod}} {
		res := runCLI(t.Context(), t, 5*time.Second, append([]string{"inspect", "-c", path}, args...)...)
		if res.err != nil || !strings.Contains(res.stdout, checkMethod) {
			t.Fatalf("inspect %v: err %v, missing method %v", args, res.err, !strings.Contains(res.stdout, checkMethod))
		}
		if strings.Contains(res.stdout+res.stderr, secretMark) {
			t.Fatal("output contains header value")
		}
	}
	if target.authorized.Load() != 0 {
		t.Fatal("inspect called an application method")
	}
}

// Ground: boundary — no other flag may redirect a configured connection or
// turn TLS off. This is decided before even trying to read the config.
func TestInspectConfig_RejectsConflictingSources(t *testing.T) {
	for _, extra := range [][]string{{"-target="}, {"extra"}, {"-target", "127.0.0.1:1"}, {"-tls"}, {"-tls=false"}, {"-proto", "no.proto"}, {"-protoset", "no.pb"}, {"-import-path", "."}, {"-c", "another.yaml"}} {
		t.Run(strings.Join(extra, "_"), func(t *testing.T) {
			for _, first := range []bool{false, true} {
				args := []string{"inspect"}
				if first {
					args = append(args, extra...)
				}
				args = append(args, "-c", "absent.yaml")
				if !first {
					args = append(args, extra...)
				}
				want := "takes only"
				if extra[0] == "-c" {
					want = "must be given once"
				}
				if first && extra[0] == "extra" {
					want = "unexpected argument"
				}
				res := runCLI(t.Context(), t, 3*time.Second, args...)
				if res.err == nil || res.stdout != "" || !strings.Contains(res.err.Error(), want) {
					t.Fatalf("%v: want an option conflict, got %v", args, res.err)
				}
			}
		})
	}
}

// Ground: contract — the certificate's DNS name and the HTTP/2 routing name
// may differ. Reflection receives the decoded binary and file-backed headers.
func TestInspectConfig_RoutingAndFileMetadata(t *testing.T) {
	dir := t.TempDir()
	cert := writePair(t, dir, "server", certSpec{dns: []string{"schema.test"}, notAfter: time.Now().Add(time.Hour)})
	if err := os.WriteFile(filepath.Join(dir, "token.txt"), []byte(secretToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var seen atomic.Int64
	tlsOpt := grpc.Creds(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert.cert}}))
	intercept := grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		md, _ := metadata.FromIncomingContext(stream.Context())
		if !strings.HasPrefix(info.FullMethod, "/grpc.reflection.") ||
			!slices.Equal(md.Get(":authority"), []string{"route.test"}) ||
			!slices.Equal(md.Get("authorization"), []string{secretToken}) ||
			!slices.Equal(md.Get("x-id-bin"), []string{"\x00\xff"}) || !strings.HasPrefix(strings.Join(md.Get("user-agent"), " "), "schema-client ") {
			return status.Error(codes.Unauthenticated, "rejected test headers")
		}
		seen.Add(1)
		return next(srv, stream)
	})
	srv := stand.StartOn(lis, nil, tlsOpt, intercept)
	t.Cleanup(srv.Stop)
	path := guardedConfig(t, dir, lis.Addr().String(), "  ca: server.pem\n  server_name: schema.test\n  authority: route.test\n  metadata:\n    authorization: '${file:token.txt}'\n    x-id-bin: AP8=\n    user-agent: schema-client\n", "")
	res := runCLI(t.Context(), t, 5*time.Second, "inspect", "-c", path)
	if res.err != nil || !strings.Contains(res.stdout, checkMethod) || seen.Load() < 1 {
		t.Fatalf("want authenticated listing, got %v", res.err)
	}
	if len(srv.Arrivals()) != 0 {
		t.Fatal("inspect called an application method")
	}
}

// Ground: boundary — a configured local source is never inspected online.
// Invalid settings must not echo the original YAML or the contents of a file.
func TestInspectConfig_RefusesBeforeReflection(t *testing.T) {
	for _, test := range []struct{ name, app, hint string }{
		{"local proto", "  proto: {files: [missing.proto]}\n", "-proto"},
		{"local set", "  protoset: missing.pb\n", "-protoset"},
		{"bad yaml", "  ca: [" + secretMark + "\n", "scenario"},
		{"bad token file", "  metadata: {authorization: '${file:missing}'}\n", "metadata"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := guardedConfig(t, t.TempDir(), "127.0.0.1:1", test.app, "")
			res := runCLI(t.Context(), t, 5*time.Second, "inspect", "-c", path)
			if res.err == nil || res.stdout != "" || !strings.Contains(res.err.Error(), test.hint) || strings.Contains(res.err.Error()+res.stderr, secretMark) {
				t.Fatalf("want safe preflight refusal (%s)", test.hint)
			}
		})
	}
	res := runCLI(t.Context(), t, 3*time.Second, "inspect", "-c", "")
	if res.err == nil || res.stdout != "" {
		t.Fatal("accepted empty config path")
	}
	err := cli.RunInspectWithConn(t.Context(), nil, io.Discard, io.Discard, []string{"-c", "any.yaml"})
	if err == nil || !strings.Contains(err.Error(), "pre-opened") {
		t.Fatalf("want explicit pre-opened connection refusal, got %v", err)
	}
}

// Ground: contract — inspection never reads datasets or starts the exporter,
// even when the ordinary scenario would need to read or bind them.
func TestInspectConfig_IgnoresLoadResources(t *testing.T) {
	dir, target := mutual(t)
	path := guardedConfig(t, dir, target.addr, guardedApp+"  connections: 3\n  histograms_file: missing/output.lthist\n", "      dataset: missing-records.jsonl\n")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString("export:\n  prometheus:\n    listen: " + target.addr + "\n")
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	res := runCLI(t.Context(), t, 5*time.Second, "inspect", "-c", path)
	if res.err != nil || !strings.Contains(res.stdout, checkMethod) || target.authorized.Load() != 0 {
		t.Fatalf("reflection with inert load settings: %v", res.err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspect created output")
	}
}

// Ground: boundary — a service may include request headers in an error.
// The configured lookup reports denial, not its remote status text.
func TestInspectConfig_DenialAndCancellation(t *testing.T) {
	dir := t.TempDir()
	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var denied atomic.Int64
	srv := stand.StartOn(lis, nil, grpc.StreamInterceptor(func(_ any, _ grpc.ServerStream, _ *grpc.StreamServerInfo, _ grpc.StreamHandler) error {
		denied.Add(1)
		return status.Error(codes.PermissionDenied, "test refusal: "+secretMark)
	}))
	t.Cleanup(srv.Stop)
	path := guardedConfig(t, dir, lis.Addr().String(), "  tls: false\n", "")
	res := runCLI(t.Context(), t, 5*time.Second, "inspect", "-c", path)
	if denied.Load() == 0 || res.err == nil || res.stdout != "" || !strings.Contains(res.err.Error(), "denied") || strings.Contains(res.err.Error()+res.stderr, secretMark) {
		t.Fatal("missing or unsafe denied-reflection error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	if err := cli.RunInspect(ctx, &out, io.Discard, []string{"-c", path}); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("canceled lookup: %v", err)
	}
}

// Ground: boundary — there is no fallback when the target's certificate is
// untrusted, has the wrong name, or a required client certificate is absent.
func TestInspectConfig_RejectsWrongTrust(t *testing.T) {
	dir, target := mutual(t)
	for _, app := range []string{strings.Replace(guardedApp, "  ca: server.pem\n", "", 1), guardedApp + "  server_name: wrong.test\n", strings.Replace(guardedApp, "  cert: client.pem\n  key: client.key\n", "", 1)} {
		res := runCLI(t.Context(), t, 5*time.Second, "inspect", "-c", guardedConfig(t, dir, target.addr, app, ""))
		if res.err == nil || res.stdout != "" || strings.Contains(res.err.Error()+res.stderr, secretMark) {
			t.Fatal("want safe connection refusal")
		}
	}
	if target.authorized.Load() != 0 {
		t.Fatal("called application method")
	}
}
