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

package cli

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
)

// Ground: contract — distinguish physical failures from status mismatches, including zero and absent.
func TestExpectedStatusesReport(t *testing.T) {
	r := engine.Report{Sent: 5, Failed: 2, Methods: []engine.MethodReport{
		{Method: "demo.S/A", Sent: 1},
		{Method: "demo.S/B", Sent: 4, Failed: 2, StatusOutcomes: &engine.StatusOutcomes{Expected: []engine.ExpectedStatus{{Code: "NOT_FOUND", RefusalLatency: engine.RefusalLatency{Count: 2}}}}},
	}}
	j := jsonRun(r)
	n := 2
	j.Run.Stop = &errstop.Trip{Method: "demo.S/B", UnexpectedStop: true, Unexpected: &n, Failed: 0, Total: 4}
	out := writeJSON(t, j)
	ms := field(t, out, "methods").([]any)
	if field(t, out, "stop_reason") != "unexpected_spike" || field(t, out, "stop", "failed") != float64(0) || field(t, out, "stop", "unexpected") != float64(2) {
		t.Fatalf("incorrect stop: %+v", out["stop"])
	}
	for _, key := range []string{"unexpected", "expected_statuses"} {
		if _, ok := ms[0].(map[string]any)[key]; ok {
			t.Errorf("unconfigured row carries %s", key)
		}
	}
	if field(t, ms[1], "unexpected") != float64(0) || field(t, ms[1], "failed") != float64(2) {
		t.Fatal("mismatch count must not hide transport failures")
	}
	statusRows := field(t, ms[1], "expected_statuses").([]any)
	if len(statusRows) != 1 || field(t, statusRows[0], "code") != "NOT_FOUND" || field(t, statusRows[0], "count") != float64(2) || field(t, statusRows[0], "p99") != nil {
		t.Fatalf("codes %+v", statusRows)
	}
	for _, lang := range reportLanguages {
		var b strings.Builder
		PrintReport(&b, "localhost:50051", RunReport{Report: r, Language: lang})
		if !strings.Contains(b.String(), "NOT_FOUND") {
			t.Errorf("%s: expectation row missing", lang)
		}
	}
}

// Ground: contract — reflection refusal is not an observed application RPC or a successful schema check.
func TestExpectedStatusesAuthPreflight(t *testing.T) {
	for _, body := range []any{nil, map[string]any{"id": "x"}} {
		cfg, calls := loadOf(config.Call{Method: "wallet.v1.Wallet/One", Data: body, ExpectedStatuses: []string{"UNAUTHENTICATED"}})
		if body == nil {
			cfg.App.Metadata = map[string]string{"authorization": "fixture"}
		}
		resolver := &fakeResolver{err: status.Error(codes.Unauthenticated, "nonpublic-message")}
		unchecked, err := AttachData(t.Context(), resolver, cfg, calls)
		if body != nil {
			if err == nil || strings.Contains(err.Error(), "nonpublic-message") {
				t.Errorf("missing required schema: %v", err)
			}
			continue
		}
		if err != nil || len(unchecked) != 1 {
			t.Fatalf("bare call: %v, unchecked %v", err, unchecked)
		}
		if strings.Contains(unchecked[0].Err.Error(), "nonpublic-message") {
			t.Fatal("untrusted status message escaped into diagnostic")
		}
	}
}

// Ground: contract — a known server stream cannot silently fall back to an unchecked unary call.
func TestExpectedStatusesRejectKnownStreamingMethod(t *testing.T) {
	cfg, calls := loadOf(config.Call{Method: "wallet.v1.Wallet/Watch", ExpectedStatuses: []string{"OK"}})
	_, err := AttachData(t.Context(), &fakeResolver{err: descriptor.ErrStreamingUnsupported}, cfg, calls)
	if err == nil || !strings.Contains(err.Error(), "expected_statuses") {
		t.Fatalf("expected early refusal of non-unary method: %v", err)
	}
}
