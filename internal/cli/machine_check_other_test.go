// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !(linux || darwin)

package cli

import "testing"

// Ground: contract — a platform without a supported FD limit cannot report a
// finite or unlimited value by guessing from unrelated OS resource counters.
func TestMachineCheck_UnsupportedFileLimit(t *testing.T) {
	if got := readFileLimit(); got != (fileLimit{}) {
		t.Errorf("unsupported file limit must be unknown, got %+v", got)
	}
}
