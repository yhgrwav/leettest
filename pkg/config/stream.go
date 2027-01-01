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
	"time"

	"github.com/goccy/go-yaml/ast"
)

// Stream limits the lifetime of a single server-streaming call. Optional limits
// are pointers so an explicit zero is not mistaken for an omitted check.
type Stream struct {
	MaxDuration  time.Duration  `yaml:"max_duration"`
	MaxMessages  *uint64        `yaml:"max_messages"`
	StallTimeout *time.Duration `yaml:"stall_timeout"`
}

func (c *Call) validateStream() error {
	s := c.Stream
	if s == nil {
		return nil
	}
	if len(c.Expect) != 0 {
		return errors.New("expect checks a unary response and cannot be combined with stream")
	}
	if c.RawSteps != nil || c.RawScenario != nil || len(c.Steps) > 0 || c.Scenario != "" {
		return errors.New("stream needs a standalone call, not a scenario")
	}
	timeout := DefaultTimeout
	if c.RawTimeout != nil {
		timeout = *c.RawTimeout
	} else if c.Timeout != 0 {
		timeout = c.Timeout
	}
	if s.MaxDuration <= 0 || s.MaxDuration >= timeout {
		return errors.New("stream.max_duration must be positive and shorter than timeout")
	}
	if s.MaxMessages != nil && *s.MaxMessages == 0 {
		return errors.New("stream.max_messages must be a positive integer")
	}
	if s.StallTimeout != nil && *s.StallTimeout <= 0 {
		return errors.New("stream.stall_timeout must be positive")
	}
	return nil
}

// Without a syntax check, the YAML decoder can lose an explicit null and can
// round a fractional max_messages or treat quoted digits as an integer.
var streamPath = regexp.MustCompile(`^\$\.load\.calls\[\d+\]\.stream$`)

func (v *treeVisitor) visitStream(pair *ast.MappingValueNode, at string) {
	value, ok := v.unwrap(pair.Value)
	if !ok {
		return
	}
	var fields []*ast.MappingValueNode
	switch m := value.(type) {
	case *ast.MappingNode:
		fields = m.Values
	case *ast.MappingValueNode:
		fields = []*ast.MappingValueNode{m}
	default:
		v.errs = append(v.errs, fmt.Errorf("%s must be a mapping with max_duration", at))
		return
	}
	for _, field := range fields {
		key, isText := field.Key.(*ast.StringNode)
		if !isText {
			v.errs = append(v.errs, fmt.Errorf("%s: write the stream option names explicitly", at))
			continue
		}
		arg, resolved := v.unwrap(field.Value)
		if !resolved {
			continue
		}
		where := at + "." + key.Value
		switch key.Value {
		case "max_messages":
			n, whole := arg.(*ast.IntegerNode)
			if !whole || strings.HasPrefix(n.GetToken().Value, "-") {
				v.errs = append(v.errs, fmt.Errorf("%s must be a positive integer", where))
			}
		case "max_duration", "stall_timeout":
			s, text := arg.(*ast.StringNode)
			if text {
				if _, err := time.ParseDuration(s.Value); err == nil {
					continue
				}
			}
			v.errs = append(v.errs, fmt.Errorf("%s must be a duration such as 1s", where))
		default:
			v.errs = append(v.errs, fmt.Errorf("%s is not a stream option", where))
		}
	}
}
