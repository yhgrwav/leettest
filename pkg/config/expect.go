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
	"regexp"
	"strings"

	"github.com/goccy/go-yaml/ast"
)

var expectPath = regexp.MustCompile(`^\$\.load\.calls\[\d+\](?:\.steps\[\d+\])?\.expect$`)

// mappingPairs accepts the two AST shapes the parser uses for a YAML mapping.
func mappingPairs(n ast.Node) []*ast.MappingValueNode {
	switch m := n.(type) {
	case *ast.MappingNode:
		return m.Values
	case *ast.MappingValueNode:
		return []*ast.MappingValueNode{m}
	default:
		return nil
	}
}

// A null or an empty mapping must not be silently decoded as no checks.
// Check the YAML kinds before the decoder can turn a non-string key into text.
func (v *treeVisitor) visitExpect(pair *ast.MappingValueNode, path string) {
	value, ok := v.unwrap(pair.Value)
	if !ok {
		return
	}
	at := strings.TrimPrefix(path, "$.")
	entries := mappingPairs(value)
	if len(entries) == 0 {
		v.errs = append(v.errs, fmt.Errorf("%s: expect a non-empty mapping of response field paths", at))
		return
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key, isText := entry.Key.(*ast.StringNode)
		if !isText || key.Value == "" {
			v.errs = append(v.errs, fmt.Errorf("%s: a field path must be a non-empty string", at))
			continue
		}
		where := at + "." + key.Value
		if seen[key.Value] {
			v.errs = append(v.errs, fmt.Errorf("%s: duplicate response check", where))
			continue
		}
		seen[key.Value] = true
		node, resolved := v.unwrap(entry.Value)
		if !resolved {
			continue
		}
		if err := v.expectOperand(node); err != nil {
			v.errs = append(v.errs, fmt.Errorf("%s: %w", where, err))
		}
	}
}

func (v *treeVisitor) expectOperand(n ast.Node) error {
	switch n.(type) {
	case *ast.IntegerNode, *ast.FloatNode, *ast.StringNode, *ast.BoolNode, *ast.LiteralNode:
		return nil
	}
	ops := mappingPairs(n)
	if len(ops) != 1 {
		return fmt.Errorf("use a scalar or exactly one of not_empty and regex")
	}
	key, ok := ops[0].Key.(*ast.StringNode)
	if !ok {
		return fmt.Errorf("the operator must be not_empty or regex")
	}
	arg, resolved := v.unwrap(ops[0].Value)
	if !resolved {
		return nil
	} // An unknown alias is refused by the decoder.
	switch key.Value {
	case "not_empty":
		if b, isBool := arg.(*ast.BoolNode); isBool && b.Value {
			return nil
		}
		return fmt.Errorf("not_empty requires true")
	case "regex":
		var pattern string
		switch s := arg.(type) {
		case *ast.StringNode:
			pattern = s.Value
		case *ast.LiteralNode:
			pattern = s.Value.Value
		default:
			return fmt.Errorf("regex requires a string")
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("invalid Go regexp in regex")
		}
		return nil
	default:
		return fmt.Errorf("the operator must be not_empty or regex")
	}
}
