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
	"fmt"
	"strings"

	"github.com/goccy/go-yaml/ast"
)

// datasetKeyIsRawChecked marks keys that must be checked before decoding,
// including effective values inherited from YAML merges and aliases.
func datasetKeyIsRawChecked(name string) bool {
	switch name {
	case "dataset_format", "dataset_order", "dataset_seed", "dataset_weights":
		return true
	default:
		return false
	}
}

// visitDatasetKeys walks only the config's load/calls, their steps and flow
// parts. The shared mapping walk follows aliases and merge sources and visits
// each mapping once; request data, metadata and arbitrary nested maps are not
// inspected. A merged null or coerced scalar must not become a default.
func (v *treeVisitor) visitDatasetKeys(root ast.Node) {
	for _, load := range v.recoveryMappingFields(root, "load") {
		for _, calls := range v.recoveryMappingFields(load.Value, "calls") {
			v.checkDatasetKeys(calls.Value, "load.calls[]")
			for _, steps := range v.recoveryMappingFields(calls.Value, "steps") {
				v.checkDatasetKeys(steps.Value, "load.calls[].steps[]")
			}
		}
		for _, flows := range v.recoveryMappingFields(load.Value, "flows") {
			for _, parts := range v.recoveryMappingFields(flows.Value, "parts") {
				v.checkDatasetKeys(parts.Value, "load.flows[].parts[]")
			}
		}
	}
}

func (v *treeVisitor) checkDatasetKeys(body ast.Node, owner string) {
	for _, name := range []string{"dataset_format", "dataset_order", "dataset_seed", "dataset_weights"} {
		for _, field := range v.recoveryMappingFields(body, name) {
			at := owner + "." + name
			if path := field.GetPath(); callDatasetPath.MatchString(path) || stepKeyPath.MatchString(path) {
				at = strings.TrimPrefix(path, "$.")
			}
			line := field.Key.GetToken().Position.Line
			v.checkDatasetKey(field.Value, name, at, line)
		}
	}
}

func (v *treeVisitor) checkDatasetKey(raw ast.Node, name, at string, line int) {
	fail := func(err error) { v.errs = append(v.errs, fmt.Errorf("line %d: %s: %w", line, at, err)) }
	switch name {
	case "dataset_format", "dataset_order":
		value, resolved := v.recoveryValue(raw, "str")
		text, valid := value.(*ast.StringNode)
		if literal, ok := value.(*ast.LiteralNode); ok {
			// The decoder reads the chomped/folded string, not the block's
			// YAML source. recoveryValue has already checked explicit tags.
			text, valid = literal.Value, literal.Value != nil
		}
		if name == "dataset_format" {
			if !resolved || !valid || (text.Value != "csv" && text.Value != "jsonl") {
				fail(ErrDatasetFormat)
			}
		} else if !resolved || !valid {
			fail(ErrDatasetOrder)
		}
		// The decoder keeps string spellings; validateDatasetOrder also checks the
		// enum, so its established error about the call or step remains unchanged.
	case "dataset_seed":
		value, resolved := v.recoveryValue(raw, "int")
		if _, whole := value.(*ast.IntegerNode); !resolved || !whole {
			fail(ErrDatasetSeed)
		}
	case "dataset_weights":
		v.checkDatasetWeights(raw, at, line)
	}
}

// checkDatasetWeights rejects any non-list or non-integer entry before the
// YAML decoder can coerce null, float or quoted (including tagged) values.
func (v *treeVisitor) checkDatasetWeights(raw ast.Node, at string, line int) {
	value, resolved := v.recoveryValue(raw, "seq")
	list, valid := value.(*ast.SequenceNode)
	if !resolved || !valid {
		v.errs = append(v.errs, fmt.Errorf("line %d: %s: %w: write a list of numbers, as [3, 0, 1]", line, at, ErrDatasetWeights))
		return
	}
	for k, item := range list.Values {
		entry, resolved := v.recoveryValue(item, "int")
		if _, whole := entry.(*ast.IntegerNode); !resolved || !whole {
			v.errs = append(v.errs, fmt.Errorf("line %d: %s[%d]: %w", item.GetToken().Position.Line, at, k, ErrDatasetWeights))
		}
	}
}
