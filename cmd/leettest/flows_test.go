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
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// Flows end to end: parts at their own rates pass what replies held through a
// pool, over a real connection, schema from reflection. The target is the
// wallet target of the extract tests: GetBalance answers with the wallet it was
// asked about and the amount 1000 + N, Transfer records what it got.

func flowConfig(t *testing.T, addr, flow string) string {
	t.Helper()

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}

	cfg := fmt.Sprintf("app:\n  target:\n    ip: %s\n    port: %s\n  tls: false\nload:\n  flows:\n%s", host, port, flow)

	path := filepath.Join(t.TempDir(), "leettest.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

// walletFlow makes wallets at 40 rps and transfers between two of them at 40
// rps: the parts have their own rates and one pool.
func walletFlow(pool string) string {
	return `    - name: wallets
      pools:
        wallets: ` + pool + `
      parts:
        - method: wallet.v1.WalletService/GetBalance
          rps: 40
          duration: 1s
          templates: true
          data: {wallet_id: "wallet-{{seq}}"}
          put:
            wallets: {id: wallet_id, funds: amount}
        - method: wallet.v1.WalletService/Transfer
          rps: 40
          duration: 1s
          templates: true
          take: {from: wallets, to: wallets}
          data:
            from: "{{take.from.id}}"
            to: "{{take.to.id}}"
            amount: "{{take.from.funds}}"
`
}

// What a transfer carries is what two replies of the first part held: two
// different wallets, and the amount of the one it comes from. The parts ran at
// their own rates, and a secret from a reply is nowhere in the report.
// Ground: contract — the whole path: config, reflection, put, the pool, the
// gate, the body, the wire; checked on what the target received.
// Mutations: the same record for both names; a value from another record; the
// pool kept per part.
func TestRun_APartTakesWhatAnotherPartPut(t *testing.T) {
	addr, wallet := startWalletTarget(t, false)

	res := runCLI(t.Context(), t, 30*time.Second, "-c", flowConfig(t, addr, walletFlow("{max_records: 100}")))
	if res.err != nil {
		t.Fatalf("run: %v\nstdout:\n%s\nstderr:\n%s", res.err, res.stdout, res.stderr)
	}

	seen := wallet.seen()
	if len(seen) == 0 {
		t.Fatalf("Transfer got no request\nstdout:\n%s", res.stdout)
	}

	for _, s := range seen {
		from, to := walletOfSeq.FindStringSubmatch(s.from), walletOfSeq.FindStringSubmatch(s.to)
		if from == nil || to == nil {
			t.Fatalf("transfer %+v: both ends must be wallets some GetBalance was asked about", s)
		}

		if s.from == s.to {
			t.Errorf("transfer from %s to itself: two names that take are two different records", s.from)
		}

		n, _ := strconv.Atoi(from[1])
		if want := int64(1000 + n); s.amount != want {
			t.Errorf("transfer from %s has amount %d, want %d: the funds of the record it came from", s.from, s.amount, want)
		}
	}

	for _, want := range []string{"flow wallets", "pool wallets: "} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("the report lacks %q:\n%s", want, res.stdout)
		}
	}

	// The values of the replies are not the report's business.
	if leaked := regexp.MustCompile(`wallet-\d+`).FindString(res.stdout + res.stderr); leaked != "" {
		t.Errorf("a value from a reply, %q, is in the report or the log", leaked)
	}
}

type jsonPoolOut struct {
	Name       string `json:"name"`
	MaxRecords int    `json:"max_records"`
	Put        int    `json:"put"`
	Taken      int    `json:"taken"`
	Replaced   int    `json:"replaced"`
	Empty      int    `json:"empty"`
	Peak       int    `json:"peak"`
}

func flowPoolsOf(t *testing.T, stdout string) []jsonPoolOut {
	t.Helper()

	var out struct {
		Flows []struct {
			Name  string        `json:"name"`
			Pools []jsonPoolOut `json:"pools"`
		} `json:"flows"`
	}

	if err := json.Unmarshal([]byte(stdout), &out); err != nil || len(out.Flows) != 1 {
		t.Fatalf("flows of the JSON: %v, %d flows\n%s", err, len(out.Flows), stdout)
	}

	return out.Flows[0].Pools
}

// Memory is the pool's size: with 5 records and 40 put, 5 are held and 35 were
// replaced, and the JSON says so, with counts and nothing else of the values.
// Ground: boundary — max_records bounds the memory of the run.
func TestRun_APoolNeverHoldsMoreThanItsSize(t *testing.T) {
	addr, _ := startWalletTarget(t, false)

	res := runCLI(t.Context(), t, 30*time.Second, "-output", "json", "-c", flowConfig(t, addr, walletFlow("{max_records: 5}")))
	if res.err != nil {
		t.Fatalf("run: %v\n%s", res.err, res.stderr)
	}

	pools := flowPoolsOf(t, res.stdout)
	p := pools[0]

	if p.Name != "wallets" || p.MaxRecords != 5 || p.Peak != 5 {
		t.Errorf("pool = %+v, want wallets of 5 records, peak 5", p)
	}
	if p.Put < 30 || p.Replaced != p.Put-5 {
		t.Errorf("put %d, replaced %d, want 30 or more put and all but 5 replaced", p.Put, p.Replaced)
	}
	if p.Taken%2 != 0 || p.Taken == 0 {
		t.Errorf("taken = %d, want an even number: each tick takes two", p.Taken)
	}
	if strings.Contains(res.stdout, "wallet-") {
		t.Error("a value from a reply is in the JSON report")
	}
}

// With consume each record goes out once: no wallet is in two transfers.
// Ground: contract — consume: true.
func TestRun_AConsumingPoolGivesEachRecordOnce(t *testing.T) {
	addr, wallet := startWalletTarget(t, false)

	res := runCLI(t.Context(), t, 30*time.Second, "-c", flowConfig(t, addr, walletFlow("{max_records: 1000, consume: true}")))
	if res.err != nil {
		t.Fatalf("run: %v\n%s", res.err, res.stdout)
	}

	used := map[string]bool{}

	for _, s := range wallet.seen() {
		for _, w := range []string{s.from, s.to} {
			if used[w] {
				t.Fatalf("wallet %s is in two transfers although the pool consumes", w)
			}
			used[w] = true
		}
	}

	if len(used) == 0 {
		t.Fatal("no transfers were sent")
	}
}

// A pool nothing was ever put into leaves the parts that take from it with
// nothing to send: the run is invalid, and the report says why.
// Ground: contract — exit code 2, and the part sends nothing.
func TestRun_APoolNeverFilledMakesTheRunInvalid(t *testing.T) {
	addr, wallet := startWalletTarget(t, true)

	res := runCLI(t.Context(), t, 30*time.Second, "-c", flowConfig(t, addr, walletFlow("{}")))

	if !errors.Is(res.err, ErrInvalidRun) {
		t.Fatalf("run error = %v, want the run invalid\n%s", res.err, res.stdout)
	}
	if got := len(wallet.seen()); got != 0 {
		t.Errorf("Transfer got %d requests, want none: there was never a record to take", got)
	}
	if !strings.Contains(res.stdout, "nothing was ever put into pool wallets") {
		t.Errorf("the report does not say the pool was never filled:\n%s", res.stdout)
	}
}

// A path the reply does not have, or a field the pool does not hold, is an
// error before anything is sent.
// Ground: contract — config errors come before the load.
func TestRun_AMistakeInAFlowIsAnErrorBeforeTheLoad(t *testing.T) {
	for name, tc := range map[string]struct{ from, to, want string }{
		"a path not in the reply": {"funds: amount", "funds: nope", "nope"},
		"a field not in the pool": {"{{take.from.funds}}", "{{take.from.nope}}", "have the fields"},
	} {
		t.Run(name, func(t *testing.T) {
			addr, wallet := startWalletTarget(t, false)
			flow := strings.Replace(walletFlow("{}"), tc.from, tc.to, 1)

			res := runCLI(t.Context(), t, 30*time.Second, "-c", flowConfig(t, addr, flow))

			if res.err == nil || !strings.Contains(res.err.Error(), tc.want) {
				t.Fatalf("error = %v, want one that says %q", res.err, tc.want)
			}
			if len(wallet.seen()) != 0 {
				t.Error("a request was sent although the config is wrong")
			}
		})
	}
}

// A dry run checks the parts and sends nothing of them.
// Ground: contract — a dry run never sends a request built of a record that
// does not exist.
func TestRun_ADryRunChecksFlowPartsAndSendsNone(t *testing.T) {
	addr, wallet := startWalletTarget(t, false)

	res := runCLI(t.Context(), t, 30*time.Second, "-dry-run", "-c", flowConfig(t, addr, walletFlow("{}")))
	if res.err != nil {
		t.Fatalf("dry run: %v\n%s", res.err, res.stdout)
	}

	if len(wallet.seen()) != 0 {
		t.Error("a dry run sent a transfer")
	}
	if !strings.Contains(res.stdout, "2 parts checked") {
		t.Errorf("the dry run does not say the parts were checked:\n%s", res.stdout)
	}
}

// A pool that was asked and never given leaves a run invalid; one that was
// given something does not, whatever it missed at the start.
// Ground: contract — the state of a run (exit code 2) follows the pools.
func TestRunState_AStarvedPoolIsInvalid(t *testing.T) {
	pool := func(put, empty int) cli.RunReport {
		return cli.RunReport{Flows: []cli.FlowReport{{Name: "f", Pools: []cli.PoolReport{{Name: "p", Put: put, Empty: empty}}}}}
	}

	if got := runState(pool(0, 3)); got != threshold.Invalid {
		t.Errorf("state of a pool with 3 misses and nothing put = %v, want invalid", got)
	}
	if got := runState(pool(5, 3)); got != threshold.Complete {
		t.Errorf("state of a pool that was filled after 3 misses = %v, want complete", got)
	}
	if got := runState(pool(0, 0)); got != threshold.Complete {
		t.Errorf("state of a pool nobody asked = %v, want complete", got)
	}
}

// A part whose every tick found too few records sent nothing, whatever went
// into the pool: the run is invalid and names the part, in the text and in the JSON.
// Ground: contract — exit code 2 for a part that tested nothing.
func TestRun_APartThatNeverFoundARecordMakesTheRunInvalid(t *testing.T) {
	addr, wallet := startWalletTarget(t, false)
	// One wallet in the whole run, and each transfer needs two.
	flow := strings.Replace(walletFlow("{}"), "rps: 40", "rps: 1", 1)
	path := flowConfig(t, addr, flow)

	res := runCLI(t.Context(), t, 30*time.Second, "-c", path)

	if !errors.Is(res.err, ErrInvalidRun) {
		t.Fatalf("run error = %v, want the run invalid\n%s", res.err, res.stdout)
	}
	if got := len(wallet.seen()); got != 0 {
		t.Fatalf("Transfer got %d requests, want none", got)
	}
	if want := "part 1 (wallet.v1.WalletService/Transfer)"; !strings.Contains(res.stdout, want) {
		t.Errorf("the report does not name %s:\n%s", want, res.stdout)
	}

	res = runCLI(t.Context(), t, 30*time.Second, "-output", "json", "-c", path)

	var out struct {
		Outcome string   `json:"outcome"`
		Reasons []string `json:"invalid_reasons"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if out.Outcome != "invalid" || !slices.Contains(out.Reasons, "flow_starved") {
		t.Errorf("outcome %q, reasons %v, want invalid with flow_starved", out.Outcome, out.Reasons)
	}
}

// Ground: contract — an error about a part names the keys the user wrote: put
// and take, never extract, which is a key of scenarios.
func TestRun_AFlowErrorNamesPutAndTake(t *testing.T) {
	for name, tc := range map[string]struct{ from, to, want string }{
		"a put path":         {"funds: amount", "funds: nope", "put.wallets.funds"},
		"a take of a string": {`amount: "{{take.from.funds}}"`, `amount: "{{take.from.id}}"`, "{{take.from.id}} is string"},
	} {
		t.Run(name, func(t *testing.T) {
			addr, _ := startWalletTarget(t, false)
			flow := strings.Replace(walletFlow("{}"), tc.from, tc.to, 1)

			res := runCLI(t.Context(), t, 30*time.Second, "-c", flowConfig(t, addr, flow))

			if res.err == nil || !strings.Contains(res.err.Error(), tc.want) || strings.Contains(res.err.Error(), "extract") {
				t.Fatalf("error = %v, want one that says %q and not extract", res.err, tc.want)
			}
		})
	}
}

// Ground: contract — offline check and the ordinary CLI report agree on a small delayed plan.
// The fake sender does not test pool extraction or deliver traffic to a target.
func TestFlowStartAfterCLI(t *testing.T) {
	for _, tc := range []struct {
		offset              string
		plannedUS, offsetNS int64
	}{
		{"0s", 1000, 0}, {"20.000001ms", 21000, 20000001},
	} {
		path := flowConfig(t, "127.0.0.1:1", "    - name: wallets\n      parts:\n        - {method: a.B/Call, rps: 1, duration: 1ms, start_after: "+tc.offset+"}\n")
		if got := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", path); got.err != nil {
			t.Fatalf("check: %v %s", got.err, got.stderr)
		}
		got := runCLI(t.Context(), t, 10*time.Second, "-fake", "-output", "json", "-c", path)
		if got.err != nil && !errors.Is(got.err, ErrInvalidRun) {
			t.Fatalf("fake: %v %s", got.err, got.stderr)
		}
		var out struct {
			Planned int64 `json:"planned_us"`
			Methods []struct {
				Start    *int64 `json:"start_after_ns"`
				Duration int64  `json:"planned_duration_us"`
				Rate     int    `json:"planned_rps_low"`
				Sent     int    `json:"sent"`
			} `json:"methods"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &out); err != nil {
			t.Fatal(err)
		}
		if out.Planned != tc.plannedUS || len(out.Methods) != 1 {
			t.Fatalf("plan %d methods %v", out.Planned, out.Methods)
		}
		m := out.Methods[0]
		if (tc.offsetNS == 0) != (m.Start == nil) || (m.Start != nil && *m.Start != tc.offsetNS) || m.Duration != 1000 || m.Rate != 1 || m.Sent != 1 {
			t.Fatalf("offset %s: %+v", tc.offset, m)
		}
	}
}
