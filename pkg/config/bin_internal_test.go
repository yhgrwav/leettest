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

// lettersOf is the length of a value without the '=' that close its last group.
func lettersOf(value string) int {
	return len(strings.TrimRight(value, "="))
}

// base64Len is how many bytes a canonical Base64 value of letters characters
// holds: three for each full group of four, and one or two more when the last
// group is short. A value reaches this helper with its '=' cut off.
func base64Len(letters int) int {
	full, short := letters/4, letters%4

	return full*3 + max(short-1, 0)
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
		if reason != "" {
			// Nothing of a refused value may come back: a caller must not be able to
			// send half-decoded bytes. Only a value long enough to be a secret can be
			// quoted back whole; the alphabet's own letters are named in words instead,
			// and a one-character value would collide with them.
			if len(data) != 0 {
				t.Errorf("%s decoded to %d bytes with the reason %q, want none", strconv.Quote(value), len(data), reason)
			}
			if len(value) >= 8 && strings.Contains(reason, value) {
				t.Errorf("the reason %q repeats the value", reason)
			}

			continue
		}

		if len(data) != base64Len(lettersOf(value)) {
			t.Errorf("%s decoded to %d bytes, want %d", strconv.Quote(value), len(data), base64Len(lettersOf(value)))
		}
	}
}
