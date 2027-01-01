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
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
)

// Ground: contract — the new JSON format is selected only by the explicit
// repeat combination; unrelated incompatible flags are still refused.
func TestRepeatJSONFlags(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		args       []string
		wantErr    bool
	}{
		{name: "json", path: "plan.yaml"},
		{name: "file", path: "plan.yaml", args: []string{"-json-file", "out.json"}, wantErr: true},
		{name: "stdin", path: "-", wantErr: true},
		{name: "metrics", path: "plan.yaml", args: []string{"-metrics-listen", "127.0.0.1:0"}, wantErr: true},
		{name: "dry", path: "plan.yaml", args: []string{"-dry-run"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := flag.NewFlagSet("repeat", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			fs.String("json-file", "", "")
			fs.String("metrics-listen", "", "")
			fs.Bool("dry-run", false, "")
			if err := fs.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			if err := checkRepeatFlags(fs, 2, tc.path, "json"); (err != nil) != tc.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// Ground: contract — the production series output writes one JSON object;
// stop/invalid preserve the exit code and never show a partial spread.
func TestRepeatJSONSeries(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		results                 []error
		noReportAt              int
		stopAfterFirst          bool
		wantCode, wantCompleted int
		wantCodes               string
	}{
		{name: "complete", results: []error{nil, nil}, wantCompleted: 2, wantCodes: "[0,0]"},
		{name: "missed then complete", results: []error{ErrThresholdsFailed, nil}, wantCode: 4, wantCompleted: 2, wantCodes: "[4,0]"},
		{name: "invalid", results: []error{nil, ErrInvalidRun}, wantCode: 2, wantCompleted: 1, wantCodes: "[0,2]"},
		{name: "stop during", results: []error{ErrIncomplete}, wantCode: 3, wantCodes: "[3]"},
		{name: "stop between", results: []error{nil}, stopAfterFirst: true, wantCode: 3, wantCompleted: 1, wantCodes: "[0]"},
		{name: "no report", noReportAt: 1, wantCode: 1},
		{name: "no report on second", results: []error{nil}, noReportAt: 2, wantCode: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			s := repeatSeries{flags: runFlags{repeat: 2, output: "json"}, stdout: &out}
			calls := 0
			err := s.runWith(t.Context(), func(_ context.Context, i int) (cli.RunReport, error, error) {
				calls++
				if i == tc.noReportAt {
					return cli.RunReport{}, nil, errors.New("synthetic setup error")
				}
				if i > len(tc.results) {
					t.Fatalf("unexpected run %d", i)
				}
				if tc.stopAfterFirst {
					s.stopped.Store(true)
				}
				return cli.RunReport{}, tc.results[i-1], nil
			}, "test")
			if code := exitCode(err); code != tc.wantCode {
				t.Fatalf("exit %d, want %d: %v", code, tc.wantCode, err)
			}
			if tc.wantCode == 1 {
				if out.Len() != 0 {
					t.Errorf("stdout on exit 1: %q", out.String())
				}
				return
			}
			if calls != len(tc.results) {
				t.Errorf("%d runs, want %d", calls, len(tc.results))
			}
			if !json.Valid(out.Bytes()) || strings.Count(out.String(), "\n") != 1 {
				t.Fatalf("not one JSON object: %q", out.String())
			}
			wantCompleted := fmt.Sprintf(`"completed_runs":%d`, tc.wantCompleted)
			if !strings.Contains(out.String(), wantCompleted) || !strings.Contains(out.String(), `"run_exit_codes":`+tc.wantCodes) {
				t.Errorf("report: %s", out.String())
			}
			if partial := strings.Contains(out.String(), `"spread":null`); partial != (tc.wantCode == 2 || tc.wantCode == 3) {
				t.Errorf("unexpected spread: %s", out.String())
			}
		})
	}
}

func TestRepeatJSONWriteFailure(t *testing.T) {
	s := repeatSeries{flags: runFlags{repeat: 2, output: "json"}, stdout: failWriter{}}
	err := s.runWith(t.Context(), func(context.Context, int) (cli.RunReport, error, error) {
		return cli.RunReport{}, ErrThresholdsFailed, nil
	}, "test")
	if exitCode(err) != 1 {
		t.Fatalf("exit %d, want 1: %v", exitCode(err), err)
	}
}

// Ground: signal — the real CLI path writes JSON for a repeat and emits
// work-in-progress messages elsewhere. This uses only the existing fake
// sender; a repeat of 1 keeps the existing run mode.
func TestRepeatJSONIntegration(t *testing.T) {
	cfg := writeConfig(t, "127.0.0.1:1", checkMethod, plaintext)
	for _, tc := range []struct{ n, mode string }{{"1", "run"}, {"2", "repeat"}} {
		t.Run(tc.n, func(t *testing.T) {
			res := runCLI(t.Context(), t, 30*time.Second, "-c", cfg, "-fake", "-repeat", tc.n, "-output", "json")
			if res.err != nil || !json.Valid([]byte(res.stdout)) || !strings.Contains(res.stdout, `"mode":"`+tc.mode+`"`) {
				t.Fatalf("exit %d, %v\n%s\n%s", exitCode(res.err), res.err, res.stdout, res.stderr)
			}
		})
	}
}
