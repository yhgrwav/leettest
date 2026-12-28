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
	"testing"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — a drawn record claims no coverage: the line gives the draws
// and the size of the file apart, with the mode, the replacement and the seed.
func TestDatasetLine_DrawnRecords(t *testing.T) {
	line := English.datasetLine(&engine.DatasetReport{
		File: "data/users.jsonl", Records: 4, Used: 2, UsedMax: 90, Choice: "weighted", Seed: 42, Draws: 120,
	})

	want := "  data: 120 requests drawn with replacement from users.jsonl (records in the file: 4), weighted order, seed 42"
	if line != want {
		t.Errorf("line = %q, want %q", line, want)
	}
}
