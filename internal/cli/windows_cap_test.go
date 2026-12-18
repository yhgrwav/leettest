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

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — the cap is visible in the text beside the windows and in
// the JSON as the list it cut; nothing was cut means an empty list, not null.
func TestWindowsCap_TextNoteAndJSONList(t *testing.T) {
	report := engine.Report{
		Methods:        make([]engine.MethodReport, 9),
		WindowsOmitted: []string{"a.B/MZ"},
	}

	notes := reportNotes(report, "")
	want := "over time: the 8 methods with the highest planned rate; 1 others omitted"
	found := false

	for _, n := range notes {
		if strings.Contains(n, want) {
			found = true
		}
	}

	if !found {
		t.Errorf("no cap note among %q", notes)
	}

	out := writeJSON(t, jsonRun(report))

	raw, ok := out["windows_omitted"].([]any)
	if !ok || len(raw) != 1 || raw[0] != "a.B/MZ" {
		t.Errorf("windows_omitted = %v, want the one cut name", out["windows_omitted"])
	}

	out = writeJSON(t, jsonRun(engine.Report{Methods: make([]engine.MethodReport, 1)}))

	if list, isList := out["windows_omitted"].([]any); !isList || len(list) != 0 {
		t.Errorf("windows_omitted = %v, want the empty list when nothing was cut", out["windows_omitted"])
	}
}
