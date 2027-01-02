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
	"time"

	"github.com/goccy/go-yaml/ast"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Recovery names an explicitly staged call and the middle stage of the spike.
type Recovery struct {
	CallIndex        int           `yaml:"call_index"`
	SpikeStage       int           `yaml:"spike_stage"`
	Window           time.Duration `yaml:"window"`
	TolerancePercent string        `yaml:"tolerance_percent"`
}

var ErrRecoveryReal = errors.New("load.recovery is not available with app.mode: real")

// Options returns nil when recovery was not requested. The caller has validated the config.
func (r *Recovery) Options() *engine.RecoveryOptions {
	if r == nil {
		return nil
	}
	return &engine.RecoveryOptions{CallIndex: r.CallIndex, SpikeStage: r.SpikeStage, Window: r.Window, TolerancePercent: r.TolerancePercent}
}

func (l Load) validateRecovery() error {
	r := l.Recovery
	if r == nil {
		return nil
	}
	if l.Ramp != 0 || l.Warmup != 0 || l.Breakpoint != nil || l.Flows != nil {
		return errors.New("load.recovery is not available with ramp, warmup, breakpoint or flows")
	}
	if r.CallIndex < 1 || r.CallIndex > len(l.Calls) {
		return errors.New("load.recovery.call_index must name an original call")
	}
	for i := range l.Calls {
		if l.Calls[i].isScenario() || l.Calls[i].Flow != nil {
			return errors.New("load.recovery is not available with scenarios or flows")
		}
	}
	c := l.Calls[r.CallIndex-1]
	if c.Stages == nil {
		return errors.New("load.recovery.call_index must name a call with explicit stages")
	}
	if _, err := engine.ParseRecoveryTolerance(r.TolerancePercent); err != nil {
		return err
	}
	stages := make([]engine.Stage, 0, len(*c.Stages))
	for _, s := range *c.Stages {
		// The ordinary stage validator reports the precise missing field; never
		// dereference incomplete fields while checking the optional analysis.
		if s.From == nil || s.To == nil || s.Duration == nil {
			return errors.New("load.recovery.call_index names a call with incomplete stages")
		}
		stages = append(stages, engine.Stage{StartRPS: int(*s.From), TargetRPS: int(*s.To), Duration: *s.Duration})
	}
	return engine.CheckRecoveryPlan(stages, r.SpikeStage, r.Window)
}

// visitRecoveryLoad checks only the load.recovery field, including aliases of
// load and YAML merge sources at either mapping level. Decoder coercion must
// not turn a quoted integer or a null into a valid (or absent) analysis.
// Inspect all supplied recovery declarations conservatively, including merged
// declarations that an explicit entry might otherwise overwrite.
func (v *treeVisitor) visitRecoveryLoad(body ast.Node) {
	for _, load := range v.recoveryMappingFields(body, "load") {
		for _, recovery := range v.recoveryMappingFields(load.Value, "recovery") {
			v.visitRecovery(recovery)
		}
	}
}

// recoveryMappingFields follows only top-level mapping entries and merge
// sources, not arbitrary nested user data. A shared alias is examined once;
// cyclic references remain the YAML decoder's error.
func (v *treeVisitor) recoveryMappingFields(body ast.Node, name string) []*ast.MappingValueNode {
	pending := []ast.Node{body}
	seen := map[ast.Node]bool{}
	var found []*ast.MappingValueNode
	for len(pending) > 0 {
		last := len(pending) - 1
		value, ok := v.unwrap(pending[last])
		pending = pending[:last]
		if !ok || value == nil || seen[value] {
			continue
		}
		seen[value] = true
		var entries []*ast.MappingValueNode
		switch n := value.(type) {
		case *ast.MappingNode:
			entries = n.Values
		case *ast.MappingValueNode:
			entries = []*ast.MappingValueNode{n}
		case *ast.SequenceNode:
			pending = append(pending, n.Values...)
		}
		for _, entry := range entries {
			if entry.Key.IsMergeKey() {
				pending = append(pending, entry.Value)
				continue
			}
			key, resolved := v.unwrap(entry.Key)
			if !resolved {
				continue
			}
			if explicit, ok := key.(*ast.MappingKeyNode); ok {
				key, resolved = v.unwrap(explicit.Value)
				if !resolved {
					continue
				}
			}
			if literal, ok := key.(*ast.LiteralNode); ok {
				key = literal.Value
			}
			if text, ok := key.(*ast.StringNode); ok && text.Value == name {
				found = append(found, entry)
			}
		}
	}
	return found
}

// visitRecovery checks raw scalar types before the YAML decoder can coerce
// quoted integers, floats or nulls, including through an anchor/alias.
func (v *treeVisitor) visitRecovery(pair *ast.MappingValueNode) {
	fail := func(message string) {
		v.errs = append(v.errs, fmt.Errorf("line %d: load.recovery %s", pair.Key.GetToken().Position.Line, message))
	}
	value, ok := v.recoveryValue(pair.Value, "map")
	if !ok {
		fail("must be an object with four explicit keys")
		return
	}
	var entries []*ast.MappingValueNode
	switch n := value.(type) {
	case *ast.MappingNode:
		entries = n.Values
	case *ast.MappingValueNode:
		entries = []*ast.MappingValueNode{n}
	default:
		fail("must be an object with four explicit keys")
		return
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		key, ok := entry.Key.(*ast.StringNode)
		if !ok {
			fail("has an unknown key")
			continue
		}
		name := key.Value
		switch name {
		case "call_index", "spike_stage", "window", "tolerance_percent":
		default:
			fail("has an unknown key")
			continue
		}
		if seen[name] {
			fail("contains a repeated " + name)
			continue
		}
		seen[name] = true
		kind := "str"
		if name == "call_index" || name == "spike_stage" {
			kind = "int"
		}
		field, resolved := v.recoveryValue(entry.Value, kind)
		if !resolved {
			fail(name + " must be an explicit scalar")
			continue
		}
		if name == "call_index" || name == "spike_stage" {
			if _, whole := field.(*ast.IntegerNode); !whole {
				fail(name + " must be a whole number")
			}
			continue
		}
		if text, stringValue := field.(*ast.StringNode); !stringValue || text.Value == "" {
			fail(name + " must be a non-empty string")
		}
	}
	for _, name := range []string{"call_index", "spike_stage", "window", "tolerance_percent"} {
		if !seen[name] {
			fail(name + " is required")
		}
	}
}

// recoveryValue follows the same anchors as the config decoder without
// ignoring an explicit type tag: !!str 1 is not an integer selector.
func (v *treeVisitor) recoveryValue(value ast.Node, kind string) (ast.Node, bool) {
	followed := map[string]bool{}
	for {
		switch n := value.(type) {
		case *ast.AnchorNode:
			value = n.Value
		case *ast.AliasNode:
			name := n.Value.String()
			target, defined := v.anchors[name]
			if !defined || followed[name] {
				return nil, false
			}
			followed[name] = true
			value = target
		case *ast.TagNode:
			if n.Start == nil || (n.Start.Value != "!!"+kind && n.Start.Value != "!<tag:yaml.org,2002:"+kind+">") {
				return nil, false
			}
			value = n.Value
		default:
			return value, true
		}
	}
}
