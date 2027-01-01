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
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/yhgrwav/leettest/internal/typo"
)

// callDatasetPath and callTimeoutPath match a key of a call or of a part of a flow.
var callDatasetPath = regexp.MustCompile(`^\$\.load\.(?:calls\[\d+\]|flows\[\d+\]\.parts\[\d+\])\.(dataset|dataset_format|dataset_order|dataset_seed|dataset_reuse|dataset_weights|templates)$`)

var callTimeoutPath = regexp.MustCompile(`^\$\.load\.(calls\[\d+\]|flows\[\d+\]\.parts\[\d+\])\.timeout$`)

// callExtractPath matches the extract of a call.
var callExtractPath = regexp.MustCompile(`^\$\.load\.calls\[\d+\]\.extract$`)

// callStagesPath matches the stages of a call.
var callStagesPath = regexp.MustCompile(`^\$\.load\.calls\[\d+\]\.stages$`)

// callRateKeyPath matches stages and the keys it stands in place of.
var callRateKeyPath = regexp.MustCompile(`^(\$\.load\.calls\[\d+\])\.(rps|duration|stages)$`)

// passPath matches a pass section of a call, of a step or of the search and,
// when the match has a key, a limit inside it.
var passPath = regexp.MustCompile(`^\$\.(load\.calls\[\d+\](\.steps\[\d+\])?|load\.breakpoint)\.pass(\.[A-Za-z0-9_]+)?$`)

// iterationPassPath is the separate, whole-scenario pass and its limits.
var iterationPassPath = regexp.MustCompile(`^\$\.load\.calls\[\d+\]\.iteration_pass(\.[A-Za-z0-9_]+)?$`)

// scenarioKeyPath matches scenario and steps of a call, stepKeyPath a key of
// one step.
var (
	scenarioKeyPath = regexp.MustCompile(`^\$\.load\.calls\[(\d+)\]\.(scenario|steps)$`)
	stepKeyPath     = regexp.MustCompile(`^\$\.load\.calls\[(\d+)\]\.steps\[(\d+)\]\.([^.\[\]]+)$`)
)

// stepKeysLater are the keys of a call that a step will take, and does not yet:
// refused by name, so the user does not read them as typos.
var stepKeysLater = map[string]bool{
	"dataset_reuse": true, "rps": true, "duration": true,
}

// stepDatasetKeys are the dataset keys a step takes, as a call does.
var stepDatasetKeys = map[string]bool{"dataset": true, "dataset_format": true, "dataset_order": true, "dataset_seed": true, "dataset_weights": true}

// errorsLimitPath is the search's errors_limit: left with no value it would
// be read as left out, and the search would run at the default without a word.
const errorsLimitPath = "$.load.breakpoint.errors_limit"

// emptyKeyErrors is the error of each key that must not be written with no value.
var emptyKeyErrors = map[string]error{
	"dataset":         ErrEmptyDatasetPath,
	"dataset_format":  ErrDatasetFormat,
	"dataset_order":   ErrDatasetOrder,
	"dataset_seed":    ErrDatasetSeed,
	"dataset_reuse":   ErrDatasetReuse,
	"dataset_weights": ErrDatasetWeights,
	"templates":       ErrTemplatesValue,
}

// noValueRule is what is said of a key written with no value: the error it
// is, and the hint that follows it.
type noValueRule struct {
	err  error
	hint string
}

// noValueKeys holds the keys at a fixed path that are refused with no value,
// each read by the decoder as left out. The message does not repeat the path:
// the sentinel names the key.
var noValueKeys = map[string]noValueRule{
	"$.app.mode":                            {ErrInvalidMode, "no value"},
	"$.load.stop_on_errors":                 {ErrInvalidStopOnErrors, "has no value: write a percent such as 5%, or leave the key out"},
	"$.app.metadata_refresh":                {ErrInvalidMetadataRefresh, "has no value: write a duration such as 5m, or leave the key out"},
	"$.app.idle_timeout":                    {ErrInvalidIdleTimeout, "has no value: write a duration such as 5m, or leave the key out"},
	"$.app.keepalive":                       {ErrInvalidKeepalive, "has no value: write time and the rest, or leave the key out"},
	"$.app.keepalive.time":                  {ErrInvalidKeepalive, "time has no value: write a duration such as 6m, or leave the key out"},
	"$.app.keepalive.timeout":               {ErrInvalidKeepalive, "timeout has no value: write a duration such as 20s, or leave the key out"},
	"$.app.keepalive.permit_without_stream": {ErrInvalidKeepalive, "permit_without_stream has no value: write true or false, or leave the key out"},
	"$.app.keepalive.server_min_time":       {ErrInvalidKeepalive, "server_min_time has no value: write a duration such as 5m, or leave the key out"},
	"$.app.histograms_file":                 {ErrInvalidHistogramsFile, "has no value: write a path, or leave the key out"},
	"$.app.dns_refresh_interval":            {ErrInvalidDNSRefresh, "has no value: write a duration such as 5m, or leave the key out"},
}

// noValueRuleOf is the rule for a path refused with no value: a key of
// noValueKeys, or a pass section and each limit inside it (passPath), which
// name themselves by path.
func noValueRuleOf(path string) (noValueRule, bool) {
	if rule, ok := noValueKeys[path]; ok {
		return rule, true
	}
	if callStagesPath.MatchString(path) {
		return noValueRule{ErrStages, strings.TrimPrefix(path, "$.") + " has no value: write the stages or leave the key out"}, true
	}
	if passPath.MatchString(path) || iterationPassPath.MatchString(path) {
		return noValueRule{ErrThreshold, strings.TrimPrefix(path, "$.") + " has no value: write the limit or leave it out"}, true
	}

	return noValueRule{}, false
}

// emptyDurationErrorOf names durations for which both null and an empty
// string need a path-specific error before decoding.
func emptyDurationErrorOf(path string) error {
	switch {
	case callTimeoutPath.MatchString(path):
		return ErrInvalidTimeout
	case path == "$.load.breakpoint.p99_limit":
		return ErrBreakpoint
	default:
		return nil
	}
}

// checkTree runs the checks the decoder cannot make, on the parsed tree of the
// file. It returns the parser's error for a file that does not parse. An
// anchor name defined twice is refused alone, before the rest (see
// collectAnchors), so every alias has one anchor. Then, all errors in file
// order, it refuses:
//   - a key written with no value, which the decoder reads as left out:
//     app.mode, app.metadata_refresh, app.idle_timeout, app.dns_refresh_interval
//     and load.stop_on_errors (noValueKeys); a pass of a call, of a step or of the search and each
//     limit inside it (a threshold that would never be judged); the search's
//     breakpoint.errors_limit; a call's dataset, dataset_order, dataset_seed,
//     dataset_reuse and templates; the templates of a part of a flow;
//   - an empty duration in the timeout of a call or of a part, or the search p99_limit;
//   - a dataset_seed that is not a whole number, in a call or in a step;
//   - in a call, scenario and steps with no value; in a step, method,
//     timeout, dataset, dataset_order and dataset_seed with no value, a
//     templates that is not true or false, a key a step does not take yet
//     (dataset_reuse, rps, duration) and any other key a step does not have;
//   - an extract of a call or of a step with no value, empty, not a mapping,
//     or with a path that is not a non-empty string (visitExtract).
//
// No value is `key:`, `key: ~` and `key: null`, also behind an anchor
// (`&a ~`) or a tag (`!!null`, `&a !!null`), and an alias (`*a`, also behind
// a tag) of an anchor that marks a null. An alias with no anchor is the
// decoder's error. A step's data with no value is an empty message and is not
// refused.
func checkTree(raw []byte) error {
	file, err := parser.ParseBytes(raw, 0)
	if err != nil {
		return err
	}

	anchors, err := collectAnchors(file)
	if err != nil {
		return err
	}

	v := treeVisitor{anchors: anchors}
	walkDocs(file, &v)
	for _, doc := range file.Docs {
		v.visitRecoveryLoad(doc.Body)
		v.visitFlowOffsets(doc.Body)
	}
	v.refuseBesideStages()

	return errors.Join(v.errs...)
}

// treeVisitor collects the refusals of checkTree, one visit per mapping pair.
type treeVisitor struct {
	anchors map[string]ast.Node
	errs    []error
	// rateKeys are the rps, duration and stages keys seen, in file order.
	rateKeys []rateKey
}

type rateKey struct {
	call, key string
	line      int
}

// refuseBesideStages refuses rps or duration written beside stages: a zero or
// an empty one decodes as left out.
func (v *treeVisitor) refuseBesideStages() {
	staged := map[string]bool{}
	for _, k := range v.rateKeys {
		if k.key == "stages" {
			staged[k.call] = true
		}
	}
	for _, k := range v.rateKeys {
		if k.key != "stages" && staged[k.call] {
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s.%s beside stages: leave it out",
				k.line, ErrStages, strings.TrimPrefix(k.call, "$."), k.key))
		}
	}
}

func (v *treeVisitor) Visit(node ast.Node) ast.Visitor {
	pair, ok := node.(*ast.MappingValueNode)
	if !ok {
		return v
	}
	path := pair.GetPath()
	if m := callRateKeyPath.FindStringSubmatch(path); m != nil {
		v.rateKeys = append(v.rateKeys, rateKey{call: m[1], key: m[2], line: pair.Key.GetToken().Position.Line})
	}
	if path == "$.app.request_id" {
		if value, resolved := v.unwrap(pair.Value); resolved {
			if _, isBool := value.(*ast.BoolNode); !isBool {
				v.errs = append(v.errs, fmt.Errorf("line %d: %w: write true or false, or leave it out",
					pair.Key.GetToken().Position.Line, ErrInvalidRequestID))
			}
		}
		return v
	}
	if rule, ok := noValueRuleOf(path); ok {
		if value, resolved := v.unwrap(pair.Value); resolved {
			if _, null := value.(*ast.NullNode); null {
				v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s", pair.Key.GetToken().Position.Line, rule.err, rule.hint))
			}
		}

		return v
	}
	if err := emptyDurationErrorOf(path); err != nil {
		if value, resolved := v.unwrap(pair.Value); resolved {
			_, null := value.(*ast.NullNode)
			s, stringValue := value.(*ast.StringNode)
			if null || (stringValue && s.Value == "") {
				v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s has no value: write a duration such as 200ms, or leave it out",
					pair.Key.GetToken().Position.Line, err, strings.TrimPrefix(path, "$.")))
			}
		}

		return v
	}
	if expectPath.MatchString(path) {
		v.visitExpect(pair, path)

		return v
	}
	if callExtractPath.MatchString(path) {
		v.visitExtract(pair, path)

		return v
	}
	if scenarioKeyPath.MatchString(path) || stepKeyPath.MatchString(path) {
		v.visitScenarioKey(pair, path)

		return v
	}
	match := callDatasetPath.FindStringSubmatch(path)
	errorsLimit := path == errorsLimitPath
	if match == nil && !errorsLimit {
		return v
	}

	value, resolved := v.unwrap(pair.Value)
	if !resolved {
		return v
	}

	_, null := value.(*ast.NullNode)
	if errorsLimit {
		if null {
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: breakpoint.errors_limit has no value: write a percent such as 1%%, or leave the key out for the default",
				pair.Key.GetToken().Position.Line, ErrBreakpoint))
		}

		return v
	}
	// The decoder takes 1.5 and "42" for a whole number; a seed and a weight are
	// neither.
	_, whole := value.(*ast.IntegerNode)

	switch {
	case null:
		v.errs = append(v.errs, fmt.Errorf("line %d: %w", pair.Key.GetToken().Position.Line, emptyKeyErrors[match[1]]))
	case match[1] == "dataset_seed" && !whole:
		v.errs = append(v.errs, fmt.Errorf("line %d: %w", pair.Key.GetToken().Position.Line, emptyKeyErrors[match[1]]))
	case match[1] == "dataset_weights":
		v.visitWeights(pair.Key.GetToken().Position.Line, value, "")
	}

	return v
}

// visitWeights refuses dataset_weights that is not a list, and an entry that is
// not a whole number: the decoder takes null, 1.5 and "1" for an int64 without a
// word, or fails with the library's own message.
func (v *treeVisitor) visitWeights(line int, value ast.Node, at string) {
	if at != "" {
		at += ": "
	}
	list, ok := value.(*ast.SequenceNode)
	if !ok {
		v.errs = append(v.errs, fmt.Errorf("%sline %d: %w: dataset_weights must be a list of numbers, as [3, 0, 1]",
			at, line, ErrDatasetWeights))

		return
	}
	for k, item := range list.Values {
		entry, resolved := v.unwrap(item)
		if !resolved {
			continue
		}
		if _, whole := entry.(*ast.IntegerNode); !whole {
			v.errs = append(v.errs, fmt.Errorf("%sline %d: %w: dataset_weights[%d] is not a whole number",
				at, item.GetToken().Position.Line, ErrDatasetWeights, k))
		}
	}
}

// visitScenarioKey refuses a scenario, steps, method or timeout written with no
// value (the decoder reads it as left out), a step key a step does not take
// yet, and one it does not have. Every message names the key by its path.
func (v *treeVisitor) visitScenarioKey(pair *ast.MappingValueNode, path string) {
	line := pair.Key.GetToken().Position.Line
	name := strings.TrimPrefix(path, "$.")

	m := stepKeyPath.FindStringSubmatch(path)
	// A step's pass never gets here: Visit takes it by noValueRuleOf first.
	if len(m) > 3 && m[3] != "method" && m[3] != "timeout" && m[3] != "data" && m[3] != "templates" && m[3] != "extract" &&
		!stepDatasetKeys[m[3]] {
		if stepKeysLater[m[3]] {
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s is not supported in a step yet", line, ErrScenario, name))
		} else {
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s is not a step key: a step has method, timeout, data, templates, "+
				"extract, expect, dataset, dataset_format, dataset_order, dataset_seed, dataset_weights and pass%s", line, ErrScenario, name, typo.Hint(m[3], yamlFieldNames(reflect.TypeFor[Step]()))))
		}

		return
	}
	if len(m) > 3 && m[3] == "extract" {
		v.visitExtract(pair, path)

		return
	}
	// A dataset key with no value is lost by the decoder as left out: the step
	// would run on its own data, as the call's keys (emptyKeyErrors). A seed is a
	// whole number, which the decoder does not insist on.
	if len(m) > 3 && stepDatasetKeys[m[3]] {
		value, resolved := v.unwrap(pair.Value)
		if !resolved {
			return
		}

		_, null := value.(*ast.NullNode)
		_, whole := value.(*ast.IntegerNode)

		switch {
		case null:
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s has no value: write it or leave it out", line, emptyKeyErrors[m[3]], name))
		case m[3] == "dataset_seed" && !whole:
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s is not a whole number", line, ErrDatasetSeed, name))
		case m[3] == "dataset_weights":
			v.visitWeights(line, value, name)
		}

		return
	}
	// data with no value is an empty message, as in a call.
	if len(m) > 3 && m[3] == "data" {
		return
	}
	// templates is true or false: the decoder reads no value as the key left
	// out, and takes "true" and 1 for a bool.
	if len(m) > 3 && m[3] == "templates" {
		if value, resolved := v.unwrap(pair.Value); resolved {
			if _, isBool := value.(*ast.BoolNode); !isBool {
				v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s is not true or false: write one of them or leave it out",
					line, ErrTemplatesValue, name))
			}
		}

		return
	}

	if value, resolved := v.unwrap(pair.Value); resolved {
		if _, null := value.(*ast.NullNode); null {
			v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s has no value: write it or leave it out", line, ErrScenario, name))
		}
	}
}

// visitExtract refuses an extract that the decoder would lose or bend: with no
// value (read as left out), empty, not a mapping, or with a path that is not a
// non-empty string (a number, a null and an empty text decode into a string
// without a word). Each message names the key by its path.
func (v *treeVisitor) visitExtract(pair *ast.MappingValueNode, path string) {
	line := pair.Key.GetToken().Position.Line
	name := strings.TrimPrefix(path, "$.")

	value, resolved := v.unwrap(pair.Value)
	if !resolved {
		return
	}

	var entries []*ast.MappingValueNode

	switch x := value.(type) {
	case *ast.NullNode:
		v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s has no value: write names and paths, or leave it out", line, ErrScenario, name))

		return
	case *ast.MappingNode:
		entries = x.Values
	case *ast.MappingValueNode:
		entries = []*ast.MappingValueNode{x}
	default:
		v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s must map names to paths, as w: wallet_id", line, ErrScenario, name))

		return
	}

	if len(entries) == 0 {
		v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s must not be empty: write names and paths, or leave it out", line, ErrScenario, name))

		return
	}

	for _, entry := range entries {
		key := entry.Key.GetToken().Value
		if s, ok := entry.Key.(*ast.StringNode); ok {
			key = s.Value
		}

		target, ok := v.unwrap(entry.Value)
		if !ok {
			continue
		}

		if s, isString := target.(*ast.StringNode); isString && s.Value != "" {
			continue
		}

		v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s.%s is not a path: write the field of the reply, "+
			"or fields joined by dots, as balance.amount", entry.Key.GetToken().Position.Line, ErrScenario, name, key))
	}
}

// unwrap strips anchors and tags and follows aliases to the node a value is.
// It is false for an alias with no anchor or one that loops.
func (v *treeVisitor) unwrap(value ast.Node) (ast.Node, bool) {
	followed := map[string]bool{}
	for {
		switch wrapped := value.(type) {
		case *ast.AnchorNode:
			value = wrapped.Value
		case *ast.TagNode:
			value = wrapped.Value
		case *ast.AliasNode:
			name := wrapped.Value.String()
			target, defined := v.anchors[name]
			if !defined || followed[name] {
				return nil, false
			}
			followed[name] = true
			value = target
		default:
			return value, true
		}
	}
}

// visitFlowOffsets keeps nulls and numeric values from silently turning into a zero delay,
// including offsets inherited through a YAML merge or a parts sequence alias.
func (v *treeVisitor) visitFlowOffsets(root ast.Node) {
	for _, load := range v.recoveryMappingFields(root, "load") {
		for _, flows := range v.recoveryMappingFields(load.Value, "flows") {
			for _, parts := range v.recoveryMappingFields(flows.Value, "parts") {
				for _, field := range v.recoveryMappingFields(parts.Value, "start_after") {
					value, resolved := v.recoveryValue(field.Value, "str")
					text, valid := value.(*ast.StringNode)
					if !resolved || !valid || text.Value == "" {
						v.errs = append(v.errs, fmt.Errorf("line %d: %w: flow part start_after must be a duration string (for example 250ms)", field.Key.GetToken().Position.Line, ErrFlow))
					}
				}
			}
		}
	}
}
