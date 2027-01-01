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
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

// Each example reaches the stand the way the CLI would — its TLS, metadata
// and request bodies against reflection — and every call it names is answered
// once. Full-length runs are the CI tour job's.
func TestExamples_RunAgainstStand(t *testing.T) {
	t.Setenv("LEETTEST_TOKEN", "demo")

	names, err := filepath.Glob("../../examples/*.yaml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, name := range names {
		t.Run(filepath.Base(name), func(t *testing.T) {
			cfg, err := config.LoadFile(name)
			if err != nil {
				t.Fatal(err)
			}

			var opts []grpc.ServerOption
			if cfg.App.UseTLS {
				certs, certErr := stand.WriteCerts(t.TempDir())
				if certErr != nil {
					t.Fatal(certErr)
				}
				opt, optErr := certs.ServerOption(cfg.App.Cert != "")
				if optErr != nil {
					t.Fatal(optErr)
				}
				opts = append(opts, opt)
				cfg.App.CA = certs.CA()
				if cfg.App.Cert != "" {
					cfg.App.Cert, cfg.App.Key = certs.ClientCert(), certs.ClientKey()
				}
			}
			lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			// The streaming example receives two SERVING replies, then EOF.
			serving := stand.WatchMessage{Status: healthpb.HealthCheckResponse_SERVING}
			s := stand.StartWatchOn(lis, stand.WatchPlan{Messages: []stand.WatchMessage{serving, serving}}, opts...)
			defer s.Stop()
			cfg.App.Address = config.ConnectionString(s.Target())

			senderOpts, _, err := senderOptions(&cfg.App, false)
			if err != nil {
				t.Fatal(err)
			}
			sender := grpcsender.New(senderOpts)
			defer func() { _ = sender.Close() }()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err = sender.Connect(ctx); err != nil {
				t.Fatalf("connect: %v", err)
			}
			calls, err := cli.CallsFromConfig(cfg)
			if err != nil {
				t.Fatalf("calls: %v", err)
			}
			unchecked, _, err := cli.AttachMethods(ctx, descriptor.NewReflectionResolver(sender.Conn()), cfg, calls)
			if err != nil {
				t.Fatalf("request bodies: %v", err)
			}
			for _, u := range unchecked {
				t.Errorf("%s not checked against the stand: %v", u.Method, u.Err)
			}

			// What each scenario's iteration extracted, by call: the chain of one
			// iteration (seq 1) is run in order, the way a worker runs it.
			values := make([][]string, len(calls))

			for i, call := range calls {
				cfgCall := cfg.Load.Calls[i]
				wantExpect := len(cfgCall.Expect) > 0
				wantReply := len(cfgCall.Extract) > 0 || wantExpect
				if got, want := call.Extract != nil, wantReply && len(cfgCall.Steps) > 0; got != want {
					t.Errorf("%s: Extract set = %v, want %v", call.Method, got, want)
				}
				if got, want := call.Put != nil, wantReply && len(cfgCall.Steps) == 0; got != want {
					t.Errorf("%s: Put set = %v, want %v", call.Method, got, want)
				}
				if call.CheckedReplies[0] != wantExpect {
					t.Errorf("%s: expected reply check marker = %v, want %v", call.Method, call.CheckedReplies[0], wantExpect)
				}
				if call.KeepResponse != wantReply {
					t.Errorf("%s: KeepResponse = %v, want %v for extract or expect",
						call.Method, call.KeepResponse, wantReply)
				}
				values[i] = make([]string, call.Values)

				// A dataset call sends each of its records, a plain one its body.
				// A templated call builds its body, here the one of the first request.
				payloads := call.Payloads
				if len(payloads) == 0 {
					payloads = [][]byte{call.Payload}
					if call.Template != nil && call.Template.Build != nil {
						payloads = [][]byte{call.Template.Build(1)}
					}
				}
				send := sender.WithServerStreams(calls[i : i+1])
				for _, payload := range payloads {
					now := time.Now()
					out, err := send.Send(ctx, engine.Request{
						Method: call.Method, Payload: payload, ScheduledAt: now, Deadline: now.Add(call.Timeout),
						KeepResponse: call.KeepResponse,
					})
					if err != nil || out.Category != engine.CategorySuccess {
						t.Errorf("%s: category %v, error %v, status %v", call.Method, out.Category, err, out.Err)
					}
					if cfg.Load.Calls[i].Stream != nil && (out.Stream == nil || out.Stream.Messages != 2 || out.Stream.End != engine.StreamEOF) {
						t.Errorf("%s: want two messages and EOF, got %+v", call.Method, out.Stream)
					}
					if call.Extract != nil {
						if replyErr := call.Extract(out.Response, values[i]); replyErr != nil {
							t.Errorf("%s: check or extract reply: %v", call.Method, replyErr)
						}
					}
					if call.Put != nil {
						if replyErr := call.Put(out.Response); replyErr != nil {
							t.Errorf("%s: check reply: %v", call.Method, replyErr)
						}
					}
				}
			}

			// A scenario's steps go out with their own body: the stand does not
			// show what it received, so a step with data is checked for having
			// a body on the wire and for being answered with it.
			for i, call := range calls {
				for k, step := range call.Next {
					// A templated step builds its body per iteration, here for seq 1;
					// a dataset step sends each of its records.
					bodies := [][]byte{step.Payload}
					if step.Build != nil {
						bodies = [][]byte{step.Build(1, values[i])}
					}
					cfgStep := cfg.Load.Calls[i].Steps[k]
					wantExpect := len(cfgStep.Expect) > 0
					if got, want := step.Extract != nil, len(cfgStep.Extract) > 0 || wantExpect; got != want {
						t.Errorf("%s step %d: Extract set = %v, want %v", step.Method, k, got, want)
					}
					if call.CheckedReplies[k+1] != wantExpect {
						t.Errorf("%s step %d: expected reply check marker = %v, want %v", step.Method, k, call.CheckedReplies[k+1], wantExpect)
					}
					if len(step.Payloads) > 0 {
						bodies = step.Payloads
					}
					for _, body := range bodies {
						if (cfg.Load.Calls[i].Steps[k].Data != nil || cfg.Load.Calls[i].Steps[k].Dataset != "") && len(body) == 0 {
							t.Errorf("%s step %d: data in the config, no body in the step", call.Method, k)
						}
						now := time.Now()
						out, err := sender.Send(ctx, engine.Request{
							Method: step.Method, Payload: body, ScheduledAt: now, Deadline: now.Add(step.Timeout),
							KeepResponse: step.Extract != nil,
						})
						if err != nil || out.Category != engine.CategorySuccess {
							t.Errorf("%s step %d: category %v, error %v, status %v", step.Method, k, out.Category, err, out.Err)
						}
						if step.Extract != nil {
							if replyErr := step.Extract(out.Response, values[i]); replyErr != nil {
								t.Errorf("%s step %d: check or extract reply: %v", step.Method, k, replyErr)
							}
						}
					}
				}
			}
		})
	}
}
