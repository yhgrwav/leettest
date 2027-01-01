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

package report

import "strings"

// Keep the method row key, including any disambiguator, just as the text report does.
func methodLabel(s string) string { return strings.TrimPrefix(s, "/") }

var (
	answerFailureKeys = []string{"request_error", "overload", "failure", "bad_response"}
	otherFailureKeys  = []string{"client_error", "timed_out", "cut_off", "unreachable", "unclassified"}
)

// Only recorded status codes are safe to show; a nonstandard string may be a raw error.
func statusLabel(code string) string {
	switch code {
	case "OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND",
		"ALREADY_EXISTS", "PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION",
		"ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED", "INTERNAL", "UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED":
		return code
	default:
		return "unrecognized status"
	}
}

func categoryRow(b *strings.Builder, method, key string, count any) {
	n := num(count)
	if n == "" || n == "0" {
		return
	}
	b.WriteString("<tr><td>" + method + "</td><td>" + strings.ReplaceAll(key, "_", " ") + "</td><td>" + n + "</td></tr>\n")
}

func failureEvidence(rows []any) string {
	var cats, codes, out strings.Builder
	for _, item := range rows {
		row, _ := item.(map[string]any)
		method := esc(methodLabel(str(row, "method")))
		for _, k := range answerFailureKeys {
			categoryRow(&cats, method, k, obj(row, k)["count"])
		}
		for _, k := range otherFailureKeys {
			categoryRow(&cats, method, k, row[k])
		}
		appendStatusGroup(&codes, method, arr(row, "failure_codes"))
	}
	if cats.Len() > 0 {
		out.WriteString("<h2>Failed calls by category</h2>\n" + tableStart("Failed calls by category") + "<caption>Recorded nonzero counts by method.</caption>" +
			"<thead><tr><th scope=\"col\">Method</th><th scope=\"col\">Category</th><th scope=\"col\">Calls</th></tr></thead><tbody>\n" +
			cats.String() + "</tbody></table></div>\n")
	}
	if codes.Len() > 0 {
		out.WriteString("<h2>Failed calls by gRPC code</h2>\n" + tableStart("Failed calls by gRPC code") + "<caption>Status sent by the target or set by the client.</caption>" +
			"<thead><tr><th scope=\"col\">Code</th><th scope=\"col\">Source</th>" +
			"<th scope=\"col\">Calls</th></tr></thead>\n" + codes.String() + "</table></div>\n")
	}
	return out.String()
}

// Write the method label once, irrespective of how many distinct status rows
// were recorded. HTML output stays linear in the saved report size.
func appendStatusGroup(b *strings.Builder, method string, entries []any) {
	started := false
	for _, entry := range entries {
		c, _ := entry.(map[string]any)
		n := num(c["count"])
		if n == "0" {
			continue
		}
		if !started {
			b.WriteString("<tbody><tr><th scope=\"rowgroup\" colspan=\"3\">" + method + "</th></tr>\n")
			started = true
		}
		source := "unavailable"
		if from, ok := c["from_target"].(bool); ok {
			source = "client"
			if from {
				source = "target"
			}
		}
		b.WriteString("<tr><td>" + statusLabel(str(c, "code")) + "</td><td>" +
			source + "</td><td>" + n + "</td></tr>\n")
	}
	if started {
		b.WriteString("</tbody>\n")
	}
}
