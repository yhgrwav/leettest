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
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

const (
	maxJUnitBytes      = 64 << 20
	maxJUnitThresholds = 10000
	junitClass         = "leettest.thresholds"
)

var (
	errJUnitReport = errors.New("the JUnit input is not a supported report")
	errJUnitSize   = errors.New("the JUnit input exceeds the report size limit")
	errJUnitRows   = errors.New("the JUnit input has too many threshold rows")
)

type junitSuite struct {
	XMLName  xml.Name    `xml:"testsuite"`
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Skipped  int         `xml:"skipped,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	Failure   *junitProblem `xml:"failure,omitempty"`
	Error     *junitProblem `xml:"error,omitempty"`
}

type junitProblem struct {
	Type    string `xml:"type,attr"`
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// JUnit readers use either the attribute or the element text for diagnostics.
func newJUnitProblem(kind, message string) *junitProblem {
	return &junitProblem{Type: kind, Message: message, Body: message}
}

func (s *junitSuite) add(c junitCase) {
	s.Tests++
	if c.Failure != nil {
		s.Failures++
	}
	if c.Error != nil {
		s.Errors++
	}
	s.Cases = append(s.Cases, c)
}

// ToJUnit reads one regular file of bounded size and writes a JUnit projection
// of its stored verdicts. Converter errors never quote a path or input bytes.
// The output is buffered until validation succeeds.
func ToJUnit(w io.Writer, path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("cannot read the report file")
	}
	if info.Size() > maxJUnitBytes {
		return errJUnitSize
	}

	f, err := os.Open(path)
	if err != nil {
		return errors.New("cannot read the report file")
	}
	defer f.Close()

	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("cannot read the report file")
	}
	if info.Size() > maxJUnitBytes {
		return errJUnitSize
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxJUnitBytes+1))
	if err != nil {
		return errors.New("cannot read the report file")
	}
	out, err := RenderJUnit(raw)
	if err != nil {
		return err
	}
	if n, err := w.Write(out); err != nil || n != len(out) {
		return errors.New("writing the JUnit report failed")
	}
	return nil
}

// RenderJUnit projects a schema_version 1 saved run or search into JUnit. It
// does not recalculate a threshold or repeat the run. Only fixed labels and
// row indices leave the report, never a method name or other free-form text.
func RenderJUnit(raw []byte) ([]byte, error) {
	if len(raw) > maxJUnitBytes {
		return nil, errJUnitSize
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(raw) || strictDecodeHTML(string(raw)) != nil {
		return nil, errJUnitReport
	}

	// Map keys are exact, unlike case-insensitive struct field matching.
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || string(bytes.TrimSpace(doc["schema_version"])) != "1" {
		return nil, errJUnitReport
	}
	mode, ok := junitString(doc["mode"])
	if !ok {
		return nil, errJUnitReport
	}
	outcome, err := junitOutcome(doc, mode)
	if err != nil {
		return nil, err
	}
	suite := junitSuite{Name: junitClass}
	if outcome != nil {
		suite.add(junitCase{Name: "measurement outcome", ClassName: junitClass, Error: outcome})
	}
	if thresholdErr := addJUnitThresholds(&suite, doc["thresholds"], mode); thresholdErr != nil {
		return nil, thresholdErr
	}

	out, err := xml.MarshalIndent(suite, "", "  ")
	if err != nil {
		return nil, errors.New("cannot encode the JUnit report")
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}

func junitString(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil || s == "" {
		return "", false
	}
	return s, true
}

// junitOutcome keeps a measurement with invalid or partial data from reading
// as successful, even when no pass limits were configured. Search findings
// (broke, held, run limit) are not errors on their own.
func junitOutcome(doc map[string]json.RawMessage, mode string) (*junitProblem, error) {
	var raw json.RawMessage
	switch mode {
	case "run":
		raw = doc["outcome"]
	case "breakpoint":
		var search map[string]json.RawMessage
		if err := json.Unmarshal(doc["breakpoint"], &search); err != nil {
			return nil, errJUnitReport
		}
		raw = search["outcome"]
	default:
		return nil, errJUnitReport
	}
	outcome, ok := junitString(raw)
	if !ok {
		return nil, errJUnitReport
	}
	switch mode {
	case "run":
		switch outcome {
		case "complete":
			return nil, nil
		case "invalid", "incomplete":
			return newJUnitProblem(outcome, "measurement "+outcome), nil
		}
	case "breakpoint":
		switch outcome {
		case "broke", "broke_at_first", "held_all", "run_limit":
			return nil, nil
		case "invalid", "stopped":
			return newJUnitProblem(outcome, "measurement "+outcome), nil
		}
	}
	return newJUnitProblem("unrecognized", "unrecognized measurement outcome"), nil
}

func addJUnitThresholds(suite *junitSuite, raw json.RawMessage, mode string) error {
	// null is a reported absence of limits. A missing field is not.
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil || token != json.Delim('[') {
		return errJUnitReport
	}
	for i := 1; dec.More(); i++ {
		if i > maxJUnitThresholds {
			return errJUnitRows
		}
		var row map[string]json.RawMessage
		if decodeErr := dec.Decode(&row); decodeErr != nil {
			return errJUnitReport
		}
		c, rowErr := junitThreshold(i, row, mode)
		if rowErr != nil {
			return rowErr
		}
		suite.add(c)
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim(']') {
		return errJUnitReport
	}
	return nil
}

func knownJUnitKey(key, mode string) bool {
	if mode == "breakpoint" {
		return key == "held_rps"
	}
	switch key {
	case "p50", "p90", "p95", "p99", "p999", "errors",
		"streaming.first_message_p99_max", "streaming.duration_p99_max",
		"streaming.gap_p50_max", "streaming.gap_p95_max", "streaming.gap_p99_max",
		"streaming.messages_per_second_min", "streaming.unexpected_breaks_max", "streaming.stalled_max":
		return true
	}
	return false
}

func junitThreshold(index int, row map[string]json.RawMessage, mode string) (junitCase, error) {
	key, keyOK := junitString(row["key"])
	verdict, verdictOK := junitString(row["verdict"])
	if !keyOK || !verdictOK {
		return junitCase{}, errJUnitReport
	}
	var reason string
	if raw, present := row["reason"]; present && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if err := json.Unmarshal(raw, &reason); err != nil {
			return junitCase{}, errJUnitReport
		}
	}
	c := junitCase{ClassName: junitClass}
	if !knownJUnitKey(key, mode) {
		c.Name = fmt.Sprintf("threshold %d: unrecognized", index)
		c.Error = newJUnitProblem("unrecognized", "unrecognized threshold key")
		return c, nil
	}
	c.Name = fmt.Sprintf("threshold %d: %s", index, key)
	switch verdict {
	case "pass":
	case "fail":
		c.Failure = newJUnitProblem("limit", "the configured limit was missed")
	case "unknown":
		message := "the limit could not be decided"
		if reason != "" {
			message += ": " + labelOrUnrecognized(reason, thresholdReasonLabels)
		}
		c.Error = newJUnitProblem("undecided", message)
	default:
		c.Error = newJUnitProblem("unrecognized", "unrecognized threshold verdict")
	}
	return c, nil
}
