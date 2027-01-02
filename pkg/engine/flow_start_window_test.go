// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package engine

import (
	"testing"
	"time"
)

// Ground: contract — a delayed part's rate uses only its active measured window.
func TestFlowStartAfterMethodWindow(t *testing.T) {
	stages := []Stage{{Duration: 20 * time.Second}, {StartRPS: 10, TargetRPS: 10, Duration: 30 * time.Second}}
	for _, tc := range []struct{ warmup, common, want time.Duration }{
		{0, 10 * time.Second, 0},
		{0, 25 * time.Second, 5 * time.Second},
		{0, 60 * time.Second, 30 * time.Second},
		{10 * time.Second, 15 * time.Second, 5 * time.Second},
		{25 * time.Second, 10 * time.Second, 10 * time.Second},
	} {
		s := Stats{warmup: tc.warmup, methodStages: map[string][]Stage{"a": stages}}
		if got := s.methodWindow("a", tc.common); got != tc.want {
			t.Errorf("warmup %s, common %s: window %s, want %s", tc.warmup, tc.common, got, tc.want)
		}
	}
}
