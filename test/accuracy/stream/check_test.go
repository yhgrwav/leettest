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
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/test/stand"
)

const leetFixture = `{"schema_version":1,"mode":"run","outcome":"complete","schedule":{"exact":true},"methods":[{"method":"/grpc.health.v1.Health/Watch","sent":200,"failed":0,"not_sent":0,"aborted":0,"streaming":{"first_message":{"count":200,"p50":{"ns":20000000,"lower_bound":false}},"gaps":{"count":400},"duration":{"count":200,"p50":{"ns":64000000,"lower_bound":false},"p90":{"ns":65000000,"lower_bound":false},"p99":{"ns":66000000,"lower_bound":false}},"messages_received":600,"bytes_received":800,"censored":{"count":0}}}]}`
const ghzFixture = `{"count":200,"errorDistribution":{},"statusCodeDistribution":{"OK":200},"latencyDistribution":[{"percentage":50,"latency":64000000},{"percentage":90,"latency":65000000},{"percentage":99,"latency":66000000}]}`

// Ground: contract - ghz measures whole RPCs, not time to the first message; the stand is independent.
func TestCrossToolChecksDoNotCompareFirstAgainstWholeRPC(t *testing.T) {
	obs := stand.WatchStats{Started: 200, Sent: 600, Bytes: 800}
	l, err := leetNumbers([]byte(leetFixture), obs)
	if err != nil {
		t.Fatal(err)
	}
	g, err := ghzNumbers([]byte(ghzFixture), obs)
	if err != nil {
		t.Fatal(err)
	}
	if l.first != 20*time.Millisecond || l.duration[0] != 64*time.Millisecond || g.first != 0 || g.calls != 200 || g.duration != l.duration {
		t.Fatalf("incorrect metrics: %+v %+v", l, g)
	}
	if err = compare(l, g); err != nil {
		t.Fatal(err)
	}
	g.duration[2] += 2 * time.Millisecond
	if err = compare(l, g); err != nil {
		t.Fatalf("inclusive tolerance: %v", err)
	}
	g.duration[2]++
	if err = compare(l, g); err == nil {
		t.Fatal("out-of-tolerance p99 accepted")
	}
}

// Ground: contract - incomplete input and absent counters must not turn a measurement green.
func TestCrossToolChecksRejectUnusableData(t *testing.T) {
	obs := stand.WatchStats{Started: 200, Sent: 600, Bytes: 800}
	for _, c := range []struct {
		name, old, next string
		ghz             bool
	}{
		{"invalid run", "complete", "invalid", false}, {"wrong RPC count", `"sent":200`, `"sent":199`, false},
		{"wrong message count", `"messages_received":600`, `"messages_received":599`, false}, {"wrong byte count", `"bytes_received":800`, `"bytes_received":799`, false}, {"wrong gaps", `"gaps":{"count":400}`, `"gaps":{"count":399}`, false},
		{"absent percentile", `{"ns":66000000,"lower_bound":false}`, "null", false}, {"censored", "\"censored\":{\"count\":0}", "\"censored\":{\"count\":1}", false},
		{"missing failed", `"failed":0,`, "", false}, {"null failed", `"failed":0`, `"failed":null`, false},
		{"missing aborted", `"aborted":0,`, "", false}, {"null aborted", `"aborted":0`, `"aborted":null`, false},
		{"missing not_sent", `"not_sent":0,`, "", false}, {"null not_sent", `"not_sent":0`, `"not_sent":null`, false},
		{"missing censored", `,"censored":{"count":0}`, "", false}, {"null censored", `"censored":{"count":0}`, `"censored":null`, false},
		{"missing censored count", `"censored":{"count":0}`, `"censored":{}`, false}, {"null censored count", `"censored":{"count":0}`, `"censored":{"count":null}`, false},
		{"ghz server error", "OK", "Unavailable", true}, {"missing ghz percentile", "99", "95", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, read := leetFixture, leetNumbers
			if c.ghz {
				src, read = ghzFixture, ghzNumbers
			}
			if _, err := read([]byte(strings.Replace(src, c.old, c.next, 1)), obs); err == nil {
				t.Fatal("broken measurement accepted")
			}
		})
	}
	if _, err := leetNumbers([]byte(leetFixture), stand.WatchStats{}); err == nil {
		t.Fatal("missing stand observation accepted")
	}
}

// Ground: contract - an omitted lower_bound flag cannot prove the quantile
// was measured exactly. Every displayed or compared LeetTest quantile needs
// an explicit false and nanoseconds, including the first-message observation
// not in ghz. Falling back to legacy microseconds is not acceptable evidence.
func TestCrossToolChecksRequireExplicitQuantileFields(t *testing.T) {
	obs := stand.WatchStats{Started: 200, Sent: 600, Bytes: 800}
	for _, quantile := range []struct{ name, ns, us string }{
		{"first-message p50", "20000000", "20000"},
		{"duration p50", "64000000", "64000"},
		{"duration p90", "65000000", "65000"},
		{"duration p99", "66000000", "66000"},
	} {
		t.Run(quantile.name, func(t *testing.T) {
			field := `{"ns":` + quantile.ns + `,"lower_bound":false}`
			for _, tc := range []struct{ name, replacement string }{
				{"missing lower_bound", `{"ns":` + quantile.ns + `}`},
				{"null lower_bound", `{"ns":` + quantile.ns + `,"lower_bound":null}`},
				{"true lower_bound", `{"ns":` + quantile.ns + `,"lower_bound":true}`},
				{"missing ns", `{"us":` + quantile.us + `,"lower_bound":false}`},
				{"null ns", `{"us":` + quantile.us + `,"ns":null,"lower_bound":false}`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					broken := strings.Replace(leetFixture, field, tc.replacement, 1)
					if broken == leetFixture {
						t.Fatal("fixture did not contain the quantile field")
					}
					if _, err := leetNumbers([]byte(broken), obs); err == nil {
						t.Fatal("quantile without explicit exact nanoseconds accepted")
					}
				})
			}
		})
	}
}

// Ground: contract - absence is not an observation of zero activity or errors.
func TestEvidenceFilesRequireExplicitEmptyObservations(t *testing.T) {
	const oracle = `{"Started":200,"Sent":600,"Active":0,"Peak":2,"Bytes":800}`
	for _, tc := range []struct {
		name, standJSON, report string
		allow                   bool
	}{
		{"complete", oracle, ghzFixture, true},
		{"missing stand active", strings.Replace(oracle, `"Active":0,`, "", 1), ghzFixture, false},
		{"null stand active", strings.Replace(oracle, `"Active":0`, `"Active":null`, 1), ghzFixture, false},
		{"missing ghz errors", oracle, strings.Replace(ghzFixture, `"errorDistribution":{},`, "", 1), false},
		{"null ghz errors", oracle, strings.Replace(ghzFixture, `"errorDistribution":{}`, `"errorDistribution":null`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "ghz"), 0o700); err != nil {
				t.Fatal(err)
			}
			for name, contents := range map[string]string{"stand.json": tc.standJSON, "report.json": tc.report} {
				if err := os.WriteFile(filepath.Join(dir, "ghz", name), []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := load(dir, "ghz")
			if (err == nil) != tc.allow {
				t.Fatalf("accepted=%v, want %v: %v", err == nil, tc.allow, err)
			}
		})
	}
}

// A ghz error message can contain the target's reply. Do not copy it to CI stderr.
func TestGhzDiagnosticDoesNotEchoDistributionKeys(t *testing.T) {
	const private = "private-response-marker"
	for _, report := range []string{
		strings.Replace(ghzFixture, `"errorDistribution":{}`, `"errorDistribution":{"`+private+`":1}`, 1),
		strings.Replace(ghzFixture, `"OK":200`, `"`+private+`":200`, 1),
	} {
		_, err := ghzNumbers([]byte(report), stand.WatchStats{Started: 200, Sent: 600, Bytes: 800})
		if err == nil || strings.Contains(err.Error(), private) {
			t.Error("a failure must be explained without the distribution key")
		}
	}
}

// Valid JSON with trailing whitespace is still an oversized evidence file.
func TestEvidenceRejectsOversizedFiles(t *testing.T) {
	const limit = 16 << 20
	for _, name := range []string{"stand.json", "report.json"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sub := filepath.Join(dir, "ghz")
			if err := os.Mkdir(sub, 0o700); err != nil {
				t.Fatal(err)
			}
			for f, data := range map[string]string{"stand.json": `{"Started":200,"Sent":600,"Active":0,"Peak":2,"Bytes":800}`, "report.json": ghzFixture} {
				b := []byte(data)
				if f == name {
					b = append(b, bytes.Repeat([]byte{' '}, limit+1-len(b))...)
				}
				if err := os.WriteFile(filepath.Join(sub, f), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := load(dir, "ghz"); err == nil {
				t.Fatal("oversized file accepted")
			}
		})
	}
}
