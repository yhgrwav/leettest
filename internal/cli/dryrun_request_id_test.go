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
	"bytes"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
)

func TestDryRunRequestIDRedactsLaterRequestAndBeforeTruncation(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	m := mixMethod(t)
	var out bytes.Buffer
	responseMask, requestMask := cli.DryRunRedactorsWithRequestIDs(nil, nil, nil, exactIDRanges(id))
	p := &cli.DryRunPrinter{W: &out, Total: 1, Redact: responseMask, RedactRequestIDs: requestMask}
	// A prior response value can be used as a later request. The presentation
	// masks it; it does not change the protobuf payload or result.
	payload := mixText(t, m, "later request "+id)
	p.Call(done(m.Path, m, payload, engine.Outcome{
		Category: engine.CategorySuccess, Code: "OK", Response: mixText(t, m, "reply "+id),
	}, time.Millisecond))
	if text := out.String(); strings.Contains(text, id) || !strings.Contains(text, "later request [request-id]") || !strings.Contains(text, "reply [request-id]") {
		t.Fatal("request or response preview was not masked")
	}
	// The ID crosses the display cut. Redacting only the final block would
	// disclose the initial hex digits after truncation.
	out.Reset()
	p.Call(done(m.Path, m, payload, targetSays(codes.PermissionDenied, strings.Repeat("x", 4090)+id), time.Millisecond))
	if strings.Contains(out.String(), id[:6]) {
		t.Fatal("partial ID escaped at the presentation cut")
	}
}

// exactIDRanges stands in for the opted-in sender's captured ID ranges.
func exactIDRanges(id string) func(string) [][2]int {
	return func(s string) [][2]int {
		var matches [][2]int
		for i := 0; i+len(id) <= len(s); i++ {
			if s[i:i+len(id)] == id {
				matches = append(matches, [2]int{i, i + len(id)})
			}
		}
		return matches
	}
}

// A credential and a generated ID can overlap. Redaction in either order
// would break the other match and leak a substring. Union both exact ranges
// in the original text, for status/reply and for later request previews.
func TestDryRunRequestIDAndCredentialOverlap(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ name, secret, body string }{
		{"secret first", "LEFT" + id[:10], "LEFT" + id},
		{"ID first", id[20:] + "RIGHT", id + "RIGHT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := map[string]string{"authorization": "Bearer ${FIXTURE}"}
			lookup := func(name string) (string, bool) { return tc.secret, name == "FIXTURE" }
			response, request := cli.DryRunRedactorsWithRequestIDs(raw, lookup, nil, exactIDRanges(id))
			original := "before " + tc.body + " after"
			for _, mask := range []func(string) string{response, request} {
				if got := mask(original); got != "before [request-id] after" {
					t.Fatal("overlapping evidence left unmasked")
				}
			}
			if got := response(tc.secret); got != "${FIXTURE}" {
				t.Fatal("ordinary metadata masking changed")
			}
			if got := request(tc.secret); got != tc.secret {
				t.Fatal("request without an ID no longer shows caller-provided data")
			}
		})
	}
}
