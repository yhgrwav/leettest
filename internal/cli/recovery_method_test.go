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

package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
)

// Recovery requires a unary descriptor, while ordinary runs retain the
// warning-only fallback. A status may contain secrets echoed by the target.
func TestRecoveryRejectsUncheckedMethod(t *testing.T) {
	const method = "wallet.v1.Wallet/Get"
	for _, cause := range []error{
		descriptor.ErrStreamingUnsupported,
		descriptor.ErrReflectionUnsupported,
		status.Error(codes.PermissionDenied, "fixture-secret"),
	} {
		cfg, calls := loadOf(config.Call{Method: method})
		resolver := &fakeResolver{err: cause}
		cfg.Load.Recovery = &config.Recovery{CallIndex: 1}
		unchecked, _, err := AttachMethods(t.Context(), resolver, cfg, calls)
		if !errors.Is(err, cause) || len(unchecked) != 0 {
			t.Fatalf("recovery must refuse unresolved method: error=%v unchecked=%v", err, unchecked)
		}
		if !strings.Contains(err.Error(), "load.recovery") || !strings.Contains(err.Error(), method) || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("unsafe or unhelpful recovery refusal: %v", err)
		}

		cfg.Load.Recovery = nil
		unchecked, _, err = AttachMethods(t.Context(), resolver, cfg, calls)
		if err != nil || len(unchecked) != 1 || !errors.Is(unchecked[0].Err, cause) {
			t.Fatalf("ordinary fallback changed: error=%v unchecked=%v", err, unchecked)
		}
	}
}

// Even an unrelated bare streaming call invalidates a recovery run. With no
// local schema at all, the offline check remains partial and performs no dial.
func TestRecoveryCheckRequiresUnaryMethods(t *testing.T) {
	dir := t.TempDir()
	const schema = `syntax = "proto3";
package recovery.v1;
message Ping {}
message Pong {}
service Echo {
  rpc Unary(Ping) returns (Pong);
  rpc Stream(Ping) returns (stream Pong);
}
`
	if err := os.WriteFile(filepath.Join(dir, "recovery.proto"), []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	const app = "app:\n  target: {ip: 127.0.0.1, port: 1}\n  tls: false\n"
	const local = "  proto:\n    files: [recovery.proto]\n"
	load := func(method, sibling string) string {
		return fmt.Sprintf(`load:
  recovery: {call_index: 1, spike_stage: 2, window: 100ms, tolerance_percent: 25%%}
  calls:
    - method: recovery.v1.Echo/%s
      timeout: 1s
      stages:
        - {duration: 300ms, from: 1, to: 1}
        - {duration: 100ms, from: 2, to: 2}
        - {duration: 200ms, from: 1, to: 1}
%s`, method, sibling)
	}
	for _, tc := range []struct {
		name, config string
		wantErr      bool
		partial      bool
	}{
		{"selected streaming", app + local + load("Stream", ""), true, false},
		{"another streaming", app + local + load("Unary", "    - method: recovery.v1.Echo/Stream\n      rps: 1\n      duration: 600ms\n      timeout: 1s\n"), true, false},
		{"resolved unary", app + local + load("Unary", ""), false, false},
		{"no local schema", app + load("Unary", ""), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := writeCheckConfig(t, dir, tc.config)
			stdout, _, err := checkRun(t, "-c", cfg)
			if tc.wantErr {
				if !errors.Is(err, descriptor.ErrStreamingUnsupported) || stdout != "" {
					t.Fatalf("expected streaming refusal and empty stdout; error=%v stdout=%q", err, stdout)
				}
				return
			}
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			want := "config OK: only local inputs were checked\n"
			if tc.partial {
				want = "config OK: no local schema; methods and request fields were not checked\n"
			}
			if stdout != want {
				t.Errorf("stdout=%q, want %q", stdout, want)
			}
		})
	}
}

// Recovery must not leak a reflection error through a different resolution
// branch when a call has data, a dataset or reply assertions. Keep the error
// identity and a safe cause; the credential-rejection rule still takes priority.
func TestRecoveryResolverErrorsAreSafeWithCallOptions(t *testing.T) {
	const method = "wallet.v1.Wallet/Get"
	secret := "fixture-secret"
	for _, tc := range []struct {
		name string
		call config.Call
	}{
		{"bare", config.Call{Method: method}},
		{"data", config.Call{Method: method, Data: map[string]any{"id": 1}}},
		{"dataset", config.Call{Method: method, Dataset: "fixture.jsonl"}},
		{"expect", config.Call{Method: method, Expect: map[string]any{"status": "OK"}}},
		{"extract", config.Call{Method: method, Extract: map[string]string{"id": "id"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, failure := range []struct {
				cause error
				want  string
			}{
				{status.Error(codes.PermissionDenied, secret), "PermissionDenied"},
				{status.Error(codes.Unavailable, secret), "Unavailable"},
				{status.Error(codes.Unauthenticated, secret), "app.metadata"},
				{fmt.Errorf("%w: %s", descriptor.ErrMethodNotFound, secret), descriptor.ErrMethodNotFound.Error()},
				{fmt.Errorf("%w: %s", descriptor.ErrMalformedMethod, secret), descriptor.ErrMalformedMethod.Error()},
			} {
				cfg, calls := loadOf(tc.call)
				cfg.Load.Recovery = &config.Recovery{CallIndex: 1}
				unchecked, _, err := AttachMethods(t.Context(), &fakeResolver{err: failure.cause}, cfg, calls)
				if !errors.Is(err, failure.cause) || len(unchecked) != 0 {
					t.Fatalf("expected resolver refusal, error=%v unchecked=%v", err, unchecked)
				}
				if !strings.Contains(err.Error(), failure.want) || !strings.Contains(err.Error(), "load.recovery") || strings.Contains(err.Error(), secret) {
					t.Fatalf("unsafe or unhelpful recovery refusal: %v", err)
				}
			}

			cfg, calls := loadOf(tc.call)
			cfg.Load.Recovery = &config.Recovery{CallIndex: 1}
			cfg.App.Metadata = map[string]string{"authorization": secret}
			unchecked, _, err := AttachMethods(t.Context(), &fakeResolver{err: status.Error(codes.Unauthenticated, secret)}, cfg, calls)
			if !errors.Is(err, ErrCredentialsRejected) || len(unchecked) != 0 || strings.Contains(err.Error(), secret) {
				t.Fatalf("credential rejection changed: error=%v unchecked=%v", err, unchecked)
			}
		})
	}
}
