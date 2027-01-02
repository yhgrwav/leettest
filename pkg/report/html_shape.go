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
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// shape is the type a displayed field of a schema_version 1 report has. Fields a
// shape does not name are never read, so additive ones are ignored.
type shape struct {
	kind     kind
	fields   map[string]shape // of an object
	required []string         // fields that must be present and not null
	elem     *shape           // of an array
}

type kind int

const (
	kindString kind = iota
	kindInt
	kindCount
	kindNumber
	kindBool
	kindObject
	kindArray
)

// check returns the first field of v that is not of the shape, and what is wrong
// with it. null is allowed wherever a field is not required. The name comes from
// the shape, never from the input.
func (s shape) check(v any, at string) (field, problem string) {
	if v == nil {
		return "", ""
	}

	switch s.kind {
	case kindString:
		if _, ok := v.(string); !ok {
			return at, "must be a string"
		}
	case kindInt:
		if n, ok := v.(json.Number); !ok || strings.ContainsAny(n.String(), ".eE") {
			return at, "must be an integer"
		}
	case kindCount:
		if n, ok := v.(json.Number); !ok || strings.ContainsAny(n.String(), "-.eE") {
			return at, "must be a nonnegative integer"
		}
	case kindNumber:
		if _, ok := v.(json.Number); !ok {
			return at, "must be a number"
		}
	case kindBool:
		if _, ok := v.(bool); !ok {
			return at, "must be true or false"
		}
	case kindArray:
		items, ok := v.([]any)
		if !ok {
			return at, "must be an array"
		}

		for i, item := range items {
			name := at + "[" + strconv.Itoa(i) + "]"
			if item == nil {
				return name, "must not be null"
			}

			if field, problem := s.elem.check(item, name); problem != "" {
				return field, problem
			}
		}
	case kindObject:
		return s.checkObject(v, at)
	}

	return "", ""
}

func (s shape) checkObject(v any, at string) (field, problem string) {
	object, ok := v.(map[string]any)
	if !ok {
		return at, "must be an object"
	}

	prefix := ""
	if at != "" {
		prefix = at + "."
	}

	for _, name := range s.required {
		if object[name] == nil {
			return prefix + name, "is required"
		}
	}

	names := make([]string, 0, len(s.fields))
	for name := range s.fields {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		if field, problem := s.fields[name].check(object[name], prefix+name); problem != "" {
			return field, problem
		}
	}

	return "", ""
}

// object is a shape whose fields are all of the listed kinds, plus the nested
// ones.
func object(strs, ints, bools string, nested map[string]shape, required ...string) shape {
	fields := map[string]shape{}
	for k, names := range map[kind]string{kindString: strs, kindInt: ints, kindBool: bools} {
		for name := range strings.FieldsSeq(names) {
			fields[name] = shape{kind: k}
		}
	}

	maps.Copy(fields, nested)

	return shape{kind: kindObject, fields: fields, required: required}
}

func failureShape(fields map[string]shape) map[string]shape {
	n := shape{kind: kindCount}
	for _, key := range answerFailureKeys {
		fields[key] = object("", "", "", map[string]shape{"count": n})
	}
	for _, key := range otherFailureKeys {
		fields[key] = n
	}
	fields["failure_codes"] = arrayOf(object("code", "", "from_target", map[string]shape{"count": n}, "code", "count"))
	return fields
}

func arrayOf(elem shape) shape { return shape{kind: kindArray, elem: &elem} }

var (
	textsShape    = arrayOf(shape{kind: kindString})
	quantileShape = object("", "us", "lower_bound", nil, "us")
	latencyShape  = object("", "", "", map[string]shape{
		"min": quantileShape, "p50": quantileShape, "p90": quantileShape, "p95": quantileShape,
		"p99": quantileShape, "p999": quantileShape, "max": quantileShape,
	})
	brokeStepShape = object("method", "step", "", nil)
	thresholdShape = object("method scenario key verdict reason limit_percent", "limit_us bad total limit_rps held_rps", "",
		map[string]shape{"value": quantileShape}, "key", "verdict")
	methodShape = object("method invalid_reason", "sent failed aborted not_sent observations censored", "",
		failureShape(map[string]shape{
			"windows": arrayOf(object("", "start_us p99_us", "p99_bound", nil)),
			"latency": latencyShape,
			"warmup":  object("", "calls censored", "", map[string]shape{"p50": quantileShape, "p99": quantileShape}),
		}), "method", "sent", "failed")
	scenarioShape = object("name", "iterations", "", map[string]shape{
		"categories": object("", strings.Join(categories, " "), "", nil),
		"latency":    latencyShape,
	}, "name")
	// Only the nested fields used by the search table are inspected.
	probeLatencyRow = object("", "", "", map[string]shape{
		"latency": object("", "", "", map[string]shape{
			"p99": object("", "us ns", "lower_bound", nil, "us"),
		}),
	})
	probeShape = object("kind why", "planned_rps sent_rps", "broken recovered", map[string]shape{
		"broke_step": brokeStepShape,
		"report": object("", "sent failed", "", map[string]shape{
			"invalid_reasons": textsShape,
			"methods":         arrayOf(probeLatencyRow), "scenarios": arrayOf(probeLatencyRow),
		}),
	}, "kind", "planned_rps", "broken")
)

// shapes holds each mode's displayed fields and the ones it cannot do without.
var shapes = map[string]shape{
	"run": object("mode leettest_version started_at name outcome stop_reason generator_limit",
		"duration_us planned_us warmup_us sent failed aborted not_sent not_sent_generator "+
			"not_sent_stream not_sent_connection warmup_sent warmup_failed warmup_not_sent", "",
		map[string]shape{
			"invalid_reasons": textsShape, "windows_omitted": textsShape,
			"stop": object("method limit", "failed total at_us in_flight", "",
				map[string]shape{"planned_rps": {kind: kindNumber}}),
			"thresholds": arrayOf(thresholdShape),
			"methods":    arrayOf(methodShape),
			"scenarios":  arrayOf(scenarioShape),
			"unchecked":  arrayOf(object("method reason", "", "", nil)),
		},
		"leettest_version", "started_at", "outcome", "invalid_reasons", "sent", "failed", "aborted", "not_sent",
		"methods"),
	"breakpoint": object("mode leettest_version started_at name method", "", "",
		map[string]shape{
			"invalid_reasons": textsShape,
			"thresholds":      arrayOf(thresholdShape),
			"breakpoint": object("outcome errors_limit why stop_reason scenario rate_unit latency_metric", "held_rps broke_rps", "",
				map[string]shape{"broke_step": brokeStepShape, "runs": arrayOf(probeShape)}, "outcome", "runs"),
		},
		"leettest_version", "started_at", "breakpoint"),
}
