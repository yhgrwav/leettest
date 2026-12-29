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
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — app.dns_refresh_interval reaches the sender, and a dry
// run, which only checks, starts no refresh.
func TestSenderOptions_CarryTheDNSRefresh(t *testing.T) {
	app := &config.App{Connections: 2, DNSRefresh: time.Minute}

	for _, tc := range []struct {
		dryRun bool
		on     bool
	}{{false, true}, {true, false}} {
		opts, _, err := senderOptions(app, tc.dryRun)
		if err != nil {
			t.Fatal(err)
		}
		if on := opts.DNSRefresh != nil; on != tc.on {
			t.Errorf("dry run %v: refresh %v, want %v", tc.dryRun, on, tc.on)
		} else if on && opts.DNSRefresh.Interval != time.Minute {
			t.Errorf("interval %s", opts.DNSRefresh.Interval)
		}
	}
}
