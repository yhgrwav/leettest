// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package config

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// Ground: contract — recovery rejects a nonzero global ramp or warm-up.
func TestEditorSchema_RecoveryExcludesNonzeroGlobalDurations(t *testing.T) {
	raw, err := os.ReadFile("../../config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type rule struct {
		If struct {
			Required []string `json:"required"`
		} `json:"if"`
		Then struct {
			Properties map[string]struct {
				Not struct {
					Pattern string `json:"pattern"`
				} `json:"not"`
			} `json:"properties"`
		} `json:"then"`
	}
	var schema struct {
		Defs map[string]struct {
			AllOf []rule `json:"allOf"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ramp", "warmup"} {
		var pattern string
		for _, r := range schema.Defs["Load"].AllOf {
			if slices.Contains(r.If.Required, "recovery") {
				if _, ok := r.Then.Properties["calls"]; !ok {
					t.Error("recovery rule must retain call constraints")
				}
				pattern = r.Then.Properties[key].Not.Pattern
				if pattern != "" {
					break
				}
			}
		}
		if pattern == "" {
			t.Errorf("recovery rule lacks a zero-only pattern for %s", key)
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, duration := range []string{"0", "0s", "-0s", "+0ms", "0ms0us", ".9ns", "0.0001us", ".9ns.9ns", "1s", "-1s", "1ms"} {
			const base = "app:\n  target: {ip: localhost, port: 1}\n  tls: false\nload:\n  recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}\n  calls:\n    - method: sample.Service/Call\n      stages: [{from: 200, to: 200, duration: 30s}, {from: 500, to: 500, duration: 10s}, {from: 200, to: 200, duration: 40s}]\n"
			_, err := Parse([]byte(base + "  " + key + ": " + strconv.Quote(duration) + "\n"))
			if got, want := !re.MatchString(duration), err == nil; got != want {
				t.Errorf("%s=%q: schema accepts %v, parser accepts %v (%v)", key, duration, got, want, err)
			}
		}
	}
}
