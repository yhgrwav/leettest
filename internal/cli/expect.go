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

package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// expectRule is bound to the output descriptor before the run. Only path and
// operator identify it in diagnostics; configured values and patterns are private.
type expectRule struct {
	path, operator string
	hops           []protoreflect.FieldDescriptor
	leaf           protoreflect.FieldDescriptor
	want           protoreflect.Value
	re             *regexp.Regexp
}

func compileExpect(output protoreflect.MessageDescriptor, at string, raw map[string]any) ([]expectRule, error) {
	var rules []expectRule
	for _, path := range slices.Sorted(maps.Keys(raw)) {
		hops, leaf, err := replyLeaf(output, path)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", at, path, err)
		}
		r := expectRule{path: path, hops: hops, leaf: leaf}
		if err := r.compile(raw[path]); err != nil {
			return nil, fmt.Errorf("%s.%s: %w", at, path, err)
		}
		rules = append(rules, r)
	}
	return rules, nil
}

func (r *expectRule) compile(raw any) error {
	f := r.leaf
	if ops, ok := raw.(map[string]any); ok {
		if len(ops) != 1 {
			return errors.New("use exactly one operator per path")
		}
		if arg, exists := ops["not_empty"]; exists {
			enabled, ok := arg.(bool)
			if !ok || !enabled {
				return errors.New("not_empty requires true")
			}
			if !f.IsMap() && !f.IsList() && f.Kind() != protoreflect.StringKind && f.Kind() != protoreflect.BytesKind {
				return errors.New("not_empty needs a string, bytes or collection")
			}
			r.operator = "not_empty"
			return nil
		}
		if arg, exists := ops["regex"]; exists {
			str, isString := arg.(string)
			if !isString || f.IsMap() || f.IsList() || f.Kind() != protoreflect.StringKind {
				return errors.New("regex needs a string field and string pattern")
			}
			re, err := regexp.Compile(str)
			if err != nil {
				return errors.New("invalid Go regexp in regex")
			}
			r.operator, r.re = "regex", re
			return nil
		}
		return errors.New("unknown response check: use not_empty or regex")
	}
	if f.IsMap() || f.IsList() {
		return errors.New("use not_empty for a collection")
	}
	val, ok := expectScalar(f, raw)
	if !ok {
		return fmt.Errorf("equal requires a value of protobuf type %s", f.Kind())
	}
	r.operator, r.want = "equal", val
	return nil
}

// Numeric conversion follows the width of the field, never an intermediate
// float64 for an integer identity. Quoted digits stay strings.
func expectScalar(f protoreflect.FieldDescriptor, raw any) (protoreflect.Value, bool) {
	var zero protoreflect.Value
	switch f.Kind() {
	case protoreflect.StringKind:
		s, ok := raw.(string)
		return protoreflect.ValueOfString(s), ok
	case protoreflect.BoolKind:
		b, ok := raw.(bool)
		return protoreflect.ValueOfBool(b), ok
	case protoreflect.BytesKind:
		if s, ok := raw.(string); ok {
			for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
				if b, err := encoding.DecodeString(s); err == nil {
					return protoreflect.ValueOfBytes(b), true
				}
			}
		}
		return zero, false
	case protoreflect.EnumKind:
		if s, ok := raw.(string); ok {
			val := f.Enum().Values().ByName(protoreflect.Name(s))
			if val != nil {
				return protoreflect.ValueOfEnum(val.Number()), true
			}
			return zero, false
		}
	}
	if raw == nil {
		return zero, false
	}
	kind := reflect.TypeOf(raw).Kind()
	integer := kind >= reflect.Int && kind <= reflect.Uint64
	number := integer || kind == reflect.Float64 || kind == reflect.Float32
	if !number {
		return zero, false
	}
	s := fmt.Sprint(raw)
	switch f.Kind() {
	case protoreflect.DoubleKind, protoreflect.FloatKind:
		if f.Kind() == protoreflect.FloatKind {
			n, err := strconv.ParseFloat(s, 32)
			return protoreflect.ValueOfFloat32(float32(n)), err == nil
		}
		n, err := strconv.ParseFloat(s, 64)
		return protoreflect.ValueOfFloat64(n), err == nil
	}
	if !integer {
		return zero, false
	}
	switch f.Kind() {
	case protoreflect.EnumKind:
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return zero, false
		}
		val := protoreflect.EnumNumber(n) // Safe: parsed at the enum number's 32-bit width.
		return protoreflect.ValueOfEnum(val), f.Enum().Values().ByNumber(val) != nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, err := strconv.ParseInt(s, 10, 32)
		return protoreflect.ValueOfInt32(int32(n)), err == nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, err := strconv.ParseInt(s, 10, 64)
		return protoreflect.ValueOfInt64(n), err == nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, err := strconv.ParseUint(s, 10, 32)
		return protoreflect.ValueOfUint32(uint32(n)), err == nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := strconv.ParseUint(s, 10, 64)
		return protoreflect.ValueOfUint64(n), err == nil
	default:
		return zero, false
	}
}
