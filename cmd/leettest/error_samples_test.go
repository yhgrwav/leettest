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
	"encoding/json"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// failingTarget answers its calls in turn with each message, then with the
// last one; the marker is also in the trailer and the status details.
func failingTarget(t *testing.T, messages ...string) string {
	t.Helper()

	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	var calls atomic.Int64
	srv := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, _ any,
		_ *grpc.UnaryServerInfo, _ grpc.UnaryHandler,
	) (any, error) {
		i := min(int(calls.Add(1))-1, len(messages)-1)
		_ = grpc.SetTrailer(ctx, metadata.Pairs("x-secret", "SECRET-trailer"))
		st, err := status.New(codes.ResourceExhausted, messages[i]).WithDetails(wrapperspb.String("SECRET-detail"))
		if err != nil {
			return nil, err
		}

		return nil, st.Err()
	}))
	grpc_health_v1.RegisterHealthServer(srv, &health{})

	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	return lis.Addr().String()
}

func TestRun_ErrorSamples(t *testing.T) {
	const method = "grpc.health.v1.Health/Check"
	run := func(t *testing.T, args ...string) result {
		t.Helper()
		addr := failingTarget(t, "quota exceeded", "quota exceeded SECRET-suffix", "SECRET-message")
		config := writeConfig(t, addr, method, plaintext)
		got := runCLI(t.Context(), t, 30*time.Second, append([]string{"-c", config, "-plain"}, args...)...)
		if strings.Contains(got.stdout+got.stderr, "SECRET") {
			t.Errorf("the target's words are in the output:\n%s\n%s", got.stdout, got.stderr)
		}

		return got
	}
	// decode returns error_samples of the only row; the key is always there.
	decode := func(t *testing.T, stdout string) any {
		t.Helper()
		var report struct {
			Methods []map[string]any `json:"methods"`
		}
		if err := json.Unmarshal([]byte(stdout), &report); err != nil || len(report.Methods) != 1 {
			t.Fatalf("report: %v\n%s", err, stdout)
		}

		samples, present := report.Methods[0]["error_samples"]
		if !present {
			t.Error("no error_samples key")
		}

		return samples
	}

	t.Run("json", func(t *testing.T) {
		var want any
		if err := json.Unmarshal([]byte(`{"overload":[{"status":"RESOURCE_EXHAUSTED","message":"quota exceeded"},
			{"status":"RESOURCE_EXHAUSTED","message":"[masked]"}]}`), &want); err != nil {
			t.Fatal(err)
		}
		// Calls overlap, so the two may be accepted in either order.
		got, ok := decode(t, run(t, "-error-samples", "-output", "json").stdout).(map[string]any)
		if !ok {
			t.Fatal("no error_samples")
		}
		pairs, _ := got["overload"].([]any)
		wantPairs, _ := want.(map[string]any)["overload"].([]any)
		if len(got) != 1 || len(pairs) != 2 ||
			!reflect.DeepEqual(pairs, wantPairs) && !reflect.DeepEqual([]any{pairs[1], pairs[0]}, wantPairs) {
			t.Errorf("error_samples = %v, want %v", got, want)
		}
	})
	t.Run("search", func(t *testing.T) {
		config := writeSearch(t, failingTarget(t, "quota exceeded"), method)
		got := runCLI(t.Context(), t, 2*time.Minute, "-c", config, "-plain", "-error-samples", "-output", "json")
		if !strings.Contains(got.stdout, `"message":"quota exceeded"`) &&
			!strings.Contains(got.stdout, `"message": "quota exceeded"`) {
			t.Errorf("no examples in the search report: %v\n%s", got.err, got.stdout)
		}
	})
	t.Run("json off", func(t *testing.T) {
		if got, ok := decode(t, run(t, "-output", "json").stdout).(map[string]any); !ok || len(got) != 0 {
			t.Errorf("error_samples without the flag: %v", got)
		}
	})
	t.Run("text", func(t *testing.T) {
		text := run(t, "-error-samples").stdout
		for _, want := range []string{
			"masked failure examples:\n  " + method + "\n    overload\n",
			"      RESOURCE_EXHAUSTED  quota exceeded\n", "      RESOURCE_EXHAUSTED  [masked]\n",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("no %q in:\n%s", want, text)
			}
		}
	})
	t.Run("text off", func(t *testing.T) {
		if text := run(t).stdout; strings.Contains(text, "masked failure examples") {
			t.Errorf("examples without the flag:\n%s", text)
		}
	})
}
