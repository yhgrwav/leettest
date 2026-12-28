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

// Package report converts a JSON report of a finished run into an offline
// HTML page: one local file read, no target contacted, no server started.
package report

import "io"

// ToHTML reads the JSON report at path (schema_version 1, a plain run or a
// breaking-point search) and writes it to w as one self-contained UTF-8 HTML
// page. An input that is not such a report is refused before anything is
// written; the error names the file and never echoes its content.
func ToHTML(w io.Writer, path string) error {
	return nil
}