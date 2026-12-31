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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract - resolved configuration retains each limit exactly and
// validates aliases as strictly as the same mapping written out in full.
func TestStreamLimitsThroughAlias(t *testing.T) {
	for _, tc := range []struct {
		count string
		valid bool
	}{{"3", true}, {"'3'", false}, {"1.5", false}, {"null", false}} {
		raw := validYAML + "      data:\n        example: &limits {max_duration: 1s, max_messages: " + tc.count + ", stall_timeout: 70ms}\n      stream: *limits\n"
		cfg, err := config.Parse([]byte(raw))
		if !tc.valid {
			if err == nil || !strings.Contains(err.Error(), "max_messages") {
				t.Errorf("count %s: %v; want max_messages error", tc.count, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		s := cfg.Load.Calls[0].Stream
		if s == nil || s.MaxDuration != time.Second || s.MaxMessages == nil || *s.MaxMessages != 3 || s.StallTimeout == nil || *s.StallTimeout != 70*time.Millisecond {
			t.Fatalf("limits %+v", s)
		}
	}
}
