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

package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ground: contract — the real offline checker validates all cells against the local method without contacting the target.
func TestCheckCSVDataset(t *testing.T) {
	lis, h := watchTarget(t)
	const schema = "syntax=\"proto3\"; package grpc.health.v1; message HealthCheckRequest { enum Kind { ZERO=0; ONE=1; } uint64 account_id=1; bool active=2; string note=3; bytes raw=4; Kind kind=5; repeated string nested=6; } message HealthCheckResponse {} service Health { rpc Check(HealthCheckRequest) returns (HealthCheckResponse); }"
	for _, tc := range []struct{ name, input, location string }{
		{"scalars", "accountId,active,note,raw,kind\n18446744073709551615,true,001,AQI=,ONE\n", ""},
		{"range", "account_id,note\n5,\"two\nlines\"\n\n18446744073709551616,secret\n", "rows:5:"},
		{"fraction", "account_id,note\n1e2,secret\n", "rows:2:"},
		{"boolean", "active,note\nTRUE,secret\n", "rows:2:"},
		{"enum", "kind,note\n1,secret\n", "rows:2:"},
		{"bytes", "raw\n$secret\n", "rows:2:"},
		{"unknown", "\nsecret\nvalue\n", "rows:2:"},
		{"aliases", "\naccountId,account_id\n3,4\n", "rows:2:"},
		{"unsupported", "nested\nsecret\n", "rows:1:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, step := range []bool{false, true} {
				fields := "      dataset: rows\n      dataset_format: csv\n"
				if step {
					fields = "      scenario: chain\n      steps:\n        - method: " + checkMethod + "\n" + strings.ReplaceAll(fields, "      ", "          ")
				}
				dir := layout(t, map[string]string{"health.proto": schema, "rows": tc.input, "leettest.yaml": checkApp(lis.Addr().String()) + checkBody(fields)})
				res := checkCLI(t.Context(), t, 5*time.Second, "check", "-c", filepath.Join(dir, "leettest.yaml"))
				if tc.location == "" {
					if res.err != nil {
						t.Errorf("step %t: %v", step, res.err)
					}
					continue
				}
				if res.err == nil || !strings.Contains(res.stderr, tc.location) || strings.Contains(res.stderr+res.stdout, "secret") {
					t.Errorf("step %t: %v; %s", step, res.err, res.stderr)
				}
			}
		})
	}
	if lis.accepts.Load() != 0 || h.calls.Load() != 0 {
		t.Fatal("offline checker contacted target")
	}
}

// Ground: contract — the offline checker names the header, not a row, for
// unsupported request shapes, in plain calls and scenario steps alike.
func TestCheckCSVSpecialRequestShape(t *testing.T) {
	lis, h := watchTarget(t)
	for _, tc := range []struct {
		name, schema, format, input string
		wantErr                     bool
	}{
		{"wrapper", `syntax="proto3"; package grpc.health.v1; import "google/protobuf/wrappers.proto"; service Health { rpc Check(google.protobuf.StringValue) returns (google.protobuf.StringValue); }`, "csv", "\nvalue\nprivate-row-value\n", true},
		{"ordinary", `syntax="proto3"; package grpc.health.v1; message StringValue { string value=1; } service Health { rpc Check(StringValue) returns (StringValue); }`, "csv", "\nvalue\n001\n", false},
		{"jsonl", `syntax="proto3"; package grpc.health.v1; import "google/protobuf/wrappers.proto"; service Health { rpc Check(google.protobuf.StringValue) returns (google.protobuf.StringValue); }`, "jsonl", "\"001\"\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, step := range []bool{false, true} {
				fields := "      dataset: rows\n      dataset_format: " + tc.format + "\n"
				if step {
					fields = "      scenario: chain\n      steps:\n        - method: " + checkMethod + "\n" + strings.ReplaceAll(fields, "      ", "          ")
				}
				dir := layout(t, map[string]string{"health.proto": tc.schema, "rows": tc.input, "leettest.yaml": checkApp(lis.Addr().String()) + checkBody(fields)})
				res := checkCLI(t.Context(), t, 5*time.Second, "check", "-c", filepath.Join(dir, "leettest.yaml"))
				if tc.wantErr {
					if res.err == nil || !strings.Contains(res.stderr, "rows:2:") || !strings.Contains(res.stderr, "CSV") || !strings.Contains(res.stderr, "JSONL") || strings.Contains(res.stderr+res.stdout, "private-row-value") {
						t.Errorf("step %t: %v; %s", step, res.err, res.stderr)
					}
				} else if res.err != nil {
					t.Errorf("step %t: %v; %s", step, res.err, res.stderr)
				}
			}
		})
	}
	if lis.accepts.Load() != 0 || h.calls.Load() != 0 {
		t.Fatal("offline checker contacted target")
	}
}
