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
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// One method as two plain calls (reviews/one-method-twice.md): pass and
// stop_on_errors judge and name each row on its own, by the key the report
// gives it. The target fails the Check whose service is "bad" (passHealth),
// so the two calls of one method are told apart by their own data.

// Ground: contract — assertion 6: pass on two plain calls of one method
// judges each row on its own calls: the good row passes, the bad row fails,
// exit 4, and each threshold names its row's key and counts its own calls.
// Mutation: methodLimits naming the second call bare (the limit judges the
// first row's numbers, or finds no row).
func TestRun_APassOnTwoPlainCallsJudgesEachRow(t *testing.T) {
	addr := startPassTarget(t, false)
	cfg := dryConfig(t, addr, "", "    - method: "+checkMethod+"\n      rps: 40\n      duration: 1s\n"+
		"      pass:\n        errors: 1%\n"+
		"    - method: "+checkMethod+"\n      rps: 40\n      duration: 1s\n"+
		"      data:\n        service: bad\n"+
		"      pass:\n        errors: 1%\n")

	res := runCLI(t.Context(), t, 30*time.Second, "-output", "json", "-c", cfg)
	out := decodeOnly(t, res.stdout)

	skipIfTheGeneratorDecided(t, res, out)

	rows := thresholdRows(t, out)
	skipIfARowWasLeftToTheGenerator(t, out, rows)
	wantExit(t, res, 4)

	if len(rows) != 2 {
		t.Fatalf("%d thresholds, want 2: one per plain call", len(rows))
	}
	bad := "/" + checkMethod + " (call 2)"
	for i, want := range []struct{ method, verdict string }{{"/" + checkMethod, "pass"}, {bad, "fail"}} {
		if rows[i]["method"] != want.method || rows[i]["verdict"] != want.verdict {
			t.Errorf("thresholds[%d] = %v %v (reason %v, outcome %v, tail %v, lag p99 %s), want %s %s",
				i, rows[i]["method"], rows[i]["verdict"], rows[i]["reason"], out["outcome"], out["tail_wait_cause"], lagP99(out),
				want.method, want.verdict)
		}
		if sent := methodRow(t, out, want.method)["sent"]; rows[i]["total"] != sent {
			t.Errorf("thresholds[%d].total = %v, want what its own row sent, %v", i, rows[i]["total"], sent)
		}
	}
}

// Ground: contract — assertion 5: stop_on_errors trips on the failing row
// alone and names it by its key, with that row's own planned rate; the good
// row of the same method is not judged for it. Exit 3, stop.method is a
// methods[] key. Mutation: the trip named by the bare method (the line names
// the first call, the plan offered is the first call's); the starved-generator
// skip removed (under stress load the run ends invalid, exit 2, and the test
// goes red on its premise).
func TestRun_AnErrorSpikeOnTwoPlainCallsNamesTheTrippedRow(t *testing.T) {
	addr := startPassTarget(t, false)
	cfg := dryConfig(t, addr, "", "    - method: "+checkMethod+"\n      rps: 50\n      duration: 20s\n"+
		"    - method: "+checkMethod+"\n      rps: 30\n      duration: 20s\n"+
		"      data:\n        service: bad\n")
	setStop(t, cfg, "5%")
	path := newJSONPath(t)

	began := time.Now()
	res := runCLI(t.Context(), t, 40*time.Second, "-json-file", path, "-c", cfg)
	took := time.Since(began)

	// A starved generator ends the run invalid, and invalid outranks the
	// spike's incomplete (exitCode): the stop assertions' premise is gone.
	doc, _ := os.ReadFile(path)
	skipIfStarved(t, res.err, doc)
	// Not only under stress: a plain `go test ./...` on four loaded cores made
	// the generator late here in 5 of 20 runs, invalid_reasons [generator_late].
	if reasons, ok := starvedReasons(doc); ok && errors.Is(res.err, ErrInvalidRun) {
		t.Skipf("invalid run (%s) on a starved generator: the stop is not judged", strings.Join(reasons, ","))
	}

	if !errors.Is(res.err, ErrIncomplete) || exitCode(res.err) != 3 {
		t.Fatalf("err = %v (exit %d), want ErrIncomplete, exit 3\nstderr:\n%s", res.err, exitCode(res.err), res.stderr)
	}
	if took > 12*time.Second {
		t.Errorf("the run took %v of its planned 20 s: the spike did not stop it", took)
	}

	tripped := checkMethod + " (call 2)"
	for name, got := range map[string]string{"stderr": res.stderr, "the report": res.stdout} {
		if !strings.Contains(got, tripped+" failed 100.0%") {
			t.Errorf("%s does not name the tripped row and its share:\n%s", name, got)
		}
		if !strings.Contains(got, "the plan offered 30 rps at that moment") {
			t.Errorf("%s: the stop line does not name the tripped row's own plan:\n%s", name, got)
		}
	}

	js := decodeOnly(t, string(readFile(t, path)))
	if got := jsonAt(t, js, "stop_reason"); got != "error_spike" {
		t.Errorf("stop_reason = %v, want error_spike", got)
	}
	if got := jsonAt(t, js, "stop", "method"); got != "/"+tripped {
		t.Errorf("stop.method = %v, want %q", got, "/"+tripped)
	}
	methodRow(t, js, "/"+tripped)
}
