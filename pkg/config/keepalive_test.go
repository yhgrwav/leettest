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

package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// keepaliveBlock is app.keepalive written whole, as the spec's example has it.
const keepaliveBlock = "  keepalive:\n    time: 6m\n    timeout: 20s\n    permit_without_stream: false\n    server_min_time: 5m\n"

// Ground: contract (spec AC1) — the block left out is nil: no keepalive at all,
// nothing resolved, the sender keeps its existing dial options.
func TestKeepalive_LeftOutIsNone(t *testing.T) {
	cfg := parseApp(t, "")

	if cfg.App.RawKeepalive != nil || cfg.App.Keepalive != nil {
		t.Errorf("keepalive left out: Raw %v, Keepalive %v, want nil and nil", cfg.App.RawKeepalive, cfg.App.Keepalive)
	}
}

// Ground: contract (spec AC4, AC5) — a block with only time gets the defaults:
// timeout 20s, permission false, hint grpc-go's own 5m server policy. The raw
// fields stay as written: what was left out is nil there.
// Mutation "timeout default 0" or "permit default true" turns it red.
func TestKeepalive_DefaultsFillTheRest(t *testing.T) {
	cfg := parseApp(t, "  keepalive:\n    time: 6m\n")

	k := cfg.App.Keepalive
	if k == nil {
		t.Fatal("Keepalive = nil, want it resolved")
	}

	if k.Time != 6*time.Minute {
		t.Errorf("Time = %s, want 6m", k.Time)
	}
	if k.Timeout != 20*time.Second {
		t.Errorf("Timeout = %s, want the default 20s", k.Timeout)
	}
	if k.PermitWithoutStream {
		t.Error("PermitWithoutStream = true, want the default false")
	}
	if k.ServerMinTime != 5*time.Minute {
		t.Errorf("ServerMinTime = %s, want the default 5m", k.ServerMinTime)
	}

	raw := cfg.App.RawKeepalive
	if raw == nil || raw.Time == nil || *raw.Time != 6*time.Minute {
		t.Fatalf("RawKeepalive = %+v, want time 6m as written", raw)
	}
	if raw.Timeout != nil || raw.PermitWithoutStream != nil || raw.ServerMinTime != nil {
		t.Errorf("RawKeepalive = %+v, want the keys left out nil", raw)
	}
}

// Ground: contract (spec AC4) — every key is read as written; the hint is kept
// local, it never goes on the wire (the sender takes Time, Timeout and the
// permission only).
func TestKeepalive_WholeBlockIsRead(t *testing.T) {
	cfg := parseApp(t, "  keepalive:\n    time: 7m\n    timeout: 30s\n    permit_without_stream: true\n    server_min_time: 7m\n")

	k := cfg.App.Keepalive
	if k == nil {
		t.Fatal("Keepalive = nil, want it resolved")
	}

	if k.Time != 7*time.Minute || k.Timeout != 30*time.Second || !k.PermitWithoutStream || k.ServerMinTime != 7*time.Minute {
		t.Errorf("Keepalive = %+v, want 7m / 30s / true / 7m", k)
	}
}

// Ground: contract (spec AC1) — a block requires an explicit time: an empty
// mapping would turn keepalive on with no interval, so it is refused, naming
// the key.
// Mutation "empty mapping accepted" turns it red.
func TestKeepalive_EmptyMappingIsRefused(t *testing.T) {
	for _, line := range []string{"  keepalive: {}\n", "  keepalive:\n    timeout: 20s\n"} {
		_, err := config.Parse(withApp(line))
		if !errors.Is(err, config.ErrInvalidKeepalive) {
			t.Fatalf("%q gives %v, want ErrInvalidKeepalive", line, err)
		}
		if !strings.Contains(err.Error(), "app.keepalive.time") {
			t.Errorf("error %q, want it to name app.keepalive.time", err)
		}
	}
}

// Ground: contract (spec AC2) — a key with no value (`keepalive:`, `~`,
// `null`) is refused with the line and the key: the decoder would read it as
// left out and keepalive would be silently off. The first inserted line of
// withApp is line 3 of the file.
// Mutation (drop the $.app.keepalive entry of noValueKeys) dies on every row.
func TestKeepalive_NoValueIsRefusedWithTheLine(t *testing.T) {
	const want = "line 3: invalid app.keepalive: has no value: write time and the rest, or leave the key out"

	for _, tc := range []struct{ name, line string }{
		{"empty", "  keepalive:\n"},
		{"tilde", "  keepalive: ~\n"},
		{"null", "  keepalive: null\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp(tc.line))
			if !errors.Is(err, config.ErrInvalidKeepalive) {
				t.Fatalf("error = %v, want ErrInvalidKeepalive", err)
			}
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q, want it to say %q", err, want)
			}
		})
	}
}

// Ground: contract (spec AC2) — a key inside the block with no value is refused
// too: the decoder would silently take the default.
func TestKeepalive_NoValueInsideTheBlockIsRefused(t *testing.T) {
	for _, key := range []string{"timeout", "permit_without_stream", "server_min_time"} {
		_, err := config.Parse(withApp("  keepalive:\n    time: 6m\n    " + key + ": ~\n"))
		if !errors.Is(err, config.ErrInvalidKeepalive) || !strings.Contains(err.Error(), key+" has no value") {
			t.Errorf("%s: error %v, want ErrInvalidKeepalive naming the key", key, err)
		}
	}
}

// Ground: contract (spec AC2) — an unknown key inside the block is refused
// before a connection is opened, like every other unknown key of the config.
func TestKeepalive_UnknownKeyIsRefused(t *testing.T) {
	_, err := config.Parse(withApp("  keepalive:\n    time: 6m\n    timout: 20s\n"))
	if !errors.Is(err, config.ErrReadConfig) {
		t.Fatalf("error = %v, want ErrReadConfig (the strict decoder refuses unknown keys)", err)
	}
}

// Ground: boundary (spec AC2) — durations are written with units, like
// app.idle_timeout: a bare number, quoted or not, and a malformed one are
// refused by the decoder, not read as seconds.
func TestKeepalive_BareAndMalformedDurationsAreRefused(t *testing.T) {
	for _, tc := range []struct{ name, lines string }{
		{"bare time", "  keepalive:\n    time: 300\n"},
		{"quoted time", "  keepalive:\n    time: \"300\"\n"},
		{"malformed time", "  keepalive:\n    time: 6min\n"},
		{"bare timeout", "  keepalive:\n    time: 6m\n    timeout: 20\n"},
		{"bare hint", "  keepalive:\n    time: 6m\n    server_min_time: 300\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp(tc.lines))
			if !errors.Is(err, config.ErrReadConfig) {
				t.Errorf("error = %v, want ErrReadConfig", err)
			}
		})
	}
}

// Ground: boundary (spec AC2) — zero and negative durations are refused for
// every duration key of the block; there is no 0 that means off (leave the
// key out, or the whole block).
// Mutation "accept nonpositive" turns it red on each row.
func TestKeepalive_NonpositiveDurationsAreRefused(t *testing.T) {
	for _, tc := range []struct{ name, lines string }{
		{"time 0s", "  keepalive:\n    time: 0s\n"},
		{"time -1s", "  keepalive:\n    time: -1s\n"},
		{"timeout 0s", "  keepalive:\n    time: 6m\n    timeout: 0s\n"},
		{"timeout -5s", "  keepalive:\n    time: 6m\n    timeout: -5s\n"},
		{"hint 0s", "  keepalive:\n    time: 6m\n    server_min_time: 0s\n"},
		{"hint -1m", "  keepalive:\n    time: 6m\n    server_min_time: -1m\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp(tc.lines))
			if !errors.Is(err, config.ErrInvalidKeepalive) {
				t.Errorf("error = %v, want ErrInvalidKeepalive", err)
			}
		})
	}
}

// Ground: contract (spec AC2) — the permission is a boolean: yes/no strings
// and numbers are refused by the decoder, not guessed at.
func TestKeepalive_NonBooleanPermissionIsRefused(t *testing.T) {
	for _, literal := range []string{`"yes"`, "1", "0", `"true"`} {
		t.Run(literal, func(t *testing.T) {
			_, err := config.Parse(withApp("  keepalive:\n    time: 6m\n    permit_without_stream: " + literal + "\n"))
			if !errors.Is(err, config.ErrReadConfig) {
				t.Errorf("error = %v, want ErrReadConfig", err)
			}
		})
	}
}

// Ground: boundary (spec AC3) — time >= max(10s, server_min_time), equality
// accepted. With the default 5m hint: 299s refused, 300s accepted. With a 1s
// hint the client floor of 10s holds: 9s refused, 10s accepted. With a 7m
// hint: 6m refused, 7m accepted. Mutations "< for <=", "min for max" and
// "no client floor" each turn a row red.
func TestKeepalive_TheMinimumBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines string
		ok    bool
	}{
		{"default hint, 299s", "  keepalive:\n    time: 299s\n", false},
		{"default hint, 300s", "  keepalive:\n    time: 300s\n", true},
		{"1s hint, 9s", "  keepalive:\n    time: 9s\n    server_min_time: 1s\n", false},
		{"1s hint, 10s", "  keepalive:\n    time: 10s\n    server_min_time: 1s\n", true},
		{"7m hint, 6m", "  keepalive:\n    time: 6m\n    server_min_time: 7m\n", false},
		{"7m hint, 7m", "  keepalive:\n    time: 7m\n    server_min_time: 7m\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse(withApp(tc.lines))
			if tc.ok {
				if err != nil {
					t.Fatalf("parse: %v, want it accepted", err)
				}
				if cfg.App.Keepalive == nil {
					t.Fatal("Keepalive = nil, want it resolved")
				}

				return
			}

			if !errors.Is(err, config.ErrInvalidKeepalive) {
				t.Fatalf("error = %v, want ErrInvalidKeepalive", err)
			}
		})
	}
}

// Ground: contract (spec AC3) — the failure shows the effective minimum, the
// larger of the client floor and the hint, so the reader knows what to write.
// Mutation "print the hint instead of the effective minimum" turns the 1s-hint
// row red.
func TestKeepalive_FailureShowsTheEffectiveMinimum(t *testing.T) {
	for _, tc := range []struct{ name, lines, want string }{
		{"default hint", "  keepalive:\n    time: 4m59s\n", "invalid app.keepalive: app.keepalive.time 4m59s is below the minimum of 5m0s"},
		{"1s hint, client floor", "  keepalive:\n    time: 9s\n    server_min_time: 1s\n", "invalid app.keepalive: app.keepalive.time 9s is below the minimum of 10s"},
		{"7m hint", "  keepalive:\n    time: 6m\n    server_min_time: 7m\n", "invalid app.keepalive: app.keepalive.time 6m0s is below the minimum of 7m0s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp(tc.lines))
			if !errors.Is(err, config.ErrInvalidKeepalive) {
				t.Fatalf("error = %v, want ErrInvalidKeepalive", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q, want it to say %q", err, tc.want)
			}
		})
	}
}

// Ground: guard — the whole spec example parses and resolves as written.
func TestKeepalive_TheSpecExampleParses(t *testing.T) {
	cfg := parseApp(t, keepaliveBlock)

	k := cfg.App.Keepalive
	if k == nil || k.Time != 6*time.Minute || k.Timeout != 20*time.Second || k.PermitWithoutStream || k.ServerMinTime != 5*time.Minute {
		t.Errorf("Keepalive = %+v, want 6m / 20s / false / 5m", k)
	}
}
