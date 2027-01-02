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

package prometheus

import (
	"strings"
	"testing"
)

// Ground: contract — the additional series overlaps request_error; it does not replace it.
func TestExpectedStatusesSeries(t *testing.T) {
	v := View{Started: true, Methods: []Method{{Name: "api.S/Get", Calls: [11]int64{2, 1}, ExpectedStatuses: map[string]int64{"NOT_FOUND": 1}}}}
	var b strings.Builder
	if err := Render(&b, v); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []string{`leettest_calls_total{method="api.S/Get",category="request_error"} 1`, `leettest_expected_status_total{method="api.S/Get",code="NOT_FOUND"} 1`} {
		if !strings.Contains(b.String(), sample) {
			t.Fatal("missing", sample)
		}
	}
	b.Reset()
	v.Methods[0].ExpectedStatuses = nil
	if err := Render(&b, v); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "leettest_expected_status_total") {
		t.Fatal("new family exposed without an expected status")
	}
}
