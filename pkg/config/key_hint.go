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
	"reflect"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/yhgrwav/leettest/internal/typo"
)

// Avoid an extra YAML parse and syntax-tree walk solely for diagnostics on a
// large config. This does not change any parsing or validation limit.
const maxKeyHintBytes = 1 << 20

// unknownKeyHint uses only a strict decoder's unknown-key error and the raw
// key's source position. The parent must be an unambiguous closed config
// struct; arbitrary map keys, payloads and merged/aliased source locations
// that cannot be mapped to a struct do not receive guesses.
func unknownKeyHint(raw []byte, err error) string {
	if len(raw) > maxKeyHintBytes {
		return ""
	}
	var unknown *yaml.UnknownFieldError
	if !errors.As(err, &unknown) {
		return ""
	}
	tk := unknown.GetToken()
	if tk == nil || tk.Position == nil {
		return ""
	}
	f, e := parser.ParseBytes(raw, 0)
	if e != nil {
		return ""
	}
	v := keyHintVisitor{line: tk.Position.Line, column: tk.Position.Column, key: tk.Value}
	walkDocs(f, &v)
	return v.hint
}

type keyHintVisitor struct {
	line, column int
	key, hint    string
}

func (v *keyHintVisitor) Visit(node ast.Node) ast.Visitor {
	pair, ok := node.(*ast.MappingValueNode)
	if !ok {
		return v
	}
	t := pair.Key.GetToken()
	if t == nil || t.Position == nil || t.Position.Line != v.line || t.Position.Column != v.column || t.Value != v.key {
		return v
	}
	root, ok := strings.CutSuffix(pair.GetPath(), "."+v.key)
	if !ok {
		return v
	}
	v.hint = typo.Hint(v.key, yamlFieldNames(yamlParentType(root)))
	return v
}

func derefType(t reflect.Type) reflect.Type {
	if t != nil && t.Kind() == reflect.Pointer {
		return t.Elem()
	}
	return t
}

// yamlParentType follows only named yaml fields and slice indices, never
// enters arbitrary maps or interfaces. The path is not a schema selector.
func yamlParentType(path string) reflect.Type {
	rest, ok := strings.CutPrefix(path, "$")
	if !ok {
		return nil
	}
	t := reflect.TypeFor[MasterConfig]()
	for rest != "" {
		t = derefType(t)
		switch {
		case strings.HasPrefix(rest, ".") && t != nil && t.Kind() == reflect.Struct:
			rest = rest[1:]
			end := strings.IndexAny(rest, ".[")
			if end < 0 {
				end = len(rest)
			}
			name := rest[:end]
			rest = rest[end:]
			var found reflect.Type
			for i := range t.NumField() {
				f := t.Field(i)
				if yamlFieldName(f) == name && name != "" {
					found = f.Type
					break
				}
			}
			if found == nil {
				return nil
			}
			t = found
		case strings.HasPrefix(rest, "[") && t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array):
			end := strings.IndexByte(rest, ']')
			if end < 2 {
				return nil
			}
			if _, err := strconv.ParseUint(rest[1:end], 10, 32); err != nil {
				return nil
			}
			rest = rest[end+1:]
			t = t.Elem()
		default:
			return nil
		}
	}
	return derefType(t)
}

func yamlFieldName(field reflect.StructField) string {
	key, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
	if key == "-" || !field.IsExported() {
		return ""
	}
	return key
}

func yamlFieldNames(t reflect.Type) []string {
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var names []string
	for i := range t.NumField() {
		if key := yamlFieldName(t.Field(i)); key != "" {
			names = append(names, key)
		}
	}
	return names
}
