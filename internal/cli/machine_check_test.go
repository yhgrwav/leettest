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

package cli

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

// Ground: boundary — each low CPU fact is independently sufficient for a
// warning, but neither a warning nor its absence predicts sustainable load.
func TestMachineCheck_CPUWarnings(t *testing.T) {
	lowQuota, twoQuota := math.Nextafter(2, 0), 2.0
	for _, tc := range []struct {
		name     string
		cpus     int
		procs    int
		quota    *float64
		warn     bool
		wantHint string
	}{
		{"no quota detected", 8, 8, nil, false, "not detected"},
		{"two CPU slots", 2, 2, &twoQuota, false, "2"},
		{"one CPU visible", 1, 8, nil, true, "not detected"},
		{"one Go execution slot", 8, 1, nil, true, "not detected"},
		{"fractional quota", 8, 2, &lowQuota, true, "1.9999999999999998"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			printMachineCheck(&out, 1, machineInfo{cpus: tc.cpus, procs: tc.procs, quota: tc.quota})
			text := out.String()
			if got := strings.Contains(text, "warning: a detected CPU bound is below 2"); got != tc.warn {
				t.Errorf("CPU warning=%t, want %t:\n%s", got, tc.warn, text)
			}
			if !strings.Contains(text, "own cgroup CPU quota (cores): "+tc.wantHint+"\n") {
				t.Errorf("quota fact missing or incorrectly rounded:\n%s", text)
			}
			assertMachineDisclaimer(t, text)
		})
	}
}

// Ground: boundary — no FD headroom at equality; unknown and unlimited are
// different from a finite zero. The warning compares configured channels, not
// measured sockets or a predicted maximum.
func TestMachineCheck_FileLimitWarnings(t *testing.T) {
	for _, tc := range []struct {
		name        string
		connections int
		limit       fileLimit
		warn        bool
		want        string
	}{
		{"unsupported", 256, fileLimit{}, false, "unknown"},
		{"unlimited", 256, fileLimit{kind: fileLimitUnlimited}, false, "unlimited"},
		{"zero", 1, fileLimit{kind: fileLimitFinite, soft: 0}, true, "0"},
		{"below", 256, fileLimit{kind: fileLimitFinite, soft: 255}, true, "255"},
		{"equal", 256, fileLimit{kind: fileLimitFinite, soft: 256}, true, "256"},
		{"above", 256, fileLimit{kind: fileLimitFinite, soft: 257}, false, "257"},
		{"very large finite", 256, fileLimit{kind: fileLimitFinite, soft: math.MaxUint64 - 1}, false, "18446744073709551614"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			printMachineCheck(&out, tc.connections, machineInfo{cpus: 8, procs: 8, files: tc.limit})
			text := out.String()
			if got := strings.Contains(text, "warning: soft file descriptor limit is at or below configured connections"); got != tc.warn {
				t.Errorf("FD warning=%t, want %t:\n%s", got, tc.warn, text)
			}
			if !strings.Contains(text, "soft file descriptor limit: "+tc.want+"\n") {
				t.Errorf("FD fact missing or wrong:\n%s", text)
			}
			assertMachineDisclaimer(t, text)
		})
	}
}

func assertMachineDisclaimer(t *testing.T, text string) {
	t.Helper()
	if !strings.Contains(text, "load capacity and network not measured; target not contacted") {
		t.Errorf("machine facts must disclaim a capacity/connectivity verdict:\n%s", text)
	}
}

// Ground: contract — the OS observation runs exactly once and only after a
// valid, explicitly opted-in config. A failure or the old path never probes.
func TestMachineCheck_ProbeOnlyAfterValidOptIn(t *testing.T) {
	cfg := writeCheckConfig(t, t.TempDir(), `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
`)
	for _, tc := range []struct {
		args  []string
		calls int
		fail  bool
	}{
		{[]string{"-c", cfg}, 0, false},
		{[]string{"-c", cfg, "-machine=false"}, 0, false},
		{[]string{"-machine"}, 0, true},
		{[]string{"-machine", "-c", cfg, "extra"}, 0, true},
		{[]string{"-machine", "-c", cfg}, 1, false},
	} {
		var out, errs bytes.Buffer
		called := 0
		probe := func() machineInfo {
			called++
			return machineInfo{cpus: 1, procs: 1, files: fileLimit{kind: fileLimitFinite, soft: 0}}
		}
		err := runCheck(tc.args, &out, &errs, probe)
		if called != tc.calls || (err != nil) != tc.fail {
			t.Errorf("args %v: probe=%d error=%v, want %d/%t", tc.args, called, err, tc.calls, tc.fail)
		}
		if tc.calls == 1 {
			if !strings.Contains(out.String(), "configured connections: 1") || !strings.Contains(out.String(), "warning:") {
				t.Errorf("default config facts/warnings missing: %s", out.String())
			}
		} else if strings.Contains(out.String(), "machine check") || (tc.fail && out.Len() != 0) {
			t.Errorf("machine facts on disabled or failed check: %q", out.String())
		}
	}
}
