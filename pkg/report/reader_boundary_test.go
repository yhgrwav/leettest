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

package report

import "testing"

// Validation-only exporters use the same duplicate-key and framing policy
// as HTML, without decoding the document into a second tree.
func TestValidationOnlyExportersRejectAmbiguousInput(t *testing.T) {
	for _, raw := range []string{`{"nested":{"a":1,"a":2}}`, `{} null`} {
		if err := strictDecodeHTML(raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if err := strictDecodeHTML(`{"nested":{"a":1}}`); err != nil {
		t.Fatal(err)
	}
}
