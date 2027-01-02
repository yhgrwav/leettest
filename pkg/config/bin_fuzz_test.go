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
	"bytes"
	"encoding/base64"
	"testing"
)

// Ground: boundary — a -bin header accepts exactly canonical padded Base64.
// A refused value must not hand the caller a successfully decoded prefix.
func FuzzBinaryMetadata(f *testing.F) {
	for _, seed := range []string{"", "Zg==", "Zm8=", "AP+A", "/w==", "AR==", "Zg", "AAAA!", "AA\r\nAA", "_w==", "\x00\xff"} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1024 {
			t.Skip()
		}

		// Every input also exercises a valid binary header, not just the
		// increasingly unlikely inputs that mutations leave in the alphabet.
		enc := base64.StdEncoding
		got, reason := decodeCanonicalBase64(enc.EncodeToString(raw))
		if reason != "" || !bytes.Equal(got, raw) {
			t.Fatal("canonical encoding did not preserve the bytes")
		}

		// The permissive decoder can ignore line breaks and unused pad bits.
		// Re-encoding makes either change observable without duplicating
		// the production decoder's rejection rules.
		value := string(raw)
		want, err := enc.DecodeString(value)
		canonical := err == nil && enc.EncodeToString(want) == value
		got, reason = decodeCanonicalBase64(value)
		if canonical {
			if reason != "" || !bytes.Equal(got, want) {
				t.Fatal("canonical value was refused or decoded differently")
			}
		} else if reason == "" || len(got) != 0 {
			t.Fatal("noncanonical value was accepted or returned partial bytes")
		}
	})
}
