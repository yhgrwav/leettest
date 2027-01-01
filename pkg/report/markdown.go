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

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Render turns one local schema_version 1 JSON report into a deterministic
// UTF-8 Markdown summary: LF endings, one final newline. The input is fully
// validated before anything is emitted; extra fields are ignored. Only fixed
// text, known enum labels, row indices and validated numbers reach the
// output — never method names, targets, paths, notes or error payloads from
// the report. Errors carry no input content.
func Render(raw []byte) ([]byte, error) {
	if err := strictDecode(raw); err != nil {
		return nil, err
	}
	var probe struct {
		SchemaVersion *int            `json:"schema_version"`
		Mode          string          `json:"mode"`
		Outcome       json.RawMessage `json:"outcome"`
		Breakpoint    struct {
			Outcome json.RawMessage `json:"outcome"`
		} `json:"breakpoint"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, errors.New("the report is not valid JSON")
	}
	if probe.SchemaVersion == nil || *probe.SchemaVersion != 1 {
		return nil, errors.New("unsupported report schema version")
	}
	switch probe.Mode {
	case "run", "breakpoint":
	default:
		return nil, errors.New("unsupported report mode")
	}
	// A run carries its outcome at the top level; a search nests it inside the
	// breakpoint block and has no top-level outcome at all.
	encoded := probe.Outcome
	if probe.Mode == "breakpoint" {
		encoded = probe.Breakpoint.Outcome
	}
	if len(encoded) == 0 {
		return nil, errors.New("the report has no outcome")
	}
	var outcome string
	if err := json.Unmarshal(encoded, &outcome); err != nil || outcome == "" {
		return nil, errors.New("the report outcome is malformed")
	}

	var buf bytes.Buffer
	schema := runSchema
	if probe.Mode == "breakpoint" {
		schema = breakpointSchema
	}
	if err := validateTypes(raw, schema); err != nil {
		return nil, err
	}
	buf.WriteString("# LeetTest summary\n\nmode: " + probe.Mode + "\n")
	switch probe.Mode {
	case "run":
		if err := renderRun(raw, outcome, &buf); err != nil {
			return nil, err
		}
	case "breakpoint":
		if err := renderBreakpoint(raw, outcome, &buf); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// strictDecode requires exactly one top-level JSON object and refuses trailing
// data. A field whose value has the wrong shape is not this function's call:
// encoding/json skips it, and validateTypes rejects it with its own message.
func strictDecode(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return errors.New("the report is not valid JSON")
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return errors.New("the report is not valid JSON")
	}
	var skip json.RawMessage
	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return errors.New("the report is not valid JSON")
		}
		if err := dec.Decode(&skip); err != nil {
			return errors.New("the report is not valid JSON")
		}
	}
	if _, err := dec.Token(); err != nil {
		return errors.New("the report is not valid JSON")
	}
	if dec.More() {
		return errors.New("trailing data after the report")
	}
	return nil
}

// mdKind is the set of JSON kinds the type walk names.
type mdKind int

const (
	anyKind mdKind = iota
	numKind
	strKind
	boolKind
	arrKind
	objKind
)

// mdField describes one consumed field: the kinds its value may have and, for
// an object or array, the children to descend into. A key absent from a node's
// child map is unconstrained because the summary ignores it entirely.
type mdField struct {
	kinds  []mdKind
	fields map[string]mdField
	items  *mdField
}

func accepts(kinds []mdKind, k mdKind) bool {
	for _, want := range kinds {
		if want == k {
			return true
		}
	}
	return false
}

// runSchema lists the keys Render reads out of a mode "run" report. Null is
// accepted everywhere: a null means the field is absent, and the renderer
// labels that itself ("none", "-") rather than inventing a value.
var runSchema = map[string]mdField{
	"schema_version":  {kinds: []mdKind{anyKind, numKind}},
	"mode":            {kinds: []mdKind{anyKind, strKind}},
	"outcome":         {kinds: []mdKind{anyKind, strKind}},
	"invalid_reasons": {kinds: []mdKind{anyKind, arrKind}, items: &mdField{kinds: []mdKind{anyKind, strKind}}},
	"stop_reason":     {kinds: []mdKind{anyKind, strKind}},
	"schedule": {kinds: []mdKind{anyKind, objKind}, fields: map[string]mdField{
		"exact":             {kinds: []mdKind{anyKind, boolKind}},
		"not_exact_reasons": {kinds: []mdKind{anyKind, arrKind}, items: &mdField{kinds: []mdKind{anyKind, strKind}}},
	}},
	"methods": {kinds: []mdKind{anyKind, arrKind}, items: &mdField{fields: map[string]mdField{
		"method":   {kinds: []mdKind{anyKind, strKind}},
		"sent":     {kinds: []mdKind{anyKind, numKind}},
		"failed":   {kinds: []mdKind{anyKind, numKind}},
		"aborted":  {kinds: []mdKind{anyKind, numKind}},
		"not_sent": {kinds: []mdKind{anyKind, numKind}},
		"rps":      {kinds: []mdKind{anyKind, numKind}},
		"latency":  {kinds: []mdKind{anyKind, objKind}, fields: map[string]mdField{"p99": {kinds: []mdKind{anyKind, objKind}}}},
		"streaming": {kinds: []mdKind{anyKind, objKind}, fields: map[string]mdField{
			"first_message": {kinds: []mdKind{anyKind, objKind}, fields: map[string]mdField{
				"p99": {kinds: []mdKind{anyKind, objKind}, fields: quantileSchema},
			}},
		}},
	}}},
	"thresholds": {kinds: []mdKind{anyKind, arrKind}, items: &mdField{fields: map[string]mdField{
		"method":  {kinds: []mdKind{anyKind, strKind}},
		"key":     {kinds: []mdKind{anyKind, strKind}},
		"verdict": {kinds: []mdKind{anyKind, strKind}},
		"reason":  {kinds: []mdKind{anyKind, strKind}},
	}}},
}

// breakpointSchema lists the keys Render reads out of a mode "breakpoint"
// report; the nested runs of a search are deliberately not described, so their
// free text and numbers stay unread.
var breakpointSchema = map[string]mdField{
	"schema_version":  {kinds: []mdKind{anyKind, numKind}},
	"mode":            {kinds: []mdKind{anyKind, strKind}},
	"invalid_reasons": {kinds: []mdKind{anyKind, arrKind}, items: &mdField{kinds: []mdKind{anyKind, strKind}}},
	"breakpoint": {kinds: []mdKind{anyKind, objKind}, fields: map[string]mdField{
		"outcome":        {kinds: []mdKind{anyKind, strKind}},
		"held_rps":       {kinds: []mdKind{anyKind, numKind}},
		"broke_rps":      {kinds: []mdKind{anyKind, numKind}},
		"stop_reason":    {kinds: []mdKind{anyKind, strKind}},
		"rate_unit":      {kinds: []mdKind{anyKind, strKind}},
		"latency_metric": {kinds: []mdKind{anyKind, strKind}},
	}},
}

// quantileSchema validates the latency block deeply enough to trust a p99 that
// reaches the table: us must be a number if present, lower_bound a bool.
var quantileSchema = map[string]mdField{
	"us":          {kinds: []mdKind{anyKind, numKind}},
	"lower_bound": {kinds: []mdKind{anyKind, boolKind}},
}

// kindOf names the JSON kind of one decoded value.
func kindOf(v any) mdKind {
	switch v.(type) {
	case nil:
		return anyKind
	case bool:
		return boolKind
	case string:
		return strKind
	case float64:
		return numKind
	case []any:
		return arrKind
	case map[string]any:
		return objKind
	}
	return objKind
}

// validateTypes walks every key Render consumes and refuses one whose value has
// a kind the summary cannot read faithfully: encoding/json leaves such a field
// at its zero value, so a string "1000" or a fractional count would silently
// render as a real measurement. The walk keeps no copy of the input, so nothing
// here can leak into output or into an error message.
func validateTypes(raw []byte, top map[string]mdField) error {
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return errors.New("the report is malformed")
	}
	if err := checkFields(tree, top); err != nil {
		return err
	}
	return checkQuantiles(tree)
}

func checkFields(obj map[string]any, schema map[string]mdField) error {
	for key, spec := range schema {
		val, ok := obj[key]
		if !ok {
			continue
		}
		if !accepts(spec.kinds, kindOf(val)) {
			return errors.New("a consumed field holds a value of the wrong type")
		}
		switch v := val.(type) {
		case map[string]any:
			if err := checkFields(v, spec.fields); err != nil {
				return err
			}
		case []any:
			if spec.items == nil {
				continue
			}
			for _, item := range v {
				child, ok := item.(map[string]any)
				if !ok {
					if !accepts(spec.items.kinds, kindOf(item)) {
						return errors.New("a consumed field holds a value of the wrong type")
					}
					continue
				}
				if err := checkFields(child, spec.items.fields); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkQuantiles descends the two levels into methods[].latency.p99, which the
// table reads digit by digit.
func checkQuantiles(obj map[string]any) error {
	methods, ok := obj["methods"].([]any)
	if !ok {
		return nil
	}
	for _, item := range methods {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		lat, ok := m["latency"].(map[string]any)
		if !ok {
			continue
		}
		p99, ok := lat["p99"].(map[string]any)
		if !ok {
			continue
		}
		if err := checkFields(p99, quantileSchema); err != nil {
			return err
		}
	}
	return nil
}

type mdQuantile struct {
	US         int64 `json:"us"`
	LowerBound bool  `json:"lower_bound"`
}

// Streaming was introduced with explicit quantile values and precision flags.
// Missing evidence must not become an observed zero or a precise value.
type mdStreamQuantile struct {
	US         *int64 `json:"us"`
	LowerBound *bool  `json:"lower_bound"`
}

type mdStream struct {
	FirstMessage struct {
		P99 *mdStreamQuantile `json:"p99"`
	} `json:"first_message"`
}

type mdMethod struct {
	Method  string   `json:"method"`
	Sent    int64    `json:"sent"`
	Failed  int64    `json:"failed"`
	Aborted int64    `json:"aborted"`
	NotSent int64    `json:"not_sent"`
	RPS     *float64 `json:"rps"`
	Latency struct {
		P99 *mdQuantile `json:"p99"`
	} `json:"latency"`
	Streaming *mdStream `json:"streaming"`
}

type mdThreshold struct {
	Method  string  `json:"method"`
	Key     string  `json:"key"`
	Verdict string  `json:"verdict"`
	Reason  *string `json:"reason"`
}

type mdSchedule struct {
	Exact           bool     `json:"exact"`
	NotExactReasons []string `json:"not_exact_reasons"`
}

type mdRunReport struct {
	InvalidReasons []string      `json:"invalid_reasons"`
	StopReason     *string       `json:"stop_reason"`
	Schedule       *mdSchedule   `json:"schedule"`
	Methods        []mdMethod    `json:"methods"`
	Thresholds     []mdThreshold `json:"thresholds"`
}

var runOutcomes = map[string]bool{"complete": true, "invalid": true, "incomplete": true}

var invalidReasonLabels = map[string]string{
	"in_flight_cap":        "in_flight_cap",
	"nothing_measured":     "nothing_measured",
	"flow_starved":         "flow_starved",
	"clock_step":           "clock_step",
	"generator_late":       "generator_late",
	"thresholds_undecided": "thresholds_undecided",
	"clock_too_coarse":     "clock_too_coarse",
	"seq_overflow":         "seq_overflow",
	"error_spike":          "error_spike",
	"dataset_exhausted":    "dataset_exhausted",
}

var scheduleReasonLabels = map[string]string{
	"no_precise_sleep": "no_precise_sleep",
	"gomaxprocs":       "gomaxprocs",
	"timer_resolution": "timer_resolution",
}

var thresholdKeys = map[string]bool{
	"p99": true, "p95": true, "p90": true, "p50": true,
	"errors": true, "client_errors": true, "rps": true,
	"sent": true, "failed": true, "aborted": true, "not_sent": true,
	"duration":                          true,
	"streaming.first_message_p99_max":   true,
	"streaming.duration_p99_max":        true,
	"streaming.gap_p50_max":             true,
	"streaming.gap_p95_max":             true,
	"streaming.gap_p99_max":             true,
	"streaming.messages_per_second_min": true,
	"streaming.unexpected_breaks_max":   true,
	"streaming.stalled_max":             true,
}

var thresholdVerdicts = map[string]bool{"pass": true, "fail": true, "unknown": true}

// thresholdReasonLabels names the reasons pkg/threshold can attach to an
// unknown verdict (see pkg/threshold/threshold.go). A code outside this set
// stays "unrecognized": the summary never guesses at a reason it does not know.
var thresholdReasonLabels = map[string]string{
	"incomplete":       "incomplete",
	"invalid":          "invalid",
	"few_observations": "few_observations",
	"run_limit":        "run_limit",
	"generator":        "generator",
	"stream":           "stream",
	"client_errors":    "client_errors",
	"nothing_sent":     "nothing_sent",
	"censored":         "censored",
}

func labelOrUnrecognized(code string, known map[string]string) string {
	if label, ok := known[code]; ok {
		return label
	}
	return "unrecognized"
}

func renderRun(raw []byte, outcome string, buf *bytes.Buffer) error {
	if !runOutcomes[outcome] {
		return errors.New("unknown run outcome")
	}
	var r mdRunReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return errors.New("the run report is malformed")
	}
	for _, m := range r.Methods {
		if m.RPS != nil && (math.IsNaN(*m.RPS) || math.IsInf(*m.RPS, 0)) {
			return errors.New("a consumed rate value is malformed")
		}
	}
	for _, th := range r.Thresholds {
		if !thresholdKeys[th.Key] {
			return errors.New("unknown threshold key")
		}
		if !thresholdVerdicts[th.Verdict] {
			return errors.New("unknown threshold verdict")
		}
	}

	buf.WriteString("outcome: " + outcome + "\n")
	buf.WriteString("stop reason: " + stopLabel(r.StopReason) + "\n")
	buf.WriteString("invalid reasons: " + reasonList(r.InvalidReasons, invalidReasonLabels) + "\n")
	buf.WriteString("schedule: " + scheduleLabel(r.Schedule) + "\n")
	if outcome == "incomplete" {
		buf.WriteString("\npartial data: the run did not complete; numbers below cover only what was sent\n")
	}

	buf.WriteString("\n## Methods\n\n")
	mixedMetrics := false
	for _, m := range r.Methods {
		if m.Streaming != nil {
			mixedMetrics = true
			break
		}
	}
	if mixedMetrics {
		buf.WriteString("| # | sent/s | sent | failed | aborted | not_sent | p99 metric | p99 (us) |\n")
		buf.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	} else {
		buf.WriteString("| # | sent/s | sent | failed | aborted | not_sent | p99 (us) |\n")
		buf.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	}
	rowOf := make(map[string]int, len(r.Methods))
	for i, m := range r.Methods {
		rowOf[m.Method] = i + 1
		p99 := "-"
		metric := "unary"
		if m.Streaming != nil {
			metric = "first message"
			if q := m.Streaming.FirstMessage.P99; q != nil && q.US != nil && q.LowerBound != nil {
				if *q.US < 0 {
					return errors.New("a consumed latency value is malformed")
				}
				p99 = strconv.FormatInt(*q.US, 10)
				if *q.LowerBound {
					p99 = "≥" + p99
				}
			}
		} else if m.Latency.P99 != nil {
			p99 = strconv.FormatInt(m.Latency.P99.US, 10)
			if m.Latency.P99.LowerBound {
				p99 = "≥" + p99
			}
		}
		if mixedMetrics {
			p99 = metric + " | " + p99
		}
		fmt.Fprintf(buf, "| %d | %s | %d | %d | %d | %d | %s |\n",
			i+1, floatCell(m.RPS), m.Sent, m.Failed, m.Aborted, m.NotSent, p99)
	}

	buf.WriteString("\n## Thresholds\n\n")
	if r.Thresholds == nil {
		if hasKey(raw, "thresholds") {
			buf.WriteString("no limits configured\n")
		} else {
			buf.WriteString("unavailable\n")
		}
		return nil
	}
	buf.WriteString("| row | key | verdict | reason |\n")
	buf.WriteString("| --- | --- | --- | --- |\n")
	for _, th := range r.Thresholds {
		row := "-"
		if n, ok := rowOf[th.Method]; ok {
			row = strconv.Itoa(n)
		}
		reason := "-"
		if th.Reason != nil {
			reason = labelOrUnrecognized(*th.Reason, thresholdReasonLabels)
		}
		fmt.Fprintf(buf, "| %s | %s | %s | %s |\n", row, th.Key, th.Verdict, reason)
	}
	return nil
}

type mdBreakpointBlock struct {
	HeldRPS       *float64 `json:"held_rps"`
	BrokeRPS      *float64 `json:"broke_rps"`
	StopReason    *string  `json:"stop_reason"`
	RateUnit      string   `json:"rate_unit"`
	LatencyMetric *string  `json:"latency_metric"`
}

type mdBreakpointReport struct {
	InvalidReasons []string           `json:"invalid_reasons"`
	Breakpoint     *mdBreakpointBlock `json:"breakpoint"`
}

var breakpointOutcomes = map[string]bool{
	"broke": true, "broke_at_first": true, "held_all": true,
	"run_limit": true, "stopped": true, "invalid": true,
}

var breakpointStopLabels = map[string]string{
	"dataset_exhausted": "dataset_exhausted",
	"requested":         "requested",
}

func renderBreakpoint(raw []byte, outcome string, buf *bytes.Buffer) error {
	if !breakpointOutcomes[outcome] {
		return errors.New("unknown breakpoint outcome")
	}
	var r mdBreakpointReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return errors.New("the breakpoint report is malformed")
	}
	if r.Breakpoint == nil {
		return errors.New("the breakpoint report has no search block")
	}
	bp := r.Breakpoint
	for _, v := range []*float64{bp.HeldRPS, bp.BrokeRPS} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return errors.New("a consumed rate value is malformed")
		}
	}
	if bp.RateUnit != "calls" && bp.RateUnit != "iterations" {
		return errors.New("unknown rate unit")
	}

	buf.WriteString("outcome: " + outcome + "\n")
	buf.WriteString("rate unit: " + bp.RateUnit + "\n")
	if bp.LatencyMetric != nil {
		if *bp.LatencyMetric == "first_message" {
			buf.WriteString("latency metric: first message p99\n")
		} else {
			buf.WriteString("latency metric: unrecognized\n")
		}
	}
	stop := "none"
	if bp.StopReason != nil {
		stop = labelOrUnrecognized(*bp.StopReason, breakpointStopLabels)
	}
	buf.WriteString("stop reason: " + stop + "\n")
	buf.WriteString("invalid reasons: " + reasonList(r.InvalidReasons, invalidReasonLabels) + "\n")

	switch outcome {
	case "broke":
		writeRate(buf, "held_rps", bp.HeldRPS)
		writeRate(buf, "broke_rps", bp.BrokeRPS)
	case "broke_at_first":
		buf.WriteString("no demonstrated held rate\n")
		writeRate(buf, "broke_rps", bp.BrokeRPS)
	case "held_all":
		writeRate(buf, "held_rps", bp.HeldRPS)
		buf.WriteString("lower bound: the search ended without breaking; capacity is at least the held rate\n")
	default: // run_limit, stopped, invalid
		writeRate(buf, "held_rps", bp.HeldRPS)
		writeRate(buf, "broke_rps", bp.BrokeRPS)
		buf.WriteString("no capacity estimate\n")
	}
	return nil
}

func writeRate(buf *bytes.Buffer, name string, v *float64) {
	if v == nil {
		return
	}
	fmt.Fprintf(buf, "%s: %s\n", name, strconv.FormatFloat(*v, 'f', -1, 64))
}

func floatCell(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func stopLabel(s *string) string {
	if s == nil {
		return "none"
	}
	switch *s {
	case "error_spike", "seq_overflow", "dataset_exhausted", "requested":
		return *s
	}
	return "unrecognized"
}

func reasonList(codes []string, known map[string]string) string {
	if len(codes) == 0 {
		return "none"
	}
	labels := make([]string, len(codes))
	for i, c := range codes {
		labels[i] = labelOrUnrecognized(c, known)
	}
	return strings.Join(labels, ", ")
}

func scheduleLabel(s *mdSchedule) string {
	if s == nil || s.NotExactReasons == nil {
		return "none"
	}
	if len(s.NotExactReasons) == 0 {
		return "exact"
	}
	labels := make([]string, len(s.NotExactReasons))
	for i, c := range s.NotExactReasons {
		labels[i] = labelOrUnrecognized(c, scheduleReasonLabels)
	}
	return "not exact (" + strings.Join(labels, ", ") + ")"
}

// hasKey reports whether the top-level JSON object carries the key at all,
// distinguishing an explicit null from an absent field.
func hasKey(raw []byte, key string) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return false
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return false
		}
		name, _ := k.(string)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return false
		}
		if name == key {
			return true
		}
	}
	return false
}
