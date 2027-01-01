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
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Ground: contract — exercise the user's offline command, real configs and the
// stand's actual protobuf schema; the reports are explicit synthetic fixtures.
func TestComparePayloads(t *testing.T) {
	const method = "wallet.v1.WalletService/Transfer"
	const secret = "PRIVATE_PAYLOAD_CANARY"
	for _, tc := range []struct {
		name string
		bad  bool
	}{
		{"different fixed bodies", false}, {"mismatched hash", true}, {"different actual schedule", true},
		{"different configured rate", true}, {"dynamic request", true}, {"credentials", true},
		{"invalid verdict", true}, {"overlap", true}, {"equal byte counts", true}, {"p99 bound", true},
		{"different host", true}, {"wrong method", true}, {"no observations", true}, {"different gzip sample", true},
		{"bytes field", false}, {"changed field", true}, {"multiple documents", true}, {"uncompressed", false}, {"absent failure count", true}, {"absent quantile precision", true}, {"ordinary compare", true}, {"wrong counts", true}, {"not local", true}, {"different connections", true}, {"fractional rate", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			schema, err := os.ReadFile("../../examples/wallet.protoset")
			if err != nil {
				t.Fatal(err)
			}
			save := func(name string, b []byte) string {
				p := filepath.Join(d, name)
				if writeErr := os.WriteFile(p, b, 0o600); writeErr != nil {
					t.Fatal(writeErr)
				}
				return p
			}
			if tc.name == "bytes field" {
				var fset descriptorpb.FileDescriptorSet
				if unmarshalErr := proto.Unmarshal(schema, &fset); unmarshalErr != nil {
					t.Fatal(unmarshalErr)
				}
				for _, f := range fset.File {
					for _, m := range f.MessageType {
						if m.GetName() == "TransferRequest" {
							m.Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
						}
					}
				}
				schema, err = proto.Marshal(&fset)
				if err != nil {
					t.Fatal(err)
				}
			}
			save("wallet.protoset", schema)
			args := []string{"compare-payloads"}
			for i, body := range []string{"a", secret} {
				rate := 100
				if i == 1 && tc.name == "equal byte counts" {
					body = "b"
				}
				if i == 1 && tc.name == "different configured rate" {
					rate = 101
				}
				value := body
				if tc.name == "bytes field" {
					value = base64.StdEncoding.EncodeToString([]byte(body))
				}
				yaml := fmt.Sprintf("app:\n  target: {ip: 127.0.0.1, port: 50051}\n  tls: false\n  compression: gzip\n  protoset: wallet.protoset\nload:\n  calls:\n    - method: %s\n      duration: 10s\n      timeout: 1s\n      rps: %d\n      data: {from: %q}\n", method, rate, value)
				if i == 1 && tc.name == "changed field" {
					yaml = strings.Replace(yaml, "data: {from:", "data: {to:", 1)
				}
				if i == 1 && tc.name == "multiple documents" {
					yaml += "---\nname: abandoned\n"
				}
				if i == 1 && tc.name == "dynamic request" {
					yaml += "      templates: true\n"
				}
				if i == 1 && tc.name == "credentials" {
					yaml = strings.Replace(yaml, "  tls:", "  metadata: {authorization: "+secret+"}\n  tls:", 1)
				}
				if tc.name == "uncompressed" {
					yaml = strings.Replace(yaml, "  compression: gzip\n", "", 1)
				}
				if tc.name == "fractional rate" {
					yaml = strings.Replace(yaml, "rps: 100", "rps: 100.5", 1)
				}
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(yaml)))
				if i == 1 && tc.name == "mismatched hash" {
					hash = strings.Repeat("0", 64)
				}
				start := time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC)
				if i == 1 && tc.name == "overlap" {
					start = start.Add(-58 * time.Second)
				}
				passport := map[string]any{"config_sha256": hash, "os": "linux", "arch": "amd64", "num_cpu": 4, "gomaxprocs": 4, "go_version": "go1.26"}
				raw := map[string]any{"raw": 2 + len(body), "wire": 12}
				p99 := map[string]any{"ns": 2500000 + i*1000000, "us": 2500 + i*1000, "lower_bound": false}
				m := map[string]any{"method": "/" + method, "grpc_method": "/" + method, "sent": 1000, "failed": i, "planned_rps_low": rate, "planned_rps_high": rate, "planned_duration_us": 10000000, "timeout_us": 1000000, "latency": map[string]any{"p99": p99}, "observations": 1000, "request_bytes": raw}
				report := map[string]any{"schema_version": 1, "mode": "run", "leettest_version": "test", "target": "127.0.0.1:50051", "outcome": "complete", "started_at": start.Format(time.RFC3339Nano), "methods_source": "protoset", "duration_us": 10000000, "planned_us": 10000000, "warmup_us": 0, "schedule": map[string]any{"exact": true}, "passport": passport, "settings": map[string]any{"mode": "local", "compression": "gzip", "connections": 1, "max_in_flight": 5000}, "sent": 1000, "failed": i, "methods": []any{m}}
				m["aborted"], m["not_sent"] = 0, 0
				report["aborted"], report["not_sent"] = 0, 0
				if tc.name == "wrong counts" {
					m["sent"], report["sent"], m["observations"] = 999, 999, 999
				}
				if tc.name == "not local" {
					report["settings"].(map[string]any)["mode"] = "real"
				}
				if tc.name == "different connections" {
					report["settings"].(map[string]any)["connections"] = 2
				}
				if tc.name == "uncompressed" {
					m["request_bytes"] = nil
					report["settings"] = map[string]any{"mode": "local", "connections": 1, "max_in_flight": 5000}
				}
				if i == 1 {
					switch tc.name {
					case "absent failure count":
						delete(m, "failed")
						delete(report, "failed")
					case "absent quantile precision":
						delete(p99, "lower_bound")
					case "different actual schedule":
						m["planned_rps_high"] = 110
					case "invalid verdict":
						report["outcome"] = "invalid"
					case "p99 bound":
						p99["lower_bound"] = true
					case "different host":
						passport["num_cpu"] = 8
					case "wrong method":
						m["grpc_method"] = "/other.S/Call"
					case "no observations":
						m["observations"] = 0
					case "different gzip sample":
						raw["raw"] = 999
					}
				}
				data, err := json.Marshal(report)
				if err != nil {
					t.Fatal(err)
				}
				args = append(args, save(fmt.Sprintf("%d.yaml", i), []byte(yaml)), save(fmt.Sprintf("%d.json", i), data))
			}
			if tc.name == "ordinary compare" {
				r := runCLI(t.Context(), t, 10*time.Second, "compare", args[2], args[4])
				if r.err == nil || !strings.Contains(r.stdout, "passport.config_sha256") {
					t.Fatalf("ordinary compare lost its config guard: %v", r.err)
				}
				return
			}
			r := runCLI(t.Context(), t, 10*time.Second, args...)
			if strings.Contains(fmt.Sprint(r.err, r.stdout, r.stderr), secret) {
				t.Fatal("request field was echoed")
			}
			if tc.bad {
				if r.err == nil || r.stdout != "" {
					t.Fatalf("expected no comparison, got %v %q", r.err, r.stdout)
				}
				return
			}
			if r.err != nil {
				t.Fatal(r.err)
			}
			for _, w := range []string{"100 RPS", "3 B", "24 B", "2.5ms", "3.5ms", "1/1000"} {
				if !strings.Contains(r.stdout, w) {
					t.Errorf("missing %s in %q", w, r.stdout)
				}
			}
		})
	}
}
