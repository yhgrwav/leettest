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
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	testgrpc "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/config"
)

func TestSenderOptionsRequestID(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, dryRun := range []bool{false, true} {
			opts, _, err := senderOptions(&config.App{RequestID: enabled}, dryRun)
			if err != nil || opts.RequestID != enabled {
				t.Fatalf("sender option mismatch: enabled=%t dry-run=%t err=%v", enabled, dryRun, err)
			}
		}
	}
}

type requestIDEchoTarget struct {
	testgrpc.UnimplementedTestServiceServer
	mu  sync.Mutex
	ids []string
}

func (e *requestIDEchoTarget) echo(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	id := strings.Join(md.Get("x-request-id"), ",")
	e.mu.Lock()
	e.ids = append(e.ids, id)
	e.mu.Unlock()
	return id
}

func (e *requestIDEchoTarget) UnaryCall(ctx context.Context, _ *testgrpc.SimpleRequest) (*testgrpc.SimpleResponse, error) {
	return &testgrpc.SimpleResponse{Username: "useful reply " + e.echo(ctx)}, nil
}

func (e *requestIDEchoTarget) EmptyCall(ctx context.Context, _ *testgrpc.Empty) (*testgrpc.Empty, error) {
	return nil, status.Error(codes.PermissionDenied, "useful refusal "+e.echo(ctx))
}

// Ground: the target can echo the generated metadata in either the successful
// reply body or a refused status. The actual CLI still shows useful text, but
// never the IDs it generated, and the two logical calls got distinct IDs.
func TestDryRunRequestIDEchoIsMasked(t *testing.T) {
	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := &requestIDEchoTarget{}
	srv := grpc.NewServer()
	testgrpc.RegisterTestServiceServer(srv, target)
	reflection.Register(srv)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	cfg := dryConfig(t, lis.Addr().String(), "  request_id: true\n",
		dryCall(unaryCallMethod, "")+dryCall(emptyCallMethod, ""))
	res := runCLI(t.Context(), t, 3*time.Second, "-c", cfg, "-dry-run")
	wantExit(t, res, 1)
	target.mu.Lock()
	ids := append([]string(nil), target.ids...)
	target.mu.Unlock()
	if len(ids) != 2 || len(ids[0]) != 32 || len(ids[1]) != 32 || ids[0] == ids[1] {
		t.Fatal("wire did not carry two different generated IDs")
	}
	for _, id := range ids {
		if strings.Contains(res.stdout+res.stderr, id) {
			t.Fatal("generated ID escaped into CLI output")
		}
	}
	for _, want := range []string{"useful reply [request-id]", "useful refusal [request-id]"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("missing masked echo %q", want)
		}
	}
}
