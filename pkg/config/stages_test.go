package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

const stagesHead = "app:\n  target: {ip: 127.0.0.1, port: 50051}\n  tls: false\n"

func stagesConfig(extraApp, extraLoad, call string) string {
	return stagesHead + extraApp + "load:\n" + extraLoad + "  calls:\n    - method: wallet.v1.WalletService/GetBalance\n" + call
}

const goodStages = "      stages:\n        - {duration: 2s, from: 10, to: 10}\n        - {duration: 1s, from: 50, to: 0}\n"

// Ground: contract — the profile is read as written.
func TestParse_Stages(t *testing.T) {
	cfg, err := config.Parse([]byte(stagesConfig("", "", goodStages)))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	stages := cfg.Load.Calls[0].Stages
	if stages == nil || len(*stages) != 2 || *(*stages)[1].From != 50 || *(*stages)[1].To != 0 {
		t.Fatalf("stages = %+v", stages)
	}
}

// Ground: boundary — every refusal names the call and the field or stage.
func TestParse_StagesRefused(t *testing.T) {
	one := func(s string) string { return "      stages:\n        - " + s + "\n" }
	for _, tc := range []struct{ name, app, load, call, want string }{
		{"empty list", "", "", "      stages: []\n", "stages"},
		{"null", "", "", "      stages:\n", "stages"},
		{"null beside rps", "", "", "      rps: 1\n      duration: 1s\n      stages: ~\n", "stages"},
		{"no duration", "", "", one("{from: 1, to: 1}"), "stages[0].duration"},
		{"no from", "", "", one("{duration: 1s, to: 1}"), "stages[0].from"},
		{"no to", "", "", one("{duration: 1s, from: 1}"), "stages[0].to"},
		{"null stage", "", "", one("~"), "stages[0]"},
		{"unknown key", "", "", one("{duration: 1s, from: 1, to: 1, hold: 1s}"), "hold"},
		{"fraction", "", "", one("{duration: 1s, from: 1.5, to: 1}"), "whole number"},
		{"negative", "", "", one("{duration: 1s, from: -1, to: 1}"), "stages[0].from"},
		{"two zeros", "", "", one("{duration: 1s, from: 0, to: 0}"), "stages[0]"},
		{"zero duration", "", "", one("{duration: 0s, from: 1, to: 1}"), "stages[0].duration"},
		{"duration overflow", "", "", "      stages:\n        - {duration: 2000000h, from: 1, to: 1}\n        - {duration: 2000000h, from: 1, to: 1}\n", "stages[1]"},
		{"tick overflow", "", "", one("{duration: 2000000h, from: 9000000000000, to: 9000000000000}"), "stages[0]"},
		{"rps", "", "", "      rps: 1\n" + goodStages, "rps"},
		{"rps zero", "", "", "      rps: 0\n" + goodStages, "rps"},
		{"duration", "", "", "      duration: 1s\n" + goodStages, "duration"},
		{"breakpoint", "", "  breakpoint: {from: 100, to: 200, factor: 2, settle: 1s, hold: 5s}\n", goodStages, "stages"},
		{"ramp", "", "  ramp: 1s\n", goodStages, "load.ramp"},
		{"warmup covers stages", "", "  warmup: 3s\n", goodStages, "warmup must be shorter"},
		{"real", "  mode: real\n", "  stop_on_errors: 5%\n", goodStages, "real"},
		{"stages on step", "", "", "      scenario: s\n      steps:\n        - method: wallet.v1.WalletService/GetBalance\n          stages: [{duration: 1s, from: 1, to: 1}]\n" + goodStages, "stages"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(stagesConfig(tc.app, tc.load, tc.call)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one naming %q", err, tc.want)
			}
			if tc.name == "two zeros" && (!errors.Is(err, config.ErrStages) || !strings.Contains(err.Error(), "GetBalance")) {
				t.Fatalf("err = %v, want ErrStages naming the call", err)
			}
		})
	}
}

// Ground: boundary — a staged call has no rps: the pass checks count the plan,
// and the number of stages has a limit, each one holding two histograms.
func TestParse_StagesPassAndLimit(t *testing.T) {
	pass := "      pass: {p999: 500ms, errors: 1%}\n"
	long := "      stages:\n        - {duration: 100s, from: 10, to: 10}\n        - {duration: 100s, from: 0, to: 0}\n"
	long = strings.Replace(long, "from: 0, to: 0", "from: 0, to: 2", 1)
	if _, err := config.Parse([]byte(stagesConfig("", "", long+pass))); err != nil {
		t.Errorf("1100 planned calls with a p999 limit: %v", err)
	}
	if _, err := config.Parse([]byte(stagesConfig("", "", goodStages+pass))); err == nil || !strings.Contains(err.Error(), "pass.p999") {
		t.Errorf("70 planned calls with a p999 limit: err = %v, want one naming pass.p999", err)
	}

	many := func(n int) string {
		return "      stages:\n" + strings.Repeat("        - {duration: 1s, from: 1, to: 1}\n", n)
	}
	if _, err := config.Parse([]byte(stagesConfig("", "", many(100)))); err != nil {
		t.Errorf("100 stages: %v", err)
	}
	if _, err := config.Parse([]byte(stagesConfig("", "", many(101)))); !errors.Is(err, config.ErrStages) {
		t.Errorf("101 stages: err = %v, want ErrStages", err)
	}
}
