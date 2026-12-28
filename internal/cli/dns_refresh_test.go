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
	"strings"
	"testing"
	"time"
)

// Ground: contract (criterion 8) — a run with a refresh discloses it in the
// notes and warns after a failure; one without says nothing.
func TestDNSRefreshNotes(t *testing.T) {
	if got := English.dnsRefreshNotes(nil); got != nil {
		t.Errorf("notes without a refresh: %q", got)
	}

	clean := English.dnsRefreshNotes(&DNSRefresh{Every: time.Minute, Lookups: 3})
	if len(clean) != 1 || !strings.Contains(clean[0], "every 1m0s") || !strings.Contains(clean[0], "slot") {
		t.Errorf("notes of a clean refresh: %q", clean)
	}

	failed := English.dnsRefreshNotes(&DNSRefresh{Every: time.Minute, Lookups: 3, Failures: 1, FailingAtEnd: true, LastError: "no such host"})
	if len(failed) != 2 || !strings.Contains(failed[1], "stale") || !strings.Contains(failed[1], "no such host") {
		t.Errorf("notes of a failed refresh: %q", failed)
	}
}
