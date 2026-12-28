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
	"encoding/base64"
	"strings"
)

// binEncoding is Base64 with '+', '/' and required padding. Strict matters:
// without it "AR==" would decode, dropping bits the writer set.
var binEncoding = base64.StdEncoding.Strict()

// notBase64 is the whole reason for a refusal: it names no position and repeats
// nothing of the value, which may be a secret.
const notBase64 = "the value is not canonical Base64: letters A to Z, a to z, 0 to 9, + and / with padding"

// decodeCanonicalBase64 returns the bytes of a canonical Base64 string, or a
// reason why it is not one, never half-decoded data.
func decodeCanonicalBase64(value string) (data []byte, reason string) {
	// The standard decoder skips CR and LF; a canonical value holds none.
	if strings.ContainsAny(value, "\r\n") {
		return nil, notBase64
	}

	data, err := binEncoding.DecodeString(value)
	if err != nil {
		return nil, notBase64
	}

	return data, ""
}
