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
)

// Ground: contract (keepalive) — a refused ping policy is said once, in every
// report language, and not at all without the evidence.
func TestClosesNotes_PingPolicyRejected(t *testing.T) {
	if got := English.closesNotes(&CloseStats{}); len(got) != 0 {
		t.Errorf("notes %q without evidence, want none", got)
	}

	got := English.closesNotes(&CloseStats{PingRejected: true})
	if len(got) != 1 || !strings.Contains(got[0], "too_many_pings") {
		t.Errorf("notes %q, want the one warning", got)
	}
}
