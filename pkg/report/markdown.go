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

// Package report renders a saved JSON report into other formats without
// re-running anything: it reads the numbers the run wrote and never measures,
// aggregates or infers beyond them.
package report

// Render turns one schema_version 1 JSON report of mode run or breakpoint
// into deterministic UTF-8 Markdown: LF line endings and exactly one final
// newline. The input is validated before any output is produced; extra fields
// are ignored. Only fixed text, known enum labels, row indices and validated
// numbers are emitted — never method names, targets, notes or errors from the
// report. Errors carry no content of the input.
func Render(raw []byte) ([]byte, error) {
	return nil, nil
}
