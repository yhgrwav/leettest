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

// binEncoding is canonical Base64: '+' and '/' rather than the URL-safe '-' and
// '_', and padding that does not fit a whole group is refused. Strict matters:
// without it "AR==" would decode to 0xff, dropping bits the writer meant.
var binEncoding = base64.StdEncoding.Strict()

// binAlphabet is every character a canonical Base64 value may hold: the standard
// letters, digits, '+' and '/', plus the '=' that pads a short final group. A
// space, CR or LF is outside it, so the decoder refuses them even though Go's
// base64 would skip them — spec §3 forbids whitespace inside a -bin value.
const binAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="

// decodeCanonicalBase64 returns the bytes of a canonical Base64 string, or a
// reason why it is not one. It never returns half-decoded data, and a reason
// names no position and repeats no part of the value: the value may be a secret,
// and the reason goes into an error message.
func decodeCanonicalBase64(value string) ([]byte, string) {
	if value == "" {
		return nil, ""
	}

	// Go's base64 skips CR/LF/space; canonical Base64 as the spec defines it does
	// not carry them, so refuse any character outside the alphabet before decoding.
	if !isBinAlphabet(value) {
		return nil, "the value is not canonical Base64: letters A to Z, a to z, 0 to 9, + and / with padding"
	}

	data, err := binEncoding.DecodeString(value)
	if err != nil {
		// The words of the alphabet are spelled out, and no part of the value is
		// quoted back: it may be a secret.
		return nil, "the value is not canonical Base64: letters A to Z, a to z, 0 to 9, + and / with padding"
	}

	return data, ""
}

// isBinAlphabet reports whether every byte of value is a canonical Base64
// character. It runs before decoding so that whitespace and any stray byte are
// refused rather than silently skipped by the standard decoder.
func isBinAlphabet(value string) bool {
	for i := 0; i < len(value); i++ {
		if !strings.ContainsRune(binAlphabet, rune(value[i])) {
			return false
		}
	}

	return true
}
