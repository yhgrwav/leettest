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

package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// flowsYAML is a config with only flows: body is the lines of load.flows (two
// spaces of indent already written).
func flowsYAML(body string) string {
	return "app:\n  target:\n    ip: localhost\n    port: 50051\nload:\n  flows:\n" + body
}

const validFlow = `    - name: wallets
      pools:
        wallets: {max_records: 500}
      parts:
        - method: wallet.v1.WalletService/GetBalance
          rps: 10
          duration: 5s
          templates: true
          data: {wallet_id: "wallet-{{seq}}"}
          put:
            wallets: {id: wallet_id, funds: amount}
        - method: wallet.v1.WalletService/Transfer
          rps: 30
          duration: 5s
          timeout: 300ms
          templates: true
          take: {from: wallets, to: wallets}
          data:
            from: "{{take.from.id}}"
            to: "{{take.to.id}}"
            amount: "{{take.from.funds}}"
`

// Ground: contract — flows is config API: each part becomes a call with its
// own rate, start and timeout, carrying what it puts and takes; calls written
// under calls stay as they were.
func TestFlows_PartsBecomeCallsWithTheirOwnRates(t *testing.T) {
	cfg, err := config.Parse([]byte(flowsYAML(validFlow)))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if len(cfg.Load.Calls) != 2 {
		t.Fatalf("calls = %d, want 2: one for each part", len(cfg.Load.Calls))
	}

	creator, take := cfg.Load.Calls[0], cfg.Load.Calls[1]

	if creator.RPS != 10 || take.RPS != 30 {
		t.Errorf("rps = %d and %d, want 10 and 30: each part has its own", creator.RPS, take.RPS)
	}
	if take.Flow == nil || take.Flow.Take["from"] != "wallets" {
		t.Errorf("the second part's flow ref = %+v, want take from wallets", take.Flow)
	}
	if creator.Flow == nil || creator.Flow.Put["wallets"]["id"] != "wallet_id" {
		t.Errorf("the first part's flow ref = %+v, want put wallets.id from wallet_id", creator.Flow)
	}
	if take.Timeout.Milliseconds() != 300 {
		t.Errorf("timeout = %s, want 300ms of the part", take.Timeout)
	}
	if got := cfg.Load.Flows[0].Pools["wallets"].MaxRecords; got != 500 {
		t.Errorf("max_records = %d, want 500", got)
	}
}

func TestFlows_PoolSizeDefaultsAndOldConfigsAreUntouched(t *testing.T) {
	cfg, err := config.Parse([]byte(flowsYAML(strings.Replace(validFlow, "{max_records: 500}", "{}", 1))))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if got := cfg.Load.Flows[0].Pools["wallets"].MaxRecords; got != config.DefaultPoolRecords {
		t.Errorf("max_records = %d, want the default %d", got, config.DefaultPoolRecords)
	}

	plain, err := config.Parse([]byte(datasetYAML("")))
	if err != nil {
		t.Fatalf("parse an old config: %v", err)
	}
	if len(plain.Load.Calls) != 1 || len(plain.Load.Flows) != 0 || plain.Load.Calls[0].Flow != nil {
		t.Errorf("an old config has %d calls and %d flows, want 1 call and none", len(plain.Load.Calls), len(plain.Load.Flows))
	}
}

// Ground: contract — every mistake of a flow is a config error before the
// start, with the place of the mistake; nothing is left to fail in the middle.
func TestFlows_MistakesAreErrorsBeforeTheStart(t *testing.T) {
	for _, tc := range []struct {
		name string
		from string
		to   string
		want string
	}{
		{"take from an unknown pool", "take: {from: wallets, to: wallets}", "take: {from: nope, to: wallets}", "load.flows[0].parts[1].take.from"},
		{"put into an unknown pool", "put:\n            wallets:", "put:\n            nope:", "the pool \"nope\" is not declared"},
		{"a record field that does not exist", "{{take.from.id}}", "{{take.from.nope}}", "have the fields"},
		{"a name that is not in take", "{{take.to.id}}", "{{take.other.id}}", "take has no \"other\""},
		{"take that data never reads", "to: \"{{take.to.id}}\"\n", "to: x\n", "never reads {{take.to"},
		{"take without templates", "          templates: true\n          take", "          take", "take needs templates: true"},
		{"a bad pool field name", "{id: wallet_id, funds: amount}", "{\"i d\": wallet_id, funds: amount}", "load.flows[0].parts[0].put.wallets"},
		{"a pool nobody fills", "          put:\n            wallets: {id: wallet_id, funds: amount}\n", "", "no part puts anything into it"},
		{"a pool nobody reads", "take: {from: wallets, to: wallets}", "take: {}", "nothing takes from it"},
		{"too many records", "max_records: 500", "max_records: 1000001", "max_records 1000001"},
		{"more names than records", "max_records: 500", "max_records: 1", "keeps 1"},
		{"a bad flow name", "name: wallets", "name: \"a b\"", "name \"a b\""},
		{"no rate", "rps: 30", "rps: 0", "rps must be positive"},
		{"a scenario's extract in a part that takes", "{{take.to.id}}", "{{take.to.id}}{{extract.id}}", "{{extract.id}}"},
		{"a scenario's extract in a part that puts", "wallet-{{seq}}", "{{extract.id}}", "{{extract.id}}"},
		{"a timeout with no value", "timeout: 300ms", "timeout:", "has no value"},
		{"templates with no value", "          templates: true\n          take", "          templates:\n          take", "templates must be true or false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(validFlow, tc.from, tc.to, 1)
			if text == validFlow {
				t.Fatalf("the test did not change the config: %q", tc.from)
			}

			_, err := config.Parse([]byte(flowsYAML(text)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one that says %q", err, tc.want)
			}
		})
	}
}

// Ground: boundary — memory is bounded by the config: the worst case of all
// the pools, records × values × the longest value, stays under the limit.
func TestFlows_PoolsThatCouldHoldTooMuchAreRefused(t *testing.T) {
	big := strings.Replace(validFlow, "{max_records: 500}", "{max_records: 1000000}", 1)

	_, err := config.Parse([]byte(flowsYAML(big)))
	if !errors.Is(err, config.ErrFlowMemory) {
		t.Fatalf("error = %v, want ErrFlowMemory: 1,000,000 records of 2 values of 256 bytes is 488 MiB", err)
	}

	ok := strings.Replace(validFlow, "{max_records: 500}", "{max_records: 400000}", 1)
	if _, err := config.Parse([]byte(flowsYAML(ok))); err != nil {
		t.Errorf("400,000 records of 2 values (195 MiB) is under the limit, got %v", err)
	}
}

func TestFlows_ASearchCannotRunThem(t *testing.T) {
	cfg := flowsYAML(validFlow) + "  breakpoint: {from: 10, to: 100, step: 10, hold: 10s, settle: 2s}\n"

	_, err := config.Parse([]byte(cfg))
	if !errors.Is(err, config.ErrFlowsBreakpoint) {
		t.Fatalf("error = %v, want ErrFlowsBreakpoint", err)
	}
}

// Ground: contract — {{take.<name>.<field>}} reads a record a part took, and
// only a part of a flow has one: a call under calls is refused.
func TestFlows_TakePlaceholderOutsideAFlowIsRefused(t *testing.T) {
	_, err := config.Parse([]byte(datasetYAML("      templates: true\n      data: {id: \"{{take.a.b}}\"}\n")))
	if !errors.Is(err, config.ErrTemplatesUnknown) {
		t.Fatalf("error = %v, want ErrTemplatesUnknown", err)
	}
}

func TestParseTemplate_TakeIsReadAsANameWithADot(t *testing.T) {
	parts, bad := config.ParseTemplate("a {{take.from.id}} b")
	if bad != "" || len(parts) != 3 || parts[1].Extract != "from.id" {
		t.Fatalf("parts = %+v, bad = %q, want text, take from.id, text", parts, bad)
	}

	for _, wrong := range []string{"{{take.from}}", "{{take.a.b.c}}", "{{take..id}}", "{{take.1a.id}}", "{{ take.a.b}}"} {
		if _, bad := config.ParseTemplate(wrong); bad == "" {
			t.Errorf("%s was accepted", wrong)
		}
	}
}

// Ground: contract — a record has the same fields wherever it comes from.
func TestFlows_TwoProducersMustPutTheSameFields(t *testing.T) {
	second := `        - method: wallet.v1.WalletService/GetBalance
          rps: 5
          duration: 5s
          templates: true
          data: {wallet_id: "other-{{seq}}"}
          put:
            wallets: {id: wallet_id}
`

	_, err := config.Parse([]byte(flowsYAML(validFlow + second)))
	if err == nil || !strings.Contains(err.Error(), "the fields are") {
		t.Fatalf("error = %v, want one that says the fields differ", err)
	}
}

// {{extract.<name>}} reads the reply of an earlier step of a scenario. A call
// with no steps has no such reply: the config is refused, not the run broken
// in the middle.
// Ground: contract — a config error comes before the load.
func TestTemplates_ExtractInACallWithoutAScenarioIsRefused(t *testing.T) {
	_, err := config.Parse([]byte(datasetYAML("      templates: true\n      data: {id: \"{{extract.id}}\"}\n")))
	if !errors.Is(err, config.ErrTemplatesUnknown) || !strings.Contains(err.Error(), "{{extract.id}}") {
		t.Fatalf("error = %v, want ErrTemplatesUnknown that names {{extract.id}}", err)
	}
}

// Ground: boundary — warmup covers run time, not the delayed part's own clock.
func TestFlowStartAfterWarmupBoundary(t *testing.T) {
	for _, tc := range []struct {
		delay   string
		wantErr bool
	}{
		{"0s", true}, {"999999999ns", true}, {"1s", true}, {"1000000001ns", false}, {"3s", false},
	} {
		raw := strings.Replace(flowsYAML(validFlow), "  flows:", "  warmup: 2s\n  flows:", 1)
		raw = strings.Replace(raw, "rps: 30\n          duration: 5s", "rps: 30\n          duration: 1s\n          start_after: "+tc.delay, 1)
		_, err := config.Parse([]byte(raw))
		if tc.wantErr != errors.Is(err, config.ErrWarmupCoversTheCall) || (!tc.wantErr && err != nil) {
			t.Errorf("delay %s: %v", tc.delay, err)
		}
	}
}

// Ground: contract — null, numeric and malformed offsets must not silently start a part immediately.
func TestFlowStartAfterInvalid(t *testing.T) {
	for _, value := range []string{"-1ns", "1", "null", "~", "''", "false", "[1s]", "nope", "2562047h47m16.854775807s"} {
		raw := strings.Replace(flowsYAML(validFlow), "rps: 30", "rps: 30\n          start_after: "+value, 1)
		if _, err := config.Parse([]byte(raw)); err == nil {
			t.Errorf("accepted start_after: %s", value)
		}
	}
}

// Ground: contract — a merged null is not an implicit request to start early.
func TestFlowStartAfterAlias(t *testing.T) {
	raw := "app: {target: {ip: localhost, port: 1}}\nload:\n  flows:\n  - name: f\n    parts:\n    - method: a.B/C\n      rps: 1\n      duration: 1s\n      data: &defaults {start_after: VALUE}\n      <<: *defaults\n"
	for _, tc := range []struct {
		value string
		valid bool
	}{{"null", false}, {"!!int 4", false}, {"250ms", true}} {
		_, err := config.Parse([]byte(strings.Replace(raw, "VALUE", tc.value, 1)))
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.value, err)
		}
	}
}
