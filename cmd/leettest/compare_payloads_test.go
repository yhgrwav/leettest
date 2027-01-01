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
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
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
		{"missing nullable", true}, {"missing schedule", true}, {"missing us", true}, {"null counts", true}, {"sparse settings", true}, {"case alias", true}, {"case alias only", true}, {"warmup counts", true}, {"unsent cause", true}, {"category sum", true}, {"observation sum", true}, {"bad quota", true}, {"bad precision", true}, {"negative censored", true}, {"impossible exact p99", true}, {"short duration", true}, {"impossible p99", true}, {"late p99 rank", true}, {"json field collision", true}, {"well known value", true}, {"rounded edges", false}, {"fractional tick", false}, {"timeline contradiction", true}, {"wait contradiction", true}, {"mid-bucket p99", true}, {"bad quantile null", true},
		{"offset zero", false}, {"valid censored", false}, {"offset nonzero", true}, {"offset negative", true}, {"offset null", true}, {"offset fractional", true}, {"offset string", true}, {"offset object", true}, {"bound minimum", true}, {"bound p50", true}, {"bound p90", true}, {"bound p95", true}, {"censored beyond timeouts", true}, {"scheduled shift", true}, {"finished before begun", true}, {"terminal inflight", true}, {"event after run", true}, {"nonterminal inflight", true}, {"partial second", false}, {"zero clock", true}, {"concealed generator", true}, {"concealed stream", true}, {"concealed connection", true}, {"false connection", true}, {"wrong wait leader", true}, {"missing wait data", true}, {"bad wait precision", true}, {"connection wait", false}, {"wait below tenth", false},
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
			if tc.name == "bytes field" || tc.name == "json field collision" || tc.name == "well known value" {
				var fset descriptorpb.FileDescriptorSet
				if unmarshalErr := proto.Unmarshal(schema, &fset); unmarshalErr != nil {
					t.Fatal(unmarshalErr)
				}
				for _, f := range fset.File {
					for _, m := range f.MessageType {
						if m.GetName() == "TransferRequest" {
							switch tc.name {
							case "bytes field":
								m.Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
							case "json field collision":
								m.Field[0].JsonName = proto.String("source")
								m.Field[1].JsonName = proto.String("from")
							}
						}
					}
				}
				if tc.name == "well known value" {
					fset.File[0].Dependency = append(fset.File[0].Dependency, "google/protobuf/struct.proto")
					for _, svc := range fset.File[0].Service {
						for _, m := range svc.Method {
							if m.GetName() == "Transfer" {
								m.InputType = proto.String(".google.protobuf.Value")
							}
						}
					}
					fset.File = append(fset.File, protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto))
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
				if tc.name == "rounded edges" {
					rate = 1000
				}
				if tc.name == "fractional tick" || tc.name == "partial second" {
					rate = 101
				}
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
				if tc.name == "rounded edges" {
					yaml = strings.Replace(yaml, "duration: 10s", "duration: 100ms", 1)
				}
				if tc.name == "partial second" {
					yaml = strings.Replace(yaml, "duration: 10s", "duration: 1005ms", 1)
				}
				if tc.name == "well known value" {
					yaml = strings.Replace(yaml, "data: {from:", "data: {string_value:", 1)
				}
				compression := "gzip"
				if tc.name == "uncompressed" || tc.name == "json field collision" || tc.name == "well known value" {
					compression = ""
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
				if i == 1 && tc.name == "fractional tick" {
					start = start.Add(-50 * time.Second).Add(-5 * time.Millisecond)
				}
				if i == 1 && tc.name == "overlap" {
					start = start.Add(-58 * time.Second)
				}
				report := payloadReport(t, hash, "/"+method, start, rate, 2+len(body), i, compression, tc.name)
				m := report["methods"].([]any)[0].(map[string]any)
				p99 := m["latency"].(map[string]any)["p99"].(map[string]any)
				passport := report["passport"].(map[string]any)
				raw, _ := m["request_bytes"].(map[string]any)
				if tc.name == "bad quota" {
					passport["cpu_quota"] = -1
				}
				if tc.name == "wrong counts" {
					m["sent"], report["sent"], m["observations"] = 999, 999, 999
				}
				if tc.name == "not local" {
					report["settings"].(map[string]any)["mode"] = "real"
				}
				if tc.name == "different connections" {
					report["settings"].(map[string]any)["connections"] = 2
				}
				if i == 1 {
					switch tc.name {
					case "missing nullable":
						delete(m, "invalid_reason")
					case "missing schedule":
						delete(report["schedule"].(map[string]any), "not_exact_reasons")
					case "missing us":
						delete(p99, "us")
					case "null counts":
						m["aborted"] = nil
					case "sparse settings":
						delete(report["settings"].(map[string]any), "warmup_us")
					case "case alias":
						m["FAILED"] = 0
					case "case alias only":
						m["FAILED"] = m["failed"]
						delete(m, "failed")
					case "warmup counts":
						m["warmup_sent"] = 1
					case "unsent cause":
						m["not_sent_generator"] = 1
					case "category sum":
						m["failure"].(map[string]any)["count"] = 3
					case "observation sum":
						m["observations"] = 900
					case "bad quota":
						passport["cpu_quota"] = -1
					case "bad precision":
						p99["us"] = 1
					case "negative censored":
						m["censored"] = -1
					case "impossible exact p99":
						m["censored"] = 100
					case "scheduled shift":
						rows := m["seconds"].([]any)
						first, next := rows[0].(map[string]any), rows[1].(map[string]any)
						first["scheduled_sent"] = first["scheduled_sent"].(float64) - 1
						next["scheduled_sent"] = next["scheduled_sent"].(float64) + 1
					case "finished before begun":
						rows := m["seconds"].([]any)
						first, next := rows[0].(map[string]any), rows[1].(map[string]any)
						first["succeeded"] = first["succeeded"].(float64) + 1
						next["succeeded"] = next["succeeded"].(float64) - 1
					case "event after run":
						rows := m["seconds"].([]any)
						last := rows[len(rows)-1].(map[string]any)
						last["failure"] = last["failure"].(float64) - 1
						last["in_flight"] = 1
						tail := make(map[string]any)
						for k, v := range last {
							if _, ok := v.(float64); ok {
								tail[k] = 0
							} else {
								tail[k] = v
							}
						}
						tail["failure"] = 1
						m["seconds"] = append(rows, tail)
					case "terminal inflight":
						rows := m["seconds"].([]any)
						rows[len(rows)-1].(map[string]any)["in_flight"] = 1
					case "nonterminal inflight":
						rows := m["seconds"].([]any)
						rows[0].(map[string]any)["in_flight"] = 1
					case "timeline contradiction":
						m["seconds"].([]any)[0].(map[string]any)["scheduled_sent"] = 1
					case "zero clock":
						report["clock_step_ns"] = 0
					case "concealed generator", "concealed stream", "concealed connection":
						// The fixture really contains the wait verdict before it is erased.
						if report["tail_wait_cause"] != strings.TrimPrefix(tc.name, "concealed ") {
							t.Fatalf("fixture did not produce its wait verdict: %v", report["tail_wait_cause"])
						}
						report["tail_wait_cause"] = nil
						report["invalid_reasons"] = []any{}
						report["generator_limit"] = nil
					case "false connection":
						report["tail_wait_cause"] = "connection"
					case "wrong wait leader":
						if report["tail_wait_cause"] != "connection" {
							t.Fatal("fixture did not produce a connection wait verdict")
						}
						waits := report["client_waits"].(map[string]any)
						waits["generator_calls"] = waits["connection_calls"]
						waits["generator_tail_calls"] = waits["connection_tail_calls"]
					case "missing wait data":
						m["p99_without_client_waits"] = nil
					case "bad wait precision":
						m["p99_without_client_waits"].(map[string]any)["us"] = 1
					case "connection wait":
						if report["tail_wait_cause"] != "connection" {
							t.Fatal("fixture did not produce a connection wait verdict")
						}
					case "wait below tenth":
						if report["tail_wait_cause"] != nil {
							t.Fatal("small wait incorrectly produced a verdict")
						}
					case "wait contradiction":
						report["client_waits"].(map[string]any)["generator_tail_calls"] = 1
					case "mid-bucket p99":
						p99["ns"] = 3500000
						p99["us"] = 3500
					case "bad quantile null":
						p99["lower_bound"] = nil
					case "offset zero":
						m["start_after_ns"] = 0
					case "offset nonzero":
						m["start_after_ns"] = 1
					case "offset negative":
						m["start_after_ns"] = -1
					case "offset null":
						m["start_after_ns"] = nil
					case "offset fractional":
						m["start_after_ns"] = 0.5
					case "offset string":
						m["start_after_ns"] = "0"
					case "offset object":
						m["start_after_ns"] = map[string]any{"raw": 0}
					case "bound minimum":
						m["latency"].(map[string]any)["min"].(map[string]any)["lower_bound"] = true
					case "bound p50":
						m["latency"].(map[string]any)["p50"].(map[string]any)["lower_bound"] = true
					case "bound p90":
						m["latency"].(map[string]any)["p90"].(map[string]any)["lower_bound"] = true
					case "bound p95":
						m["latency"].(map[string]any)["p95"].(map[string]any)["lower_bound"] = true
					case "censored beyond timeouts":
						m["censored"] = 1
					case "short duration":
						report["duration_us"] = 9989999
						m["last_answer_at_us"] = 9980000
					case "impossible p99":
						p99["ns"] = 20015218687
						p99["us"] = 20015218
						m["latency"].(map[string]any)["max"] = p99
					case "late p99 rank":
						p99["ns"] = 9957277695
						p99["us"] = 9957277
						m["latency"].(map[string]any)["max"] = p99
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
			bad := tc.bad
			if tc.name == "offset zero" {
				// The flow-offset branch adds this optional field; older schemas
				// correctly reject an unknown field, while the combined schema accepts 0.
				methods, _ := reflect.TypeFor[cli.JSONReport]().FieldByName("Methods")
				_, known := methods.Type.Elem().FieldByName("StartAfterNS")
				bad = !known
			}
			if bad {
				if r.err == nil || r.stdout != "" {
					t.Fatalf("expected no comparison, got %v %q", r.err, r.stdout)
				}
				return
			}
			if r.err != nil {
				t.Fatal(r.err)
			}
			if tc.name == "partial second" {
				if !strings.Contains(r.stdout, "101 RPS") || !strings.Contains(r.stdout, "1/102") {
					t.Fatalf("bad partial second output %q", r.stdout)
				}
				return
			}
			if tc.name == "fractional tick" {
				if !strings.Contains(r.stdout, "101 RPS") || !strings.Contains(r.stdout, "1/1010") {
					t.Fatalf("bad tick output %q", r.stdout)
				}
				return
			}
			if tc.name == "rounded edges" {
				if !strings.Contains(r.stdout, "1000 RPS") || !strings.Contains(r.stdout, "0/100") || !strings.Contains(r.stdout, "120.061951ms") {
					t.Fatalf("bad edge output %q", r.stdout)
				}
				return
			}
			for _, w := range []string{"100 RPS", "3 B", "24 B", "2.500607ms", "3.500031ms", "1/1000"} {
				if !strings.Contains(r.stdout, w) {
					t.Errorf("missing %s in %q", w, r.stdout)
				}
			}
		})
	}
}

// payloadReport builds a serialized fixture with production's report writer
// from deterministic in-memory Stats results. It starts no RPCs or workers.
func payloadReport(t *testing.T, hash, method string, start time.Time, rate, size, side int, compression, name string) map[string]any {
	t.Helper()
	plan := 10 * time.Second
	if name == "partial second" {
		plan = 1005 * time.Millisecond
	}
	edge := name == "rounded edges"
	if edge {
		plan = 100 * time.Millisecond
	}
	stats := engine.NewStats()
	stats.Reserve(plan+time.Second, method)
	stats.Start(start, 0)
	var end time.Time
	ticks := (engine.Stage{StartRPS: rate, TargetRPS: rate, Duration: plan}).Ticks()
	for k := uint64(0); k < ticks; k++ {
		at := start.Add(time.Duration(k) * time.Second / time.Duration(rate))
		latency := time.Duration(2500000 + side*1000000)
		if edge && k < 2 {
			latency = 120000100 * time.Nanosecond
		}
		if name == "valid censored" && side == 1 && k == ticks-1 {
			latency = time.Second
		}
		if name == "fractional tick" && k == ticks-1 {
			latency = 10 * time.Nanosecond
		}
		done := at.Add(latency)
		outcome := engine.Outcome{Category: engine.CategorySuccess, SentAt: at, DoneAt: done, RawBytes: size, WireBytes: 12, ResponseBytes: 2}
		if side == 1 && k == ticks-1 && !edge {
			if name == "valid censored" {
				outcome.Category = engine.CategoryTimeout
			} else {
				outcome.Category = engine.CategoryServerFault
			}
		}
		begun := at
		if side == 1 {
			switch name {
			case "concealed generator":
				begun = at.Add(2 * time.Millisecond)
				outcome.SentAt = begun
			case "concealed stream":
				outcome.StreamWait = 2 * time.Millisecond
				outcome.SentAt = at.Add(outcome.StreamWait)
			case "concealed connection", "connection wait", "wrong wait leader":
				outcome.ConnWait = 2 * time.Millisecond
				outcome.SentAt = at.Add(outcome.ConnWait)
			case "wait below tenth":
				outcome.ConnWait = 50 * time.Microsecond
				outcome.SentAt = at.Add(outcome.ConnWait)
			}
		}
		stats.Record(engine.Result{Method: method, ScheduledAt: at, BegunAt: begun, Deadline: at.Add(time.Second), Outcome: outcome})
		if done.After(end) {
			end = done
		}
	}
	stats.EndSending(start.Add(plan))
	stats.Finish(end)
	report := stats.Report()
	report.Planned = plan
	m := &report.Methods[0]
	m.GRPCMethod = method
	m.RPSLow, m.RPSHigh = rate, rate
	m.PlannedDuration = plan
	m.Timeout = time.Second
	fixture := cli.NewJSONReport(cli.JSONRun{
		Target: "127.0.0.1:50051", Name: "fixture", Version: "test", Outcome: cli.OutcomeComplete, StartedAt: start,
		Run: cli.RunReport{
			Report: report, ClockStep: time.Nanosecond, MethodsSource: &cli.MethodsSource{Kind: cli.SourceProtoset},
			Passport: &cli.Passport{ConfigSHA256: hash, OS: "linux", Arch: "amd64", NumCPU: 4, GOMAXPROCS: 4, GoVersion: "go1.26"},
			Settings: &cli.RunSettings{Mode: "local", Compression: compression, MaxInFlight: 5000, Connections: 1},
		},
	})
	raw, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Ground: contract — all conventional spellings of help take the same
// offline path and write usage without attempting to open a report.
func TestComparePayloadsHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "-help", "--h"} {
		res := runCLI(t.Context(), t, time.Second, "compare-payloads", arg)
		if res.err != nil || !strings.Contains(res.stdout, "compare-payloads BASE.yaml BASE.json NEW.yaml NEW.json") {
			t.Errorf("%s: got err %v, usage %q", arg, res.err, res.stdout)
		}
	}
}
