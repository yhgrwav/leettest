// Copyright 2026 Egor Gorbunov
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// This distribution also includes software licensed under the Commons Clause;
// see the LICENSE file included with this distribution.

package measure

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
	walletv1 "github.com/yhgrwav/leettest/test/stand/proto/wallet/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// expect checks run through the whole stack: config → stand → sender → engine
// → report. The spec's worked example (§3.4) is instantiated on the stock wallet
// stand: three dataset records drive GetBalance, whose reply echoes wallet_id
// and always carries amount 1000. Checks wallet_id equal w-a and amount equal
// 999 give one success and two bad responses with three violations — the same
// shape as §3.4 (the literal id/status/not_empty split needs fields the stock
// proto does not have). Compile stubs: none read or checked yet, so every test
// that expects a check to be accepted or evaluated is red until the code. The
// guards without expect are green now and stay so.

const expectWorkedExampleYAML = `app:
  target:
    ip: localhost
    port: 50051
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 1
      duration: 3s
      timeout: 1s
      dataset: requests.jsonl
      expect:
        wallet_id:
          equal: w-a
        amount:
          equal: 999
`

// expectStackRun loads a config from disk, wires it to the stand exactly as the
// CLI does, runs it and returns the report plus the JSON and text renderings.
func expectStackRun(t *testing.T, yamlText, records string) (engine.Report, engine.MethodReport, string, string) {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "requests.jsonl"), []byte(records), 0o600); err != nil {
		t.Fatalf("write records: %v", err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(yamlText), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile() = %v, want expect accepted in the config", err)
	}

	s := stand.Start(nil)
	defer s.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), ceiling)
	defer cancel()

	sender := grpcsender.New(grpcsender.Options{
		Target:      s.Target(),
		DialOptions: []grpc.DialOption{s.DialOption()},
	})
	if err := sender.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer sender.Close()

	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		t.Fatalf("CallsFromConfig() = %v", err)
	}
	unchecked, _, err := cli.AttachMethods(ctx, descriptor.NewReflectionResolver(sender.Conn()), cfg, calls)
	if err != nil {
		t.Fatalf("AttachMethods() = %v", err)
	}
	if len(unchecked) != 0 {
		t.Fatalf("unchecked methods = %v, want none: the stand reflects", unchecked)
	}

	eng, err := engine.New(engine.Options{
		Calls:       calls,
		Sender:      sender,
		MaxInFlight: engine.InFlightNeed(calls) + 2,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	report, err := eng.Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Incomplete {
		t.Fatalf("report incomplete: %v", report)
	}
	if len(report.Methods) != 1 {
		t.Fatalf("%d method rows, want 1", len(report.Methods))
	}
	m := report.Methods[0]

	var jsonBuf bytes.Buffer
	if err := cli.WriteJSON(&jsonBuf, cli.JSONRun{
		Target:    "localhost:50051",
		Version:   "v0.0.0-test",
		Outcome:   cli.OutcomeComplete,
		StartedAt: time.Now(),
		Run:       cli.RunReport{Report: report},
	}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var textBuf bytes.Buffer
	cli.PrintReport(&textBuf, "stand", cli.RunReport{Report: report})

	return report, m, jsonBuf.String(), textBuf.String()
}

// Ground: contract — the spec's worked example through the whole stack: three
// measured calls, one success, bad_response.count 2, three violations grouped
// by (path, operator) in UTF-8 order; the failed checks add no entry to the
// target gRPC error-code counters, unlike extract failures.
// Mutations: expect ignored; violations counted as target codes; rows unsorted.
func TestExpect_WorkedExampleThroughTheWholeStack(t *testing.T) {
	records := "{\"wallet_id\":\"w-a\"}\n{\"wallet_id\":\"\"}\n{\"wallet_id\":\"w-a\"}\n"

	_, m, jsonText, text := expectStackRun(t, expectWorkedExampleYAML, records)

	if m.Sent != 3 {
		t.Errorf("sent = %d, want 3", m.Sent)
	}
	if m.Failed != 2 {
		t.Errorf("failed = %d, want 2: the two replies that fail a check", m.Failed)
	}
	if m.BadResponse.Count != 2 {
		t.Errorf("bad_response.count = %d, want 2", m.BadResponse.Count)
	}
	for _, c := range m.FailureCodes {
		if c.Code == "OK" && c.FromTarget {
			t.Errorf("failure codes contain OK from the target (%+v): an expect failure adds no code counter", c)
		}
	}

	wantJSON := `"expect_failures":[{"path":"amount","operator":"equal","count":2},{"path":"wallet_id","operator":"equal","count":1}]`
	if !strings.Contains(jsonText, wantJSON) {
		t.Errorf("JSON lacks %s\nfull JSON: %s", wantJSON, jsonText)
	}
	for _, line := range []string{"  expect amount equal 2", "  expect wallet_id equal 1"} {
		if !strings.Contains(text, line) {
			t.Errorf("text report lacks %q\nfull text:\n%s", line, text)
		}
	}
	if !strings.Contains(text, "  bad response") {
		t.Errorf("text report lacks the bad response row the expect lines sit under\nfull text:\n%s", text)
	}
}

// Ground: contract — checks configured and all passing leave an empty array in
// JSON and print no expect line: the key is present because checks exist.
// Mutation: key omitted when nothing failed; a zero-count row printed.
func TestExpect_AllChecksPassLeaveAnEmptyArray(t *testing.T) {
	yamlText := strings.Replace(expectWorkedExampleYAML,
		"      expect:\n        wallet_id:\n          equal: w-a\n        amount:\n          equal: 999\n",
		"      expect:\n        wallet_id:\n          equal: w-a\n", 1)
	records := "{\"wallet_id\":\"w-a\"}\n{\"wallet_id\":\"w-a\"}\n{\"wallet_id\":\"w-a\"}\n"

	_, m, jsonText, text := expectStackRun(t, yamlText, records)

	if m.Failed != 0 {
		t.Errorf("failed = %d, want 0: every reply passes", m.Failed)
	}
	if !strings.Contains(jsonText, `"expect_failures":[]`) {
		t.Errorf(`JSON lacks "expect_failures":[]`+"\nfull JSON: %s", jsonText)
	}
	if strings.Contains(text, "  expect ") {
		t.Errorf("text report prints an expect line with no violations\nfull text:\n%s", text)
	}
}

// Ground: contract — without checks the expect_failures key is absent from the
// JSON entirely: reports of runs that never configured expect do not change.
// Green now, stays green.
func TestExpect_KeyAbsentWithoutChecks(t *testing.T) {
	yamlText := strings.Replace(expectWorkedExampleYAML,
		"      expect:\n        wallet_id:\n          equal: w-a\n        amount:\n          equal: 999\n", "", 1)
	records := "{\"wallet_id\":\"w-a\"}\n{\"wallet_id\":\"w-a\"}\n{\"wallet_id\":\"w-a\"}\n"

	_, m, jsonText, _ := expectStackRun(t, yamlText, records)

	if m.Sent != 3 || m.Failed != 0 {
		t.Errorf("sent = %d, failed = %d, want 3 and 0", m.Sent, m.Failed)
	}
	if strings.Contains(jsonText, "expect_failures") {
		t.Errorf("JSON mentions expect_failures without any checks configured\nfull JSON: %s", jsonText)
	}
}

// Ground: boundary — a reply larger than max_response_size is refused by the
// codec as bad_response not from the target, and no check runs on it: there is
// no reply to check. Green now for the oversize mechanics; the expect half of
// this rule needs the config path above to accept expect first.
func TestExpect_OversizeReplyIsNotChecked(t *testing.T) {
	s := stand.Start(nil)
	defer s.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), ceiling)
	defer cancel()

	sender := grpcsender.New(grpcsender.Options{
		Target:           s.Target(),
		DialOptions:      []grpc.DialOption{s.DialOption()},
		MaxResponseBytes: 1024,
	})
	if err := sender.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer sender.Close()

	body, err := proto.Marshal(&walletv1.GetBalanceRequest{WalletId: strings.Repeat("w", 2000)})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	call := load("/wallet.v1.WalletService/GetBalance", 1, time.Second, time.Second)
	call.Payload = body

	eng, err := engine.New(engine.Options{Calls: []engine.Call{call}, Sender: sender, MaxInFlight: 4})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	report, err := eng.Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(report.Methods) != 1 {
		t.Fatalf("%d method rows, want 1", len(report.Methods))
	}
	m := report.Methods[0]
	if m.Sent != 1 {
		t.Errorf("sent = %d, want 1", m.Sent)
	}
	if m.BadResponse.Count != 1 {
		t.Errorf("bad_response.count = %d, want 1: the codec refused the oversize reply", m.BadResponse.Count)
	}
	found := false
	for _, c := range m.FailureCodes {
		if c.Code == "ResourceExhausted" && !c.FromTarget && c.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("failure codes = %+v, want ResourceExhausted not from the target among them", m.FailureCodes)
	}

	var jsonBuf bytes.Buffer
	if err := cli.WriteJSON(&jsonBuf, cli.JSONRun{
		Target:    "localhost:50051",
		Version:   "v0.0.0-test",
		Outcome:   cli.OutcomeComplete,
		StartedAt: time.Now(),
		Run:       cli.RunReport{Report: report},
	}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if strings.Contains(jsonBuf.String(), "expect_failures") {
		t.Errorf("JSON mentions expect_failures for a run without checks\nfull JSON: %s", jsonBuf.String())
	}
}