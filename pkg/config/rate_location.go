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
	"regexp"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// Only the fields decoded as Rate are diagnostic candidates. In particular,
// arbitrary request data can contain an rps, from, to or step of its own.
var rateLocationPath = regexp.MustCompile(`^\$\.load\.(?:calls\[\d+\]\.(?:rps|stages\[\d+\]\.(?:from|to))|flows\[\d+\]\.parts\[\d+\]\.rps|breakpoint\.(?:from|to|step))$`)

// A directly written numeric spelling explains the refusal. Values reached
// through aliases and arbitrary scalar text are not safe to print.
var rateNumberText = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)

// locateRateError enriches an existing decoding refusal; it is not another
// validation rule. Valid configurations never enter this path. If the location
// cannot be recovered, do not expose the decoder's raw YAML value: it may be a
// collection of user data.
func locateRateError(raw []byte, decodeErr error) error {
	file, err := parser.ParseBytes(raw, 0)
	if err != nil {
		return ErrFractionalRPS
	}
	anchors, err := collectAnchors(file)
	if err != nil {
		return ErrFractionalRPS
	}
	v := rateLocationVisitor{decodeErr: decodeErr, tree: treeVisitor{anchors: anchors}}
	walkDocs(file, &v)
	if len(v.errs) == 0 {
		return ErrFractionalRPS
	}

	return errors.Join(v.errs...)
}

type rateLocationVisitor struct {
	tree      treeVisitor
	decodeErr error
	errs      []error
}

func (v *rateLocationVisitor) Visit(node ast.Node) ast.Visitor {
	pair, ok := node.(*ast.MappingValueNode)
	if !ok || !rateLocationPath.MatchString(pair.GetPath()) {
		return v
	}
	value, resolved := v.tree.unwrap(pair.Value)
	if !resolved {
		return v
	}
	if _, null := value.(*ast.NullNode); null {
		return v
	}
	// A collection is never a rate. Do not decode, expand aliases inside it,
	// or include its contents in the diagnostic.
	err := ErrFractionalRPS
	if _, scalar := value.(ast.ScalarNode); scalar {
		// Match the original decoder's refusal, preserving tags: the decoder
		// treats !!str 1 differently from the already-supported quoted '1'.
		rawValue, resolved := v.resolveAlias(pair.Value)
		if !resolved {
			return v
		}
		var rate Rate
		candidate := yaml.NodeToValue(rawValue, &rate)
		if candidate == nil || candidate.Error() != v.decodeErr.Error() {
			return v
		}
		if text := rateLiteralText(pair.Value); text != "" {
			err = fmt.Errorf("%w: %s", ErrFractionalRPS, text)
		}
	}
	v.errs = append(v.errs, fmt.Errorf("line %d: %s: %w", pair.Key.GetToken().Position.Line, strings.TrimPrefix(pair.GetPath(), "$."), err))

	return v
}

// rateLiteralText reads only a value written at the rate field itself. An
// alias can reference user data, even when it happens to contain a number.
func rateLiteralText(value ast.Node) string {
	for {
		switch n := value.(type) {
		case *ast.AnchorNode:
			value = n.Value
		case *ast.TagNode:
			value = n.Value
		case *ast.AliasNode:
			return ""
		case ast.ScalarNode:
			text := n.GetToken().Value
			if len(text) <= 64 && rateNumberText.MatchString(text) {
				return text
			}

			return ""
		default:
			return ""
		}
	}
}

// resolveAlias follows the scalar's anchors and aliases without removing tags.
func (v *rateLocationVisitor) resolveAlias(value ast.Node) (ast.Node, bool) {
	followed := map[string]bool{}
	for {
		switch n := value.(type) {
		case *ast.AnchorNode:
			value = n.Value
		case *ast.AliasNode:
			name := n.Value.String()
			target, defined := v.tree.anchors[name]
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
