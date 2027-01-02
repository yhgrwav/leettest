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
	"encoding/json"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yhgrwav/leettest/pkg/config"
)

// csvBodies resolves the header just once. In particular a proto field name
// and its JSON spelling cannot silently overwrite one another.
func csvBodies(opts protojson.UnmarshalOptions, desc protoreflect.MessageDescriptor, header *config.CSVHeader, records []config.DatasetRecord) (bodies [][]byte, badLine int) {
	if csvSpecialJSON(desc) {
		return nil, header.Line
	}
	fields := make([]protoreflect.FieldDescriptor, len(header.Fields))
	seen := make(map[protoreflect.FieldNumber]bool, len(fields))
	for i, name := range header.Fields {
		fd := desc.Fields().ByJSONName(name)
		protoField := desc.Fields().ByName(protoreflect.Name(name))
		if fd != nil && protoField != nil && fd.Number() != protoField.Number() {
			return nil, header.Line // the column names two different fields
		}
		if fd == nil {
			fd = protoField
		}
		if fd == nil || seen[fd.Number()] || fd.IsList() || fd.IsMap() || fd.Message() != nil {
			return nil, header.Line
		}
		fields[i] = fd
		seen[fd.Number()] = true
	}
	bodies = make([][]byte, len(records))
	for i, rec := range records {
		var cells []string
		if err := json.Unmarshal(rec.JSON, &cells); err != nil || len(cells) != len(fields) {
			return nil, rec.Line
		}
		// Marshal one row at a time; the retained data is the encoded protobuf,
		// not a second copy of the input containing all field names in every row.
		obj := make(map[string]any, len(fields))
		for j, fd := range fields {
			value, ok := csvScalar(fd, cells[j])
			if !ok {
				return nil, rec.Line
			}
			obj[fd.JSONName()] = value
		}
		raw, err := json.Marshal(obj)
		if err != nil {
			return nil, rec.Line
		}
		body, fits := recordBody(opts, desc, raw)
		if !fits {
			return nil, rec.Line
		}
		bodies[i] = body
	}
	return bodies, 0
}

// csvSpecialJSON names the protobuf types with a special protojson mapping:
// their descriptor fields are not the keys of a regular request object. Empty
// and the other google.protobuf messages with regular JSON objects are not
// special here. Keep this list aligned with protojson's custom mappings.
func csvSpecialJSON(desc protoreflect.MessageDescriptor) bool {
	switch desc.FullName() {
	case "google.protobuf.Any", "google.protobuf.Timestamp", "google.protobuf.Duration",
		"google.protobuf.BoolValue", "google.protobuf.Int32Value", "google.protobuf.Int64Value",
		"google.protobuf.UInt32Value", "google.protobuf.UInt64Value", "google.protobuf.FloatValue",
		"google.protobuf.DoubleValue", "google.protobuf.StringValue", "google.protobuf.BytesValue",
		"google.protobuf.Struct", "google.protobuf.ListValue", "google.protobuf.Value",
		"google.protobuf.FieldMask":
		return true
	default:
		return false
	}
}

func csvScalar(fd protoreflect.FieldDescriptor, s string) (any, bool) {
	switch fd.Kind() {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind, protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, err := strconv.ParseInt(s, 10, 64)
		return n, err == nil // protojson checks a narrower field's range.
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := strconv.ParseUint(s, 10, 64)
		return n, err == nil
	case protoreflect.BoolKind:
		return s == "true", s == "true" || s == "false"
	case protoreflect.EnumKind:
		return s, fd.Enum().Values().ByName(protoreflect.Name(s)) != nil
	default:
		// Strings, bytes and floats have a protobuf JSON string form. In
		// particular "001" is text when the field is a string.
		return s, true
	}
}
