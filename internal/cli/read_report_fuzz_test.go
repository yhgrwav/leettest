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
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Ground: contract — compare reads exactly one saved report. The selected
// mode keeps integer microseconds exactly; extra fields are not measurements.
func FuzzReadReport(f *testing.F) {
	f.Add("run", 1, []byte("9007199254740993"))
	f.Add("breakpoint", 1, []byte("9223372036854775807"))
	f.Add("run", 1, []byte("9223372036854775808"))
	f.Add("breakpoint", 1, []byte(`"42"`))
	f.Add("run", 1, []byte("7.5"))
	f.Add("run", 1, []byte("1}{}"))
	f.Add("compare", 1, []byte("1"))
	f.Add("run", 2, []byte("1"))

	f.Fuzz(func(t *testing.T, mode string, version int, value []byte) {
		if len(mode) > 64 || len(value) > 4096 {
			return
		}

		// If not a single JSON value, submit the malformed bytes as the
		// entire document. Leading whitespace makes a BOM here data.
		raw := append([]byte{'\n'}, value...)
		if json.Valid(value) {
			modeJSON, err := json.Marshal(mode)
			if err != nil {
				t.Fatal(err)
			}
			raw = fmt.Appendf(nil, `{"schema_version":%d,"mode":%s,"future":{"samples":[1e1000]},`, version, modeJSON)
			if mode == "breakpoint" {
				raw = fmt.Appendf(raw, `"settings":{"warmup_us":%s}}`, value)
			} else {
				raw = fmt.Appendf(raw, `"duration_us":%s}`, value)
			}
		}

		path := filepath.Join(t.TempDir(), "report.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ReadReport(path)
		// JSON null leaves a non-pointer integer at its zero value.
		var us int64
		var numberErr error
		token := string(bytes.Trim(value, " \t\r\n"))
		if token != "null" {
			us, numberErr = strconv.ParseInt(token, 10, 64)
		}
		wantOK := json.Valid(value) && numberErr == nil && version == 1 && (mode == "run" || mode == "breakpoint")
		if (err == nil) != wantOK {
			t.Fatalf("read success = %t, want %t", err == nil, wantOK)
		}
		if err != nil {
			return
		}
		if got.Mode != mode || (mode == "run" && got.Run.DurationUS != us) ||
			(mode == "breakpoint" && got.Search.Settings.WarmupUS != us) {
			t.Fatal("reader changed the mode or the integer measurement")
		}
	})
}
