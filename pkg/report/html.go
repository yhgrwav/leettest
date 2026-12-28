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

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// errDuplicateKey is what decodeHTMLSource reports for an object that names one key
// twice, at any depth. encoding/json tolerates it, so the document is walked by
// hand: a report whose keys are ambiguous is not a report this page can render.
var errDuplicateKey = errors.New("an object repeats a key")

// ToHTML reads the JSON report at path (schema_version 1, a plain run or a
// breaking-point search) and writes it to w as one self-contained UTF-8 HTML
// page. An input that is not such a report is refused before anything is
// written; the error names the file and never echoes its content.
//
// The page shows an allowlist of fields. The target address, the config
// passport, raw settings and free-form notes are left out on purpose; method
// names can still identify a service, so a page is shareable only as far as
// those names may appear.
func ToHTML(w io.Writer, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("report-html: cannot read %s: %w", path, err)
	}

	doc, err := decodeReport(raw, path)
	if err != nil {
		return err
	}

	var body string

	switch str(doc, "mode") {
	case "run":
		body = renderHTMLRun(doc)
	case "breakpoint":
		body = renderHTMLBreakpoint(doc)
	default:
		return fmt.Errorf("report-html: %s: unknown mode: want \"run\" or \"breakpoint\"", path)
	}

	// The whole page is buffered, so a rejection above leaves w untouched.
	if _, err := io.WriteString(w, body); err != nil {
		return fmt.Errorf("report-html: cannot write the page: %w", err)
	}

	return nil
}

// decodeReport accepts exactly one JSON object with schema_version 1 and
// optional surrounding whitespace. Counts are decoded through json.Number so a
// value past 2^53 keeps every digit instead of rounding through float64.
func decodeReport(raw []byte, path string) (map[string]any, error) {
	fail := func(what string) (map[string]any, error) {
		return nil, fmt.Errorf("report-html: %s: %s", path, what)
	}

	text, err := decodeText(raw, path)
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return fail("the file holds no JSON document")
	}

	if !strings.HasPrefix(trimmed, "{") {
		return fail("want one JSON object, the document starts with something else")
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()

	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return fail(cleanReason(err))
	}

	if err := decodeHTMLSource(trimmed, path); err != nil {
		return nil, err
	}

	var head struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal([]byte(trimmed), &head); err != nil {
		return fail(cleanReason(err))
	}

	if head.SchemaVersion != 1 {
		return fail("unsupported schema_version " + strconv.Itoa(head.SchemaVersion) + ": this build reads version 1")
	}

	if err := typed(doc, path); err != nil {
		return nil, err
	}

	return doc, nil
}

// decodeHTMLSource walks the document's tokens, which is how a duplicate key inside
// a nested object is found, and requires that nothing follows the first value.
func decodeHTMLSource(trimmed, path string) error {
	fail := func(what string) error {
		return fmt.Errorf("report-html: %s: %s", path, what)
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()

	if err := walkValue(dec); err != nil {
		if errors.Is(err, errDuplicateKey) {
			return fail(err.Error())
		}

		return fail(cleanReason(err))
	}

	if err := dec.Decode(new(any)); err == nil {
		return fail("more than one JSON document in the file")
	} else if !errors.Is(err, io.EOF) && !isTrailingGarbage(err) {
		return fail(cleanReason(err))
	}

	return nil
}

// walkValue consumes one value; walkObject consumes an object whose opening
// delimiter the caller already read, rejecting a key it has seen at this level.
func walkValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}

	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			return walkObject(dec)
		}

		for dec.More() {
			if err := walkValue(dec); err != nil {
				return err
			}
		}

		_, err := dec.Token()

		return err
	default:
		return nil
	}
}

func walkObject(dec *json.Decoder) error {
	seen := map[string]bool{}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}

		key, ok := keyTok.(string)
		if !ok {
			return errDuplicateKey
		}

		if seen[key] {
			return errDuplicateKey
		}

		seen[key] = true

		if err := walkValue(dec); err != nil {
			return err
		}
	}

	_, err := dec.Token()

	return err
}

// typed checks the fields the page renders are of the type a schema_version 1
// report promises. A count that holds a string is not a count, and printing
// whatever arrived would pass a broken report off as a measurement.
func typed(doc map[string]any, path string) error {
	fail := func(field, want string) error {
		return fmt.Errorf("report-html: %s: %s must be %s", path, field, want)
	}

	mustString := func(keys ...string) error {
		for _, key := range keys {
			if v, ok := doc[key]; ok && v != nil {
				if _, ok := v.(string); !ok {
					return fail(key, "a string")
				}
			}
		}

		return nil
	}

	mustCount := func(keys ...string) error {
		for _, key := range keys {
			v, ok := doc[key]
			if !ok || v == nil {
				continue
			}

			if _, ok := v.(json.Number); !ok {
				return fail(key, "an integer")
			}
		}

		return nil
	}

	if err := mustString("mode", "outcome", "name", "leettest_version", "started_at"); err != nil {
		return err
	}

	if err := mustCount("sent", "failed", "aborted", "not_sent"); err != nil {
		return err
	}

	if reasons, ok := doc["invalid_reasons"]; ok && reasons != nil {
		list, ok := reasons.([]any)
		if !ok {
			return fail("invalid_reasons", "an array of strings")
		}

		for _, item := range list {
			if _, ok := item.(string); !ok {
				return fail("invalid_reasons", "an array of strings")
			}
		}
	}

	if rows, ok := doc["methods"]; ok && rows != nil {
		list, ok := rows.([]any)
		if !ok {
			return fail("methods", "an array of objects")
		}

		for _, item := range list {
			if _, ok := item.(map[string]any); !ok {
				return fail("methods", "an array of objects")
			}
		}
	}

	return nil
}

// isTrailingGarbage says the decoder stopped at content after the first
// document rather than inside it, which the caller reports as two documents.
func isTrailingGarbage(err error) bool {
	msg := cleanReason(err)

	return strings.Contains(msg, "invalid character") || strings.Contains(msg, "unexpected end")
}

// decodeText returns the file as UTF-8 text, turning a byte-order-marked
// UTF-16 document the way config.UTF8Text does and refusing one that looks
// like UTF-16 without a mark rather than reading it as Latin-1.
func decodeText(raw []byte, path string) (string, error) {
	switch {
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
		return string(utf16.Decode(units(raw[2:], binary.LittleEndian))), nil
	case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		return string(utf16.Decode(units(raw[2:], binary.BigEndian))), nil
	}

	if utf16Likely(raw) {
		return "", fmt.Errorf("report-html: %s: the file looks like UTF-16 without a byte-order mark; re-save it as UTF-8", path)
	}

	if !utf8.Valid(raw) {
		return "", fmt.Errorf("report-html: %s: the file is not valid UTF-8", path)
	}

	return string(raw), nil
}

func units(raw []byte, order binary.ByteOrder) []uint16 {
	out := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		out = append(out, order.Uint16(raw[i:]))
	}

	return out
}

// utf16Likely says the bytes read as mostly ASCII UTF-16 even though no mark
// announced one: an even length whose same half is NUL throughout.
func utf16Likely(raw []byte) bool {
	if len(raw) < 4 || len(raw)%2 != 0 {
		return false
	}

	low, high := 0, 0
	for i := 0; i+1 < len(raw); i += 2 {
		if raw[i] == 0 {
			high++
		}

		if raw[i+1] == 0 {
			low++
		}
	}

	half := len(raw) / 2

	return low >= half || high >= half
}

func cleanReason(err error) string {
	msg := err.Error()
	if idx := strings.Index(msg, "json: "); idx == 0 {
		msg = msg[len("json: "):]
	}

	return msg
}

// esc writes s with every HTML-significant character escaped, so no part of a
// report can become markup. The equals sign goes too: leaving it plain would let
// an attribute fragment survive the escape intact — harmless inside text but not
// something to rely on if a field is ever printed into a tag.
func esc(s string) string {
	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		case '=':
			b.WriteString("&#61;")
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// num prints a number field digit-exactly, from json.Number or a Go number.
func num(v any) string {
	switch n := v.(type) {
	case json.Number:
		return n.String()
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(n)
	case string:
		return n
	}

	return ""
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)

	return s
}

// has reports whether the object carries the key at all, which is how a
// measured zero stays apart from a count the run never produced.
func has(m map[string]any, key string) bool {
	if m == nil {
		return false
	}

	_, ok := m[key]

	return ok && m[key] != nil
}

func obj(m map[string]any, key string) map[string]any {
	o, _ := m[key].(map[string]any)

	return o
}

func arr(m map[string]any, key string) []any {
	a, _ := m[key].([]any)

	return a
}

// list prints a string array, naming the empty case rather than printing an
// empty cell that could pass for a measurement.
func list(m map[string]any, key string) string {
	items := arr(m, key)
	if len(items) == 0 {
		return "-"
	}

	parts := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			parts = append(parts, s)
		}
	}

	if len(parts) == 0 {
		return "-"
	}

	return strings.Join(parts, ", ")
}

// count prints a counter: the exact digits, or unavailable when the report
// holds null for it.
func count(m map[string]any, key string) string {
	if !has(m, key) {
		return "unavailable"
	}

	return num(m[key])
}

// dash prints a nullable scalar as a dash when the report set it to null.
func dash(m map[string]any, key string) string {
	if !has(m, key) {
		return "-"
	}

	switch v := m[key].(type) {
	case string:
		if v == "" {
			return "-"
		}

		return v
	case json.Number, bool:
		return num(v)
	}

	return "-"
}

// msFromUS prints a duration in the unit a reader of the report expects: whole
// milliseconds when the microseconds divide by a thousand, so a 100ms limit and
// a 100ms measurement read alike. A threshold's limit always goes through here;
// a latency keeps its microsecond digits unless they round away nothing.
func msFromUS(v string) string {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return v
	}

	if n%1000 == 0 {
		return strconv.FormatInt(n/1000, 10) + "ms"
	}

	return strconv.FormatFloat(float64(n)/1000, 'f', -1, 64) + "ms"
}

// usDuration prints a duration field of the report — elapsed time, not a
// measured latency — in the same milliseconds-when-exact form.
func usDuration(v string) string {
	if v == "" || v == "unavailable" {
		return "unavailable"
	}

	if _, err := strconv.ParseInt(v, 10, 64); err != nil {
		return esc(v)
	}

	return msFromUS(v)
}

// quantile prints one latency figure under its key, keeping the lower-bound
// qualifier a censored observation carries and naming a null unavailable.
func quantile(m map[string]any, key string) string {
	q := obj(m, key)
	if q == nil {
		return "unavailable"
	}

	text := msFromUS(num(q["us"]))
	if lower, _ := q["lower_bound"].(bool); lower {
		return "at least " + text
	}

	return text
}

// page wraps a body in the offline document: inline CSS only, no script, no
// remote asset, a print layout, and text labels beside every colour.
func page(title, body string) string {
	return "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
		"<title>" + esc(title) + "</title>\n<style>\n" + css + "\n</style>\n</head>\n<body>\n" + body +
		"\n</body>\n</html>\n"
}

const css = `body{font:14px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;color:#111;background:#fff;margin:1.5rem;max-width:70rem}
h1{font-size:1.4rem;margin:0 0 .25rem}h2{font-size:1.1rem;margin:1.6rem 0 .5rem;border-bottom:1px solid #ccc;padding-bottom:.2rem}
h3{font-size:1rem;margin:1.2rem 0 .4rem}p{margin:.4rem 0}ul{margin:.3rem 0 .6rem 1.2rem;padding:0}
table{border-collapse:collapse;width:100%;margin:.5rem 0 1rem;font-size:.9rem}
caption{text-align:left;font-weight:700;padding:.3rem 0}
th,td{border:1px solid #bbb;padding:.25rem .45rem;text-align:left;vertical-align:top}
th{background:#f2f2f2}
.num{text-align:right;font-variant-numeric:tabular-nums}
.badge{display:inline-block;border:1px solid currentColor;padding:0 .35rem;font-weight:700}
.pass{color:#0a6b1d}.fail{color:#a1111c}.unknown{color:#8a5a00}
.dl{display:grid;grid-template-columns:repeat(auto-fit,minmax(11rem,1fr));gap:.4rem;margin:.5rem 0 1rem}
.dl div{border:1px solid #ddd;padding:.35rem .5rem}.dl dt{font-size:.75rem;text-transform:uppercase;letter-spacing:.03em;color:#555}
.dl dd{margin:.15rem 0 0;font-size:1.05rem;word-break:break-all}
.note{color:#555;font-size:.85rem}
@media print{body{margin:0;max-width:none}h2{page-break-after:avoid}tr{page-break-inside:avoid}}`

func badge(class, text string) string {
	return `<span class="badge ` + class + `">` + esc(text) + `</span>`
}

func stat(label, value string) string {
	return "<div><dt>" + esc(label) + "</dt><dd>" + esc(value) + "</dd></div>"
}

// verdictClass maps an outcome or verdict word to a chip class. The word
// itself is printed, so the meaning survives without colour.
func verdictClass(word string) string {
	switch word {
	case "complete", "pass", "held", "success", "measured":
		return "pass"
	case "invalid", "incomplete", "fail", "broke", "error":
		return "fail"
	default:
		return "unknown"
	}
}

// renderHTMLRun shows a cli.JSONReport: header evidence first, then totals,
// thresholds, per-method rows and the sections a run can carry.
func renderHTMLRun(doc map[string]any) string {
	var b strings.Builder

	outcome := str(doc, "outcome")

	b.WriteString("<h1>LeetTest run report</h1>\n")
	b.WriteString("<p>Mode <strong>" + esc(str(doc, "mode")) + "</strong>; outcome " +
		badge(verdictClass(outcome), outcome) + ".</p>\n")
	b.WriteString("<p>Name " + esc(dash(doc, "name")) + "</p>\n")

	if reasons := arr(doc, "invalid_reasons"); len(reasons) > 0 {
		b.WriteString("<p>The measurement is invalid because: <strong>" + esc(list(doc, "invalid_reasons")) +
			"</strong>.</p>\n")
	} else {
		b.WriteString("<p>The measurement is valid: no invalid reason is recorded.</p>\n")
	}

	if stop := str(doc, "stop_reason"); stop != "" {
		b.WriteString("<p>Stop reason <strong>" + esc(stop) + "</strong></p>\n")
	}

	if limit := str(doc, "generator_limit"); limit != "" {
		b.WriteString("<p>Generator limitation <strong>" + esc(limit) + "</strong></p>\n")
	}

	b.WriteString(totals(doc))

	if section := thresholds(arr(doc, "thresholds")); section != "" {
		b.WriteString(section)
	}

	if section := stopEvidence(obj(doc, "stop")); section != "" {
		b.WriteString(section)
	}

	if section := methods(arr(doc, "methods")); section != "" {
		b.WriteString(section)
	}

	if section := scenarios(arr(doc, "scenarios")); section != "" {
		b.WriteString(section)
	}

	if omitted := arr(doc, "windows_omitted"); len(omitted) > 0 {
		b.WriteString("<h2>Windows omitted</h2>\n<p>No time-window breakdown was written for <strong>" +
			esc(list(doc, "windows_omitted")) + "</strong>: windows omitted there.</p>\n")
	}

	b.WriteString("<h2>What this page leaves out</h2>\n<p>The target address, the configuration passport, raw " +
		"settings and free-form notes are not shown. Method names can still identify a service, so share the page " +
		"only where those names may appear.</p>\n")

	return page("LeetTest run report", b.String())
}

// totals separates the three kinds of call that did not answer: failed while
// in flight, aborted, and never sent, plus the warm-up measured apart.
func totals(doc map[string]any) string {
	var b strings.Builder

	b.WriteString("<h2>Totals</h2>\n<div class=\"dl\">\n")
	b.WriteString(stat("Duration", usDuration(num(doc["duration_us"]))))
	b.WriteString(stat("Planned duration", usDuration(num(doc["planned_duration_us"]))))
	b.WriteString(stat("Warm-up", usDuration(num(doc["warmup_us"]))))
	b.WriteString(stat("Started at", dash(doc, "started_at")))
	b.WriteString(stat("LeetTest version", dash(doc, "leettest_version")))
	b.WriteString("</div>\n<div class=\"dl\">\n")
	b.WriteString(stat("Sent", count(doc, "sent")))
	b.WriteString(stat("Failed", count(doc, "failed")))
	b.WriteString(stat("Aborted", count(doc, "aborted")))
	b.WriteString(stat("Not sent", count(doc, "not_sent")))
	b.WriteString(stat("Not sent by generator", count(doc, "not_sent_generator")))
	b.WriteString(stat("Not sent waiting for a stream", count(doc, "not_sent_stream")))
	b.WriteString(stat("Not sent waiting for a connection", count(doc, "not_sent_connection")))
	b.WriteString(stat("Warm-up sent", count(doc, "warmup_sent")))
	b.WriteString("</div>\n")

	if unchecked := obj(doc, "unchecked"); len(unchecked) > 0 {
		b.WriteString("<h3>Categories the run did not check</h3>\n<table><caption>Counts kept outside the "+
			"scored categories.</caption><thead><tr><th scope=\"col\">Category</th>"+
			"<th scope=\"col\" class=\"num\">Count</th></tr></thead><tbody>\n")
		for _, key := range sortedKeys(unchecked) {
			b.WriteString("<tr><td>" + esc(key) + "</td><td class=\"num\">" + esc(num(unchecked[key])) + "</td></tr>\n")
		}

		b.WriteString("</tbody></table>\n")
	}

	return b.String()
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}

// thresholds renders every configured check, keeping an undecidable verdict and
// its reason visible beside the ones that decided.
func thresholds(list []any) string {
	if len(list) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString("<h2>Thresholds</h2>\n<table><caption>Each configured threshold with its verdict and why; "+
		"an undecidable verdict stays undecidable.</caption><thead><tr><th scope=\"col\">Method</th>"+
		"<th scope=\"col\">Key</th><th scope=\"col\">Verdict</th><th scope=\"col\">Value</th>"+
		"<th scope=\"col\">Limit</th><th scope=\"col\">Reason</th></tr></thead><tbody>\n")

	for _, item := range list {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}

		verdict := str(row, "verdict")

		value := quantile(row, "value")
		limit := limitOf(row)

		// A missed limit says so in words beside the FAIL chip: colour alone
		// must not carry the fact. The wording is assembled from already
		// escaped pieces, so a limit written as text cannot become markup.
		verdictCell := badge(verdictClass(verdict), strings.ToUpper(verdict))
		switch verdict {
		case "fail":
			verdictCell += `<span class="note"> — missed the limit of ` + esc(limit) + `</span>`
		case "unknown":
			verdictCell += `<span class="note"> — undecidable on this run</span>`
		}

		b.WriteString("<tr><td>" + esc(dash(row, "method")) + "</td><td>" + esc(str(row, "key")) + "</td><td>" +
			verdictCell + "</td><td>" + esc(value) +
			"</td><td>" + esc(limit) + "</td><td>" + esc(dash(row, "reason")) + "</td></tr>\n")
	}

	b.WriteString("</tbody></table>\n")

	return b.String()
}

// limitOf prints a threshold's limit in the unit the check was configured in.
func limitOf(row map[string]any) string {
	switch {
	case has(row, "limit_us"):
		return msFromUS(num(row["limit_us"]))
	case has(row, "limit_percent"):
		return num(row["limit_percent"])
	case has(row, "limit_rps"):
		return num(row["limit_rps"]) + " rps"
	case has(row, "held_rps"):
		return "held " + num(row["held_rps"]) + " rps"
	}

	return "-"
}

func stopEvidence(stop map[string]any) string {
	if stop == nil {
		return ""
	}

	var b strings.Builder

	b.WriteString("<h2>Stop evidence</h2>\n<div class=\"dl\">\n")
	b.WriteString(stat("Method", dash(stop, "method")))
	b.WriteString(stat("Failed", count(stop, "failed")))
	b.WriteString(stat("Total", count(stop, "total")))
	b.WriteString(stat("Limit", count(stop, "limit")))
	b.WriteString(stat("At", usDuration(num(stop["at_us"]))))
	b.WriteString(stat("In flight", count(stop, "in_flight")))
	b.WriteString(stat("Planned rps", count(stop, "planned_rps")))
	b.WriteString("</div>\n")

	return b.String()
}

// methods renders one row per method with counters and latency percentiles,
// naming a zero as a measured zero and an absent percentile as unavailable.
func methods(rows []any) string {
	if len(rows) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString("<h2>Methods</h2>\n<table><caption>Per-method counters and latency percentiles. A zero is a "+
		"measured zero; unavailable means the report holds no value for it.</caption><thead><tr>"+
		"<th scope=\"col\">Method</th><th scope=\"col\">Row</th><th scope=\"col\" class=\"num\">Sent</th>"+
		"<th scope=\"col\" class=\"num\">Failed</th><th scope=\"col\" class=\"num\">Aborted</th>"+
		"<th scope=\"col\" class=\"num\">Not sent</th><th scope=\"col\" class=\"num\">Observations</th>"+
		"<th scope=\"col\" class=\"num\">Censored</th><th scope=\"col\">min</th><th scope=\"col\">p50</th>"+
		"<th scope=\"col\">p90</th><th scope=\"col\">p95</th><th scope=\"col\">p99</th><th scope=\"col\">p99.9</th>"+
		"<th scope=\"col\">max</th></tr></thead><tbody>\n")

	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}

		latency := obj(row, "latency")

		b.WriteString("<tr><td>" + esc(str(row, "method")) + "</td><td>")

		if reason := str(row, "invalid_reason"); reason != "" {
			b.WriteString(badge("unknown", "not measured: "+reason))
		} else {
			b.WriteString(badge("pass", "measured"))
		}

		b.WriteString("</td>")

		for _, key := range []string{"sent", "failed", "aborted", "not_sent", "observations", "censored"} {
			b.WriteString("<td class=\"num\">" + esc(count(row, key)) + "</td>")
		}

		for _, key := range []string{"min", "p50", "p90", "p95", "p99", "p999", "max"} {
			b.WriteString("<td>" + esc(quantile(latency, key)) + "</td>")
		}

		b.WriteString("</tr>\n")

		if warm := obj(row, "warmup"); warm != nil {
			b.WriteString("<tr><td colspan=\"15\" class=\"note\">Warm-up measured apart from the run: calls ")
			b.WriteString(esc(count(warm, "calls")) + ", p50 " + esc(quantile(warm, "p50")) + ", p99 ")
			b.WriteString(esc(quantile(warm, "p99")) + ", censored answers " +
				esc(count(warm, "censored")) + ".</td></tr>\n")
		}
	}

	b.WriteString("</tbody></table>\n")

	return b.String()
}

func scenarios(rows []any) string {
	if len(rows) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString("<h2>Scenarios</h2>\n<table><caption>Scenario iterations split by how they ended."+
		"</caption><thead><tr><th scope=\"col\">Scenario</th><th scope=\"col\" class=\"num\">Iterations</th>"+
		"<th scope=\"col\" class=\"num\">Success</th><th scope=\"col\" class=\"num\">Request error</th>"+
		"<th scope=\"col\" class=\"num\">Failure</th><th scope=\"col\" class=\"num\">Timed out</th>"+
		"<th scope=\"col\" class=\"num\">Aborted</th><th scope=\"col\" class=\"num\">Unclassified</th>"+
		"<th scope=\"col\">p50</th><th scope=\"col\">p99</th></tr></thead><tbody>\n")

	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}

		cats := obj(row, "categories")
		latency := obj(row, "latency")

		b.WriteString("<tr><td>" + esc(str(row, "name")) + "</td><td class=\"num\">" +
			esc(count(row, "iterations")) + "</td>")

		for _, key := range []string{"success", "request_error", "failure", "timed_out", "aborted", "unclassified"} {
			b.WriteString("<td class=\"num\">" + esc(count(cats, key)) + "</td>")
		}

		b.WriteString("<td>" + esc(quantile(latency, "p50")) + "</td><td>" + esc(quantile(latency, "p99")) +
			"</td></tr>\n")
	}

	b.WriteString("</tbody></table>\n")

	return b.String()
}

// renderHTMLBreakpoint shows a cli.BreakpointReport: the search's own outcome and
// bounds live under "breakpoint", not at the top level. It states the bounds the
// search actually reached and never invents an exact capacity.
func renderHTMLBreakpoint(doc map[string]any) string {
	bp := obj(doc, "breakpoint")
	if bp == nil {
		bp = doc
	}

	var b strings.Builder

	outcome := str(bp, "outcome")

	b.WriteString("<h1>LeetTest breaking-point report</h1>\n")
	b.WriteString("<p>Mode <strong>" + esc(str(doc, "mode")) + "</strong>; outcome " +
		badge(verdictClass(outcome), outcome) + ".</p>\n")
	b.WriteString("<p>Name " + esc(dash(doc, "name")) + "</p>\n")

	if method := str(doc, "method"); method != "" {
		b.WriteString("<p>Method <strong>" + esc(method) + "</strong></p>\n")
	}

	if scenario := str(bp, "scenario"); scenario != "" {
		b.WriteString("<p>Scenario <strong>" + esc(scenario) + "</strong></p>\n")
	}

	if stop := str(bp, "stop_reason"); stop != "" {
		b.WriteString("<p>Stop reason <strong>" + esc(stop) + "</strong></p>\n")
	}

	if reasons := arr(doc, "invalid_reasons"); len(reasons) > 0 {
		b.WriteString("<p>The deciding run is invalid because: <strong>" + esc(list(doc, "invalid_reasons")) +
			"</strong>.</p>\n")
	}

	b.WriteString("<div class=\"dl\">\n")
	b.WriteString(stat("Held rps", count(bp, "held_rps")))
	b.WriteString(stat("Broke rps", count(bp, "broke_rps")))
	b.WriteString(stat("errors_limit", dash(bp, "errors_limit")))
	b.WriteString(stat("Why", dash(bp, "why")))
	b.WriteString(stat("Rate unit", dash(bp, "rate_unit")))
	b.WriteString(stat("Started at", dash(doc, "started_at")))
	b.WriteString(stat("LeetTest version", dash(doc, "leettest_version")))
	b.WriteString("</div>\n")

	b.WriteString("<h2>Bounds</h2>\n<p>" + boundsSentence(bp) + "</p>\n")

	if section := probes(arr(bp, "runs")); section != "" {
		b.WriteString(section)
	}

	if section := thresholds(arr(doc, "thresholds")); section != "" {
		b.WriteString(section)
	}

	b.WriteString("<h2>What this page leaves out</h2>\n<p>The target address, the configuration passport, raw "+
		"settings and free-form notes are not shown. A search that broke gives an upper bound and one that held "+
		"gives a lower bound: neither is an exact capacity.</p>\n")

	return page("LeetTest breaking-point report", b.String())
}

// boundsSentence states what the search proved in words: which rate was held,
// where it broke, and — when the search ran out of planned steps rather than out
// of headroom — that it gave out before naming an upper bound.
func boundsSentence(bp map[string]any) string {
	held := count(bp, "held_rps")
	broke := count(bp, "broke_rps")
	outcome := str(bp, "outcome")

	switch {
	case outcome == "run_limit":
		return "The search gave out at its own run limit before the system's capacity did: it held " + esc(held) +
			" rps and the last step reached " + esc(broke) + " rps without proving a breaking point. No capacity " +
			"is established."
	case broke != "unavailable" && held != "unavailable":
		return "The system held " + esc(held) + " rps and broke at " + esc(broke) +
			" rps, so the capacity sits between those two rates."
	case broke != "unavailable":
		return "The system broke at " + esc(broke) + " rps and no lower rate is recorded as held, so the capacity " +
			"has an upper bound only."
	case held != "unavailable":
		return "The system held " + esc(held) + " rps without breaking, so the capacity is at least that; the " +
			"search never reached an upper bound."
	}

	return "The search produced no usable bound."
}

func probes(rows []any) string {
	if len(rows) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString("<h2>Steps</h2>\n<table><caption>Each step of the search: the rate it planned, the rate it "+
		"sent, whether it broke and what stopped it. The step column is the place in a scenario flow."+
		"</caption><thead><tr><th scope=\"col\">Kind</th><th scope=\"col\" class=\"num\">Planned rps</th>"+
		"<th scope=\"col\" class=\"num\">Sent rps</th><th scope=\"col\">Result</th><th scope=\"col\">Why</th>"+
		"<th scope=\"col\">Broke step</th><th scope=\"col\">Recovered</th></tr></thead><tbody>\n")

	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}

		result := "held"
		class := "pass"

		if broken, _ := row["broken"].(bool); broken {
			result = "broke"
			class = "fail"
		}

		recovered := "-"
		if rec, ok := row["recovered"].(bool); ok {
			recovered = strconv.FormatBool(rec)
		}

		b.WriteString("<tr><td>" + esc(dash(row, "kind")) + "</td><td class=\"num\">" +
			esc(count(row, "planned_rps")) + "</td><td class=\"num\">" + esc(count(row, "sent_rps")) +
			"</td><td>" + badge(class, result) + "</td><td>" + esc(dash(row, "why")) + "</td><td class=\"num\">" +
			esc(brokeStep(row)) + "</td><td>" + esc(recovered) + "</td></tr>\n")
	}

	b.WriteString("</tbody></table>\n")

	return b.String()
}

// brokeStep prints the 1-based place in a flow where a run first broke, or a
// dash for a plain call, which has no steps.
func brokeStep(row map[string]any) string {
	step := obj(row, "broke_step")
	if step == nil {
		return "-"
	}

	return count(step, "step") + " " + dash(step, "method")
}
