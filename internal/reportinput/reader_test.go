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

package reportinput

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDocumentProfiles(t *testing.T) {
	type fields struct{ N int64 }
	const large int64 = 9007199254740993
	for _, p := range []Profile{Compare, Summary, HTML} {
		t.Run(string(p), func(t *testing.T) {
			var got fields
			if err := Decode([]byte(`{"n":9007199254740993}`), p, &got); err != nil || got.N != large {
				t.Fatalf("valid integer: n=%d err=%v", got.N, err)
			}
			err := Decode([]byte(`{"n":1,"n":2}`), p, &got)
			if p == HTML {
				if err == nil {
					t.Fatal("duplicate key accepted")
				}
			} else if err != nil || got.N != 2 {
				t.Fatalf("legacy duplicate: n=%d err=%v", got.N, err)
			}
			if err := Decode([]byte(`{"n":1} {"secret":"CANARY"}`), p, &got); err == nil || (p != Compare && strings.Contains(err.Error(), "CANARY")) {
				t.Fatalf("trailing input: %v", err)
			}
		})
	}
	var doc map[string]any
	if err := Decode([]byte(`{"n":9007199254740993}`), HTML, &doc); err != nil || doc["n"] != json.Number("9007199254740993") {
		t.Fatalf("HTML number lost precision: %v, %v", doc, err)
	}
}

func TestSummaryInputErrorsKeepTheirMeaning(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"[]", "the report is not valid JSON"},
		{"null", "the report is not valid JSON"},
		{`{} trailing`, "trailing data after the report"},
		{`{}]`, "the report is not valid JSON"},
		{`{"n":"CANARY"}`, "the report is not valid JSON"},
	} {
		var dst struct{ N int }
		if err := Decode([]byte(tc.raw), Summary, &dst); err == nil || err.Error() != tc.want {
			t.Errorf("%q: %v, want %q", tc.raw, err, tc.want)
		}
	}
}
