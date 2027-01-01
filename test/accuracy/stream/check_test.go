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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/test/stand"
)

const leetFixture = `{"schema_version":1,"mode":"run","outcome":"complete","schedule":{"exact":true},"methods":[{"method":"/grpc.health.v1.Health/Watch","sent":200,"failed":0,"not_sent":0,"aborted":0,"streaming":{"first_message":{"count":200,"p50":{"ns":20000000}},"gaps":{"count":400},"duration":{"count":200,"p50":{"ns":64000000},"p90":{"ns":65000000},"p99":{"ns":66000000}},"messages_received":600,"bytes_received":800,"censored":{"count":0}}}]}`
const ghzFixture = `{"count":200,"statusCodeDistribution":{"OK":200},"latencyDistribution":[{"percentage":50,"latency":64000000},{"percentage":90,"latency":65000000},{"percentage":99,"latency":66000000}]}`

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
		{"absent percentile", `{"ns":66000000}`, "null", false}, {"censored", "\"censored\":{\"count\":0}", "\"censored\":{\"count\":1}", false},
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
