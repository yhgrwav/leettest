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
	"errors"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// bindReply selects the existing extract-only callback or a combined check before any request is sent.
func bindReply(method *descriptor.Method, at string, extracts map[string]string, expects map[string]any, sources map[string]extractPlace) (func([]byte, []string) error, []error) {
	if len(expects) == 0 {
		return extractSources(method, at+".extract", extracts, sources)
	}
	extractor, errs := bindExtract(method, at+".extract", extracts, sources)
	rules, err := compileExpect(method.Output, at+".expect", expects)
	if err != nil {
		return nil, append(errs, err)
	}
	return func(raw []byte, vals []string) error {
		msg := dynamicpb.NewMessage(method.Output)
		err := (proto.UnmarshalOptions{AllowPartial: true, DiscardUnknown: true}).Unmarshal(raw, msg)
		if extractor != nil {
			if readErr := extractor.readFields(msg, err == nil, vals); readErr != nil {
				return readErr
			}
		}
		if err != nil {
			return errors.New("cannot decode the reply")
		}
		var missed engine.ExpectMismatch
		for i := range rules {
			r := &rules[i]
			if !r.matches(msg) {
				missed = append(missed, engine.ExpectRule{Path: r.path, Operator: r.operator})
			}
		}
		if len(missed) != 0 {
			return missed
		}
		return nil
	}, errs
}

func (r *expectRule) matches(msg protoreflect.Message) bool {
	for _, hop := range r.hops {
		if !msg.Has(hop) {
			return false
		}
		msg = msg.Get(hop).Message()
	}
	if r.leaf.HasPresence() && !msg.Has(r.leaf) {
		return false
	}
	v := msg.Get(r.leaf)
	switch r.operator {
	case "equal":
		return v.Equal(r.want)
	case "regex":
		return r.re.MatchString(v.String())
	case "not_empty":
		switch {
		case r.leaf.IsMap():
			return v.Map().Len() > 0
		case r.leaf.IsList():
			return v.List().Len() > 0
		case r.leaf.Kind() == protoreflect.BytesKind:
			return len(v.Bytes()) > 0
		default:
			return v.String() != ""
		}
	}
	return false
}

func markReplyCheck(call *engine.Call, step int) {
	if call.CheckedReplies == nil {
		call.CheckedReplies = make(map[int]bool)
	}
	call.CheckedReplies[step] = true
}
