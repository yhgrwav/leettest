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

// visitIterationPassLoad follows actual configuration boundaries, including
// inherited root, load, call and limit mappings. Inspect all declarations,
// even one an explicit key might overwrite, so a null cannot become an
// omitted iteration limit. Arbitrary request data is not a config declaration.
func (v *treeVisitor) visitIterationPassLoad(root ast.Node) {
	for _, load := range v.recoveryMappingFields(root, "load") {
		for _, calls := range v.recoveryMappingFields(load.Value, "calls") {
			for _, pass := range v.recoveryMappingFields(calls.Value, "iteration_pass") {
				v.visitIterationPass(pass)
			}
		}
	}
}

func (v *treeVisitor) visitIterationPass(pass *ast.MappingValueNode) {
	fail := func(field *ast.MappingValueNode, label, want string) {
		path := field.GetPath()
		if !strings.HasPrefix(path, "$.load.calls[") || !strings.HasSuffix(path, label) {
			path = "$.load.calls[].iteration_pass" + strings.TrimPrefix(label, "iteration_pass")
		}
		v.errs = append(v.errs, fmt.Errorf("line %d: %w: %s %s", field.Key.GetToken().Position.Line, ErrThreshold, strings.TrimPrefix(path, "$."), want))
	}
	value, ok := v.recoveryValue(pass.Value, "map")
	if !ok {
		fail(pass, "iteration_pass", "must be a mapping of limits, or leave it out")
		return
	}
	switch value.(type) {
	case *ast.MappingNode, *ast.MappingValueNode:
	default:
		fail(pass, "iteration_pass", "must be a mapping of limits, or leave it out")
		return
	}
	for _, key := range []string{"p50", "p99", "errors"} {
		for _, field := range v.recoveryMappingFields(value, key) {
			scalar, resolved := v.recoveryValue(field.Value, "str")
			if _, null := scalar.(*ast.NullNode); !resolved || null {
				fail(field, "iteration_pass."+key, "has no valid value: write the limit or leave it out")
			}
		}
	}
}
