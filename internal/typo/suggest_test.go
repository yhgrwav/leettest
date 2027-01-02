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

package typo

import (
	"strings"
	"testing"
)

// Ground: boundary - only a unique, bounded, safe candidate is actionable.
func TestSuggest(t *testing.T) {
	for _, tc := range []struct {
		input string
		names []string
		want  string
	}{
		{"cmopare", []string{"compare", "check"}, "compare"},
		{"bac", []string{"abc"}, "abc"},
		{strings.Repeat("x", 126) + "ab", []string{strings.Repeat("x", 126) + "ba"}, strings.Repeat("x", 126) + "ba"},
		{"verion", []string{"version", "inspect"}, "version"},
		{"compare", []string{"compare", "compares"}, ""},
		{"cot", []string{"cat", "cut"}, ""},
		{"cot", []string{"cat", "cat"}, "cat"},
		{"longunknown", []string{"init"}, ""},
		{"secret;\n", []string{"secret"}, ""},
		{"cot", []string{"ca<br>"}, ""},
		{strings.Repeat("x", 129), []string{strings.Repeat("x", 128)}, ""},
	} {
		if got := Suggest(tc.input, tc.names); got != tc.want {
			t.Errorf("%q %v: got %q want %q", tc.input, tc.names, got, tc.want)
		}
	}
}
