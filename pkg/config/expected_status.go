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
	"slices"

	"github.com/goccy/go-yaml/ast"

	"github.com/yhgrwav/leettest/pkg/engine"
)

func (l *Load) resolveUnexpectedStop() error {
	if l.RawStopOnUnexpected == nil {
		return nil
	}
	limit, err := percentLimit(l.RawStopOnUnexpected, "load.stop_on_unexpected")
	if err != nil || limit.Thousandths <= 0 {
		return errors.New("load.stop_on_unexpected must be a positive percentage up to 100%")
	}
	l.StopOnUnexpected = limit
	return nil
}

func (l *Load) validateExpectedStatuses() error {
	enabled := false
	for i := range l.Calls {
		c := &l.Calls[i]
		if c.ExpectedStatuses == nil {
			continue
		}
		enabled = true
		where := fmt.Sprintf("load.calls[%d].expected_statuses", i)
		if l.Breakpoint != nil || c.isScenario() || c.Flow != nil {
			return fmt.Errorf("%s is for a plain call, not a scenario, flow or breakpoint search", where)
		}
		if err := engine.CheckExpectedStatuses(c.ExpectedStatuses); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		if !slices.Contains(c.ExpectedStatuses, "OK") {
			if c.Expect != nil {
				return fmt.Errorf("%s must include OK with expect", where)
			}
			if c.RawPass != nil {
				if _, ok := (*c.RawPass)["p99"]; ok {
					return fmt.Errorf("%s must include OK with pass.p99", where)
				}
			}
		}
	}
	if l.RawStopOnUnexpected != nil && !enabled {
		return errors.New("load.stop_on_unexpected needs a call with expected_statuses")
	}
	return nil
}

// StatusLists keys the optional policies by their position, not a possibly repeated RPC name.
func (l *Load) StatusLists() map[int][]string {
	var lists map[int][]string
	for i := range l.Calls {
		if statuses := l.Calls[i].ExpectedStatuses; statuses != nil {
			if lists == nil {
				lists = map[int][]string{}
			}
			lists[i] = statuses
		}
	}
	return lists
}

// fields follows merge sources but never descends into arbitrary request bodies.
// Validate supplied declarations as well as direct ones: a null YAML option can
// otherwise disappear during typed decoding. Shared or cyclic anchors are bounded.
func (v *treeVisitor) statusFields(root ast.Node, name string) []*ast.MappingValueNode {
	todo := []ast.Node{root}
	visited := map[ast.Node]bool{}
	var out []*ast.MappingValueNode
	for len(todo) > 0 {
		i := len(todo) - 1
		n, ok := v.unwrap(todo[i])
		todo = todo[:i]
		if !ok || n == nil || visited[n] {
			continue
		}
		visited[n] = true
		if seq, list := n.(*ast.SequenceNode); list {
			todo = append(todo, seq.Values...)
			continue
		}
		for _, p := range mappingPairs(n) {
			if p.Key.IsMergeKey() {
				todo = append(todo, p.Value)
				continue
			}
			k, ok := v.unwrap(p.Key)
			if !ok {
				continue
			}
			if key, ok := k.(*ast.MappingKeyNode); ok {
				k, _ = v.unwrap(key.Value)
			}
			if lit, ok := k.(*ast.LiteralNode); ok {
				k = lit.Value
			}
			if text, ok := k.(*ast.StringNode); ok && text.Value == name {
				out = append(out, p)
			}
		}
	}
	return out
}

func (v *treeVisitor) checkStatusKeys(root ast.Node) {
	for _, load := range v.statusFields(root, "load") {
		for _, p := range v.statusFields(load.Value, "stop_on_unexpected") {
			n, ok := v.unwrap(p.Value)
			if _, s := n.(*ast.StringNode); !ok || !s {
				v.errs = append(v.errs, errors.New("load.stop_on_unexpected requires a percentage"))
			}
		}
		for _, calls := range v.statusFields(load.Value, "calls") {
			n, ok := v.unwrap(calls.Value)
			seq, list := n.(*ast.SequenceNode)
			if !ok || !list {
				continue
			}
			for i, call := range seq.Values {
				for _, p := range v.statusFields(call, "expected_statuses") {
					at := fmt.Sprintf("load.calls[%d].expected_statuses", i)
					n, ok := v.unwrap(p.Value)
					codes, list := n.(*ast.SequenceNode)
					if !ok || !list || len(codes.Values) == 0 || len(codes.Values) > 11 {
						v.errs = append(v.errs, fmt.Errorf("%s requires a non-empty list of at most 11 distinct application statuses", at))
						continue
					}
					for _, c := range codes.Values {
						n, ok := v.unwrap(c)
						txt, s := n.(*ast.StringNode)
						if !ok || !s || engine.ExpectedStatusCode(txt.Value) == "" {
							v.errs = append(v.errs, fmt.Errorf("%s requires canonical application status names", at))
							break
						}
					}
				}
			}
		}
	}
}
