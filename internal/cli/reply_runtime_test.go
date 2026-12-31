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
	"reflect"
	"testing"

	"github.com/goccy/go-yaml"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: boundary - the wire omits default scalars; presence and intermediate messages still matter.
func TestReplyCheckOnEmptyAndPopulatedWire(t *testing.T) {
	cfg := extractConfig(nil)
	c := &cfg.Load.Calls[0]
	c.Scenario = ""
	if err := yaml.Unmarshal([]byte("expect:\n  n32: 0\n  opt: 0\n  inner.amount: 0\n  mode: MODE_FAST\n  text_value: {regex: abc}\n"), c); err != nil {
		t.Fatal(err)
	}
	call := attachWide(t, cfg)
	if !call.KeepResponse || call.Put == nil {
		t.Fatal("plain call did not retain and check its reply")
	}
	none := engine.ExpectMismatch{
		{Path: "inner.amount", Operator: "equal"}, {Path: "mode", Operator: "equal"},
		{Path: "opt", Operator: "equal"}, {Path: "text_value", Operator: "regex"},
	}
	var missed engine.ExpectMismatch
	if err := call.Put(nil); !errors.As(err, &missed) || !reflect.DeepEqual(missed, none) {
		t.Errorf("empty reply errors = %v; want %v", missed, none)
	}
	wire := wideBody(t, func(set func(string, protoreflect.Value), inner func(string, protoreflect.Value)) {
		set("opt", protoreflect.ValueOfInt32(0))
		set("text_value", protoreflect.ValueOfString("xabcx"))
		set("mode", protoreflect.ValueOfEnum(1))
		inner("amount", protoreflect.ValueOfInt64(0))
	})
	if err := call.Put(wire); err != nil {
		t.Errorf("valid reply: %v", err)
	}
	if err := call.Put([]byte{0xff}); err == nil || errors.As(err, &missed) {
		t.Fatalf("invalid wire treated as field checks: %v", err)
	}
}

// Ground: contract - extraction failure wins over a mismatch, and a mismatch stops the scenario.
func TestReplyCheckAfterExtract(t *testing.T) {
	cfg := extractConfig(map[string]string{"id": "text_value"}, readerStep(nil))
	c := &cfg.Load.Calls[0]
	if err := yaml.Unmarshal([]byte("expect: {n32: 3}"), c); err != nil {
		t.Fatal(err)
	}
	call := attachWide(t, cfg)
	vals := make([]string, call.Values)
	if call.Extract == nil {
		t.Fatal("scenario head did not inspect its reply")
	}
	var missed engine.ExpectMismatch
	if err := call.Extract(nil, vals); err == nil || errors.As(err, &missed) {
		t.Fatalf("missing extract: %v", err)
	}
	err := call.Extract(wideBodyOf(t, "text_value", protoreflect.ValueOfString("w")), vals)
	if !errors.As(err, &missed) || len(missed) != 1 || missed[0] != (engine.ExpectRule{Path: "n32", Operator: "equal"}) {
		t.Fatalf("reply with extract and mismatch: %v", err)
	}
}

// Ground: boundary - not_empty measures the length, not whether an element's value is nonzero.
func TestReplyCheckCollectionFields(t *testing.T) {
	cfg := extractConfig(nil)
	c := &cfg.Load.Calls[0]
	c.Scenario = ""
	if err := yaml.Unmarshal([]byte("expect: {tags: {not_empty: true}, attrs: {not_empty: true}, raw: {not_empty: true}}"), c); err != nil {
		t.Fatal(err)
	}
	calls, err := CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, methods, err := AttachMethods(t.Context(), newExtractResolver(t, nil), cfg, calls)
	if err != nil {
		t.Fatal(err)
	}
	check := calls[0].Put
	if check == nil {
		t.Fatal("missing reply callback")
	}
	var missed engine.ExpectMismatch
	if emptyErr := check(nil); !errors.As(emptyErr, &missed) || len(missed) != 3 {
		t.Errorf("empty map, bytes and list: %v", emptyErr)
	}
	msg := dynamicpb.NewMessage(methods[0].Output)
	fields := msg.Descriptor().Fields()
	list := msg.Mutable(fields.ByName("tags")).List()
	list.Append(list.NewElement())
	entries := msg.Mutable(fields.ByName("attrs")).Map()
	entries.Set(protoreflect.ValueOfString("").MapKey(), entries.NewValue())
	msg.Set(fields.ByName("raw"), protoreflect.ValueOfBytes([]byte{0}))
	wire, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(wire); err != nil {
		t.Errorf("nonempty fields: %v", err)
	}
}
