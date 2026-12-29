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

package cli_test

import (
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — a binary header's value never reaches the screen of a dry
// run, whatever form it was written in (spec §6): a literal, a ${NAME} or a
// ${file:PATH} all show the name and the mask only. The keys here are already
// lowercased: the caller hands the printer what the loader would name them.
func TestDryRun_BinaryMetadataIsMasked(t *testing.T) {
	ok := engine.Outcome{Category: engine.CategorySuccess, Code: "OK", CodeFromTarget: true}
	call := done("m/M", healthMethod(), nil, ok, time.Millisecond)

	for _, tc := range []struct{ name, key, value string }{
		{"a literal", "x-trace-bin", "AP+A"},
		{"an environment reference", "x-context-bin", "${TRACE_CONTEXT}"},
		{"a file reference", "authorization-bin", "Bearer ${file:token.bin}"},
		{"an empty value", "x-empty-bin", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := screen(1, nil, map[string]string{tc.key: tc.value}, call)
			line, found := metadataLine(t, got)
			if !found {
				t.Fatalf("no metadata line on screen:\n%s", got)
			}
			if !strings.Contains(line, strings.ToLower(tc.key)) {
				t.Errorf("the line %q lost the name of the key", line)
			}
			if !strings.Contains(line, cli.BinaryMetadataMask) {
				t.Errorf("the line %q does not hold the mask %q", line, cli.BinaryMetadataMask)
			}
			if tc.value != "" && strings.Contains(line, tc.value) {
				t.Errorf("the line %q prints the value", line)
			}
			if strings.Contains(line, "AP") || strings.Contains(got, "\x00") {
				t.Errorf("screen %q holds the source string or decoded bytes", got)
			}
		})
	}
}

// Ground: contract — the text rule is untouched: an ordinary key keeps its value
// as written, and a key with "-bin" inside its name is not a binary one.
func TestDryRun_TextMetadataStaysAsWritten(t *testing.T) {
	ok := engine.Outcome{Category: engine.CategorySuccess, Code: "OK", CodeFromTarget: true}
	call := done("m/M", healthMethod(), nil, ok, time.Millisecond)

	got := screen(1, nil, map[string]string{"x-tenant": "acme", "x-bin-extra": "AP+A"}, call)
	want := "metadata: x-bin-extra: AP+A, x-tenant: acme\n"
	if !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("screen:\n%s\nwant it to end with %q", got, want)
	}
}

// Ground: contract — the suffix is judged after lowercasing, the way the loader
// judges the key; that is what makes one check cover both spellings.
func TestIsBinaryMetadataKey(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want bool
	}{
		{"x-trace-bin", true},
		{"X-Trace-Bin", true},
		{"Authorization-Bin", true},
		{"x-bin-extra", false},
		{"bin", false},
		{"-bin", true},
		{"x-trace-bin ", false},
		{"", false},
	} {
		if got := cli.IsBinaryMetadataKey(tc.key); got != tc.want {
			t.Errorf("IsBinaryMetadataKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

// metadataLine is the single metadata line of a screen.
func metadataLine(t *testing.T, screen string) (string, bool) {
	t.Helper()

	for _, line := range strings.Split(screen, "\n") {
		if strings.HasPrefix(line, "metadata: ") {
			return line, true
		}
	}

	return "", false
}
