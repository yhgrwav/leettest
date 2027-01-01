// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — the additive delay is exact in nanoseconds and absent for old runs.
func TestFlowStartAfterJSONContract(t *testing.T) {
	out := writeJSON(t, jsonRun(engine.Report{Methods: []engine.MethodReport{
		{Method: "a", StartAfter: time.Nanosecond}, {Method: "b"},
	}}))
	rows := field(t, out, "methods").([]any)
	if got := field(t, rows[0], "start_after_ns"); got != float64(1) {
		t.Errorf("delay = %v, want 1 ns", got)
	}
	if _, ok := rows[1].(map[string]any)["start_after_ns"]; ok {
		t.Error("zero delay must be omitted")
	}
}

// Ground: contract — start_after_ns is new output-only metadata, not a
// compare input. Schema-v1 comparison previously ignored any value of this
// key. Keep known numeric fields strict for ordinary and breakpoint reports.
func TestFlowStartAfterCompareIgnoresForeignValues(t *testing.T) {
	for _, mode := range []string{ModeRun, ModeBreakpoint} {
		for _, value := range []string{"1", "0", "-1", "null", "true", "\"future\"", "{}", "[]", "1.5", "9223372036854775808"} {
			t.Run(mode+value, func(t *testing.T) {
				method := "\"methods\":[{\"method\":\"a.B/C\",\"sent\":1,\"start_after_ns\":" + value + "}]"
				raw := "{\"schema_version\":1,\"mode\":\"" + mode + "\"," + method + "}"
				if mode == ModeBreakpoint {
					raw = "{\"schema_version\":1,\"mode\":\"" + mode + "\",\"breakpoint\":{\"runs\":[{\"report\":{" + method + "}}]}}"
				}
				path := filepath.Join(t.TempDir(), "report.json")
				if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := ReadReport(path); err != nil {
					t.Fatalf("unrelated field: %v", err)
				}
				raw = strings.Replace(raw, "\"sent\":1", "\"sent\":{}", 1)
				if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := ReadReport(path); err == nil {
					t.Fatal("mistyped existing sent field accepted")
				}
			})
		}
	}
}
