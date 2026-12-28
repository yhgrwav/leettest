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

package config

import (
	"strconv"
	"strings"
	"testing"
)

// base64Len is how many bytes n characters of canonical Base64 hold.
func base64Len(n int) int {
	return n / 4 * 3
}

// Ground: signal — the decoder reads untrusted input from a config and must
// return a reason instead of panicking on any of it.
func TestDecodeCanonicalBase64_NeverPanicsAndNamesNoValue(t *testing.T) {
	for _, value := range []string{
		"", "=", "==", "===", "====", "A", "AA", "AAA", "AAAA", "AAP+", "/w==", "8P+A",
		"\x00", "\xff", "\n", "\r\n", "AAAAAA==", "=AAA", "A=AA", "AA=A", "AAA=", "AAP=A=",
		strings.Repeat("A", 1<<16), "AP+" + strings.Repeat("A", 7),
	} {
		data, reason := decodeCanonicalBase64(value)
		if reason == "" && len(data) != base64Len(len(value)) {
			t.Errorf("%s decoded to %d bytes, want %d", strconv.Quote(value), len(data), base64Len(len(value)))
		}
		if reason != "" && strings.Contains(reason, value) && value != "" {
			t.Errorf("the reason %q repeats the value", reason)
		}
	}
}
