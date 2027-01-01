// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package cli

import (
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
