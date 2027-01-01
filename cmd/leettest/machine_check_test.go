// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Ground: contract — the optional machine check uses the same offline CLI
// path; neither a target connection nor an RPC is allowed. The old one-line
// response stays byte-for-byte the same when machine facts were not requested.
func TestCheck_MachineDoesNotContactTarget(t *testing.T) {
	lis, h := watchTarget(t)
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	app := checkApp(lis.Addr().String()) + "  connections: 17\n  metadata:\n    authorization: machine-fixture-secret\n"
	if err := os.WriteFile(cfg, []byte(app+checkBody(serviceData)), 0o600); err != nil {
		t.Fatal(err)
	}

	const ordinary = "config OK: only local inputs were checked\n"
	for _, flags := range [][]string{nil, {"-machine=false"}, {"-machine", "-machine=false"}} {
		res := checkCLI(t.Context(), t, 10*time.Second, append([]string{"check", "-c", cfg}, flags...)...)
		if res.err != nil || res.stdout != ordinary || res.stderr != "" {
			t.Errorf("flags %v: want unchanged offline response; err=%v stdout=%q stderr=%q", flags, res.err, res.stdout, res.stderr)
		}
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg, "-machine")
	if exitCode(res.err) != 0 || !strings.HasPrefix(res.stdout, ordinary) || res.stderr != "" {
		t.Fatalf("machine check must be advisory after the usual check: err=%v stdout=%q stderr=%q", res.err, res.stdout, res.stderr)
	}
	for _, fact := range []string{
		"machine check (local process):", "visible logical CPUs at startup: " + strconv.Itoa(runtime.NumCPU()),
		"GOMAXPROCS:", "own cgroup CPU quota (cores):", "configured connections: 17", "soft file descriptor limit:",
		"load capacity and network not measured; target not contacted",
	} {
		if !strings.Contains(res.stdout, fact) {
			t.Errorf("missing local-only fact %q:\n%s", fact, res.stdout)
		}
	}
	if runtime.GOOS == "windows" && !strings.Contains(res.stdout, "soft file descriptor limit: unknown") {
		t.Error("an unsupported file limit must say unknown")
	}
	for _, private := range []string{"machine-fixture-secret", lis.Addr().String(), cfg, "wallet"} {
		if strings.Contains(res.stdout+res.stderr, private) {
			t.Errorf("machine check echoed config input %q", private)
		}
	}
	if lis.accepts.Load() != 0 || h.calls.Load() != 0 {
		t.Fatalf("offline check contacted the target: %d accepts, %d calls", lis.accepts.Load(), h.calls.Load())
	}
}

// Ground: contract — an enabled machine check does not forgive an invalid
// config, accept a run flag or make help require a config.
func TestCheck_MachineFlagErrors(t *testing.T) {
	lis, _ := watchTarget(t)
	cfg := filepath.Join(t.TempDir(), "leettest.yaml")
	bad := checkTarget(lis.Addr().String()) + strings.Replace(checkBody(""), "rps: 50", "rps: -5", 1)
	if err := os.WriteFile(cfg, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-machine"}, "-c is required"},
		{[]string{"-machine", "-c", cfg}, "rps"},
		{[]string{"-machine", "-c", cfg, "-dry-run"}, "-dry-run"},
		{[]string{"-machine", "-c", cfg, "extra"}, "unexpected argument"},
	} {
		res := checkCLI(t.Context(), t, 10*time.Second, append([]string{"check"}, tc.args...)...)
		if exitCode(res.err) != 1 || res.stdout != "" || !strings.Contains(res.stderr, tc.want) {
			t.Errorf("args %v: want exit 1, empty stdout, error %q; got %v, %q, %q", tc.args, tc.want, res.err, res.stdout, res.stderr)
		}
	}
	help := checkCLI(t.Context(), t, 10*time.Second, "check", "-h")
	if !errors.Is(help.err, flag.ErrHelp) || exitCode(help.err) != 0 || help.stdout != "" || !strings.Contains(help.stderr, "-machine") {
		t.Errorf("help must list the flag: err=%v stdout=%q stderr=%q", help.err, help.stdout, help.stderr)
	}
	if n := lis.accepts.Load(); n != 0 {
		t.Errorf("invalid offline invocation connected to target %d times", n)
	}
}
