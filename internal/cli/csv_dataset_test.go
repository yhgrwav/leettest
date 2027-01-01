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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/sourcecontextpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Ground: contract — the binary protobuf decoded independently must retain every integer bit and string digit.
func TestCSVDatasetWire(t *testing.T) {
	dir := t.TempDir()
	cfgfile := filepath.Join(dir, "leettest.yaml")
	for name, data := range map[string]string{
		"leettest.yaml": "app:\n  target: {ip: localhost, port: 50051}\nload:\n  calls:\n    - method: " + datasetMethod + "\n      rps: 1\n      duration: 1s\n      dataset: rows\n      dataset_format: csv\n",
		"rows":          "big,name\n9007199254740993,001\n-9223372036854775808,\"x,\ny\"\n9223372036854775807,\"q\"\"r\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.LoadFile(cfgfile)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = AttachData(t.Context(), recResolver(t), cfg, calls)
	if err != nil {
		t.Fatal(err)
	}
	desc := recMessage(t)
	if len(calls[0].Payloads) != 3 {
		t.Fatalf("payload count %d", len(calls[0].Payloads))
	}
	for i, want := range []int64{9007199254740993, -9223372036854775808, 9223372036854775807} {
		msg := dynamicpb.NewMessage(desc)
		if err := proto.Unmarshal(calls[0].Payloads[i], msg); err != nil {
			t.Fatal(err)
		}
		if got := msg.Get(desc.Fields().ByName("big")).Int(); got != want {
			t.Errorf("row %d: integer %d != %d", i, got, want)
		}
		if got := msg.Get(desc.Fields().ByName("name")).String(); got != []string{"001", "x,\ny", "q\"r"}[i] {
			t.Errorf("row %d: string %q", i, got)
		}
	}
}

// Ground: contract — schema-specific JSON representations are a CSV header
// error, even when the real protobuf field is a scalar called "value".
func TestCSVDatasetSpecialRequestShape(t *testing.T) {
	for _, tc := range []struct {
		message proto.Message
		column  string
	}{
		{&anypb.Any{}, "type_url"}, {&timestamppb.Timestamp{}, "seconds"}, {&durationpb.Duration{}, "seconds"},
		{&wrapperspb.BoolValue{}, "value"}, {&wrapperspb.Int32Value{}, "value"}, {&wrapperspb.Int64Value{}, "value"},
		{&wrapperspb.UInt32Value{}, "value"}, {&wrapperspb.UInt64Value{}, "value"}, {&wrapperspb.FloatValue{}, "value"},
		{&wrapperspb.DoubleValue{}, "value"}, {&wrapperspb.StringValue{}, "value"}, {&wrapperspb.BytesValue{}, "value"},
		{&structpb.Struct{}, "fields"}, {&structpb.ListValue{}, "values"}, {&structpb.Value{}, "string_value"},
		{&fieldmaskpb.FieldMask{}, "paths"},
	} {
		desc := tc.message.ProtoReflect().Descriptor()
		t.Run(string(desc.Name()), func(t *testing.T) {
			call := &config.Call{Method: datasetMethod, Dataset: "rows.csv", CSVHeader: &config.CSVHeader{Line: 7, Fields: []string{tc.column}}}
			for _, records := range [][]config.DatasetRecord{nil, {{Line: 8, JSON: []byte(`["private-row-value"]`)}}} {
				call.Records = records
				bodies, err := datasetBodies(protojson.UnmarshalOptions{}, desc, call)
				if bodies != nil || !errors.Is(err, ErrRequestData) || !strings.Contains(err.Error(), "rows.csv:7:") || !strings.Contains(err.Error(), "CSV") || !strings.Contains(err.Error(), "JSONL") || strings.Contains(err.Error(), "private-row-value") {
					t.Fatalf("unsupported request got bodies=%d error=%v", len(bodies), err)
				}
			}
		})
	}
}

// Ground: contract — do not equate google.protobuf with a special JSON
// mapping. Empty has normal object mapping but cannot have scalar columns.
func TestCSVDatasetOrdinaryWellKnown(t *testing.T) {
	call := &config.Call{Method: datasetMethod, Dataset: "rows.csv",
		CSVHeader: &config.CSVHeader{Line: 7, Fields: []string{"file_name"}},
		Records:   []config.DatasetRecord{{Line: 8, JSON: []byte(`["001"]`)}},
	}
	source := &sourcecontextpb.SourceContext{}
	bodies, err := datasetBodies(protojson.UnmarshalOptions{}, source.ProtoReflect().Descriptor(), call)
	if err != nil || len(bodies) != 1 {
		t.Fatalf("ordinary well-known message: %v", err)
	}
	if err := proto.Unmarshal(bodies[0], source); err != nil || source.GetFileName() != "001" {
		t.Fatalf("wire request does not fit its column: %v", err)
	}
	empty := (&emptypb.Empty{}).ProtoReflect().Descriptor()
	if _, err := datasetBodies(protojson.UnmarshalOptions{}, empty, call); !errors.Is(err, ErrRequestData) || strings.Contains(err.Error(), "use JSONL") {
		t.Errorf("Empty should use ordinary header validation: %v", err)
	}
}

// Ground: contract — JSONL keeps its own protojson representation; the CSV
// refusal must never prevent sending a wrapped scalar from a JSONL record.
func TestCSVDatasetJSONLWrapperUnaffected(t *testing.T) {
	wrapper := &wrapperspb.StringValue{}
	call := &config.Call{Method: datasetMethod, Dataset: "rows.jsonl", Records: []config.DatasetRecord{{Line: 1, JSON: []byte(`"001"`)}}}
	bodies, err := datasetBodies(protojson.UnmarshalOptions{}, wrapper.ProtoReflect().Descriptor(), call)
	if err != nil || len(bodies) != 1 {
		t.Fatalf("JSONL wrapper: %v", err)
	}
	if err := proto.Unmarshal(bodies[0], wrapper); err != nil || wrapper.GetValue() != "001" {
		t.Fatalf("JSONL scalar changed: %v", err)
	}
}

// Ground: contract — a header matching one field's proto spelling and a
// different field's explicit JSON name cannot choose the latter silently.
func TestCSVDatasetAmbiguousFieldName(t *testing.T) {
	field := func(name, jsonName string, num int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: proto.String(name), JsonName: proto.String(jsonName), Number: proto.Int32(num),
			Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()}
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("csv_names.proto"), Package: proto.String("csv.test"), Syntax: proto.String("proto3"), MessageType: []*descriptorpb.DescriptorProto{
		{Name: proto.String("Request"), Field: []*descriptorpb.FieldDescriptorProto{field("first_name", "firstName", 1), field("other", "first_name", 2), field("plain", "plain", 3)}},
	}}, nil)
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	desc := file.Messages().ByName("Request")
	if protoField, jsonField := desc.Fields().ByName("first_name"), desc.Fields().ByJSONName("first_name"); protoField == nil || jsonField == nil || protoField.Number() == jsonField.Number() {
		t.Fatal("fixture is not ambiguous")
	}
	call := &config.Call{Method: datasetMethod, Dataset: "rows.csv", CSVHeader: &config.CSVHeader{Line: 7, Fields: []string{"first_name"}},
		Records: []config.DatasetRecord{{Line: 8, JSON: []byte(`["private-row-value"]`)}},
	}
	if bodies, headerErr := datasetBodies(protojson.UnmarshalOptions{}, desc, call); bodies != nil || !errors.Is(headerErr, ErrRequestData) || !strings.Contains(headerErr.Error(), "rows.csv:7:") || strings.Contains(headerErr.Error(), "private-row-value") {
		t.Errorf("ambiguous header got %d payloads, %v", len(bodies), headerErr)
	}
	call.CSVHeader.Fields = []string{"firstName", "other", "plain"}
	call.Records[0].JSON = []byte(`["one","two","same"]`)
	bodies, err := datasetBodies(protojson.UnmarshalOptions{}, desc, call)
	if err != nil || len(bodies) != 1 {
		t.Fatalf("unambiguous header: %v", err)
	}
	msg := dynamicpb.NewMessage(desc)
	if err := proto.Unmarshal(bodies[0], msg); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, want string }{{"first_name", "one"}, {"other", "two"}, {"plain", "same"}} {
		fd := desc.Fields().ByName(protoreflect.Name(tc.name))
		if got := msg.Get(fd).String(); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
}
