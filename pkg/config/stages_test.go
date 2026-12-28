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
		{"warmup", "", "  warmup: 1s\n", goodStages, "load.warmup"},
		{"real", "  mode: real\n", "  stop_on_errors: 5%\n", goodStages, "real"},
		{"scenario", "", "", "      scenario: s\n      steps:\n        - {method: wallet.v1.WalletService/GetBalance}\n" + goodStages, "scenario"},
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
