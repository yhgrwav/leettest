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
	"context"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
)

// Ground: contract — app.authority in the config file reaches the target on
// every stream of a run, the reflection of the method check included.
func TestRun_AuthorityReachesTheTarget(t *testing.T) {
	const route = "orders.example.test:8443"

	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	var (
		mu   sync.Mutex
		seen []string
	)

	record := func(ctx context.Context) {
		md, _ := metadata.FromIncomingContext(ctx)

		mu.Lock()
		defer mu.Unlock()

		seen = append(seen, md.Get(":authority")...)
	}

	srv := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
			record(ctx)

			return h(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
			record(ss.Context())

			return h(srv, ss)
		}),
	)
	grpc_health_v1.RegisterHealthServer(srv, &health{})
	reflection.Register(srv)

	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	app := "  tls: false\n  authority: " + route + "\n"
	res := runCLIUnlessStarved(t.Context(), t, 10*time.Second, "-c", guardedConfig(t, t.TempDir(), lis.Addr().String(), app, ""))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	mu.Lock()
	got := slices.Clone(seen)
	mu.Unlock()

	if len(got) < 2 {
		t.Fatalf("the target saw %d streams, want the method check and the calls", len(got))
	}

	for _, a := range got {
		if a != route {
			t.Fatalf("the target saw :authority %q, want %q", a, route)
		}
	}
}
