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

// Ground: boundary — with a valid factor set, the error names the key that is
// refused (hold, settle), never `factor`: the key follows the order in which
// breakpoint.Plan.Rates checks the plan.
func TestBreakpoint_TheKeyRefusedIsNamed(t *testing.T) {
	const withFactor = "    from: 100\n    factor: 2\n"
	for _, tc := range []struct {
		name, from, to, want string
	}{
		{"settle at half the hold", "    settle: 5s\n", "    settle: 15s\n", "breakpoint.settle"},
		{"settle over the hold", "    settle: 5s\n", "    settle: 40s\n", "breakpoint.settle"},
		{"a negative hold", "    hold: 30s\n", "    hold: -1s\n", "breakpoint.hold"},
		{"a zero hold", "    hold: 30s\n", "    hold: 0s\n", "breakpoint.hold"},
	} {
		yaml := strings.Replace(searchYAML, "    from: 100\n", withFactor, 1)
		yaml = strings.Replace(yaml, tc.from, tc.to, 1)
		_, err := config.Parse([]byte(yaml))
		if !errors.Is(err, config.ErrBreakpoint) {
			t.Errorf("%s: %v, want ErrBreakpoint", tc.name, err)

			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want it to name %q", tc.name, err, tc.want)
		}
		if strings.Contains(err.Error(), "breakpoint.factor") {
			t.Errorf("%s: %v, the factor is valid and must not be named", tc.name, err)
		}
	}
}

// Ground: boundary — the factor is still named when it is the key refused.
func TestBreakpoint_TheFactorIsNamedWhenItIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name, add string
	}{
		{"a factor of 1", "    from: 100\n    factor: 1\n"},
		{"factor and step", "    from: 100\n    factor: 2\n    step: 50\n"},
	} {
		_, err := config.Parse([]byte(strings.Replace(searchYAML, "    from: 100\n", tc.add, 1)))
		if !errors.Is(err, config.ErrBreakpoint) || !strings.Contains(err.Error(), "breakpoint.factor") {
			t.Errorf("%s: %v, want ErrBreakpoint naming breakpoint.factor", tc.name, err)
		}
	}
}

// Ground: contract — an empty p99 limit cannot silently turn off the limit.
func TestBreakpoint_EmptyP99LimitIsRejected(t *testing.T) {
	search := strings.Replace(searchYAML, "      timeout: 500ms\n", "      timeout: 500ms\n"+nullAnchor, 1)
	for _, value := range []string{"", " ~", " null", " *n", ` ""`, " ''"} {
		t.Run(value, func(t *testing.T) {
			yaml := strings.Replace(search, "    p99_limit: 200ms\n", "    p99_limit:"+value+"\n", 1)
			_, err := config.Parse([]byte(yaml))
			if !errors.Is(err, config.ErrBreakpoint) || !strings.Contains(err.Error(), "load.breakpoint.p99_limit") {
				t.Errorf("error = %v, want ErrBreakpoint naming load.breakpoint.p99_limit", err)
			}
		})
	}
}

// Ground: contract — omitting a p99 limit or setting zero disables it.
func TestBreakpoint_P99LimitOmissionAndExplicitValue(t *testing.T) {
	for _, tc := range []struct {
		line string
		want time.Duration
	}{
		{"", 0},
		{"    p99_limit: 0s\n", 0},
		{"    p99_limit: 200ms\n", 200 * time.Millisecond},
	} {
		yaml := strings.Replace(searchYAML, "    p99_limit: 200ms\n", tc.line, 1)
		cfg, err := config.Parse([]byte(yaml))
		if err != nil {
			t.Fatalf("parse with %q: %v", tc.line, err)
		}
		if got := cfg.Load.Breakpoint.P99Limit; got != tc.want {
			t.Errorf("p99 limit with %q = %s, want %s", tc.line, got, tc.want)
		}
	}
}
