package breakpoint

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

func TestAuditB2_NoResponsesDoNotProveRecovery(t *testing.T) {
	withBaseline := &search{baseline: 20 * time.Millisecond}
	if withBaseline.recovery(engine.Report{}) != recoveryUndecided {
		t.Error("single-method probe with no responses was marked recovered")
	}

	scenario := &search{rowBase: map[int]time.Duration{1: 20 * time.Millisecond}}
	emptyProbe := engine.Report{Scenarios: []engine.ScenarioReport{{Name: "target"}}}
	if scenario.recovery(emptyProbe) != recoveryUndecided {
		t.Error("scenario probe with no responses was marked recovered")
	}
}

func TestAuditB2_SearchLeavesRecoveryUndeterminedWithoutLatency(t *testing.T) {
	broken := false
	target := func(rps int) engine.Report {
		if broken && rps == plan.From {
			return engine.Report{Sent: rps * 10, Methods: []engine.MethodReport{{Method: "a.B/C", Sent: rps * 10}}}
		}
		if rps > 170 {
			broken = true
		}
		return capacity(170)(rps)
	}
	var asked []int
	result, err := Search(t.Context(), plan, fake(target, &asked))
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != BrokeBetween || result.Cause != CauseErrors {
		t.Errorf("outcome %v, cause %v; want the original break by errors", result.Outcome, result.Cause)
	}
	if !slices.ContainsFunc(result.Notes, func(note string) bool {
		return strings.Contains(note, "recovery could not be determined")
	}) {
		t.Errorf("notes %q do not explain why recovery is unknown", result.Notes)
	}

	probes := 0
	for _, step := range result.Steps {
		if step.Kind == Probe {
			probes++
			if step.Recovered || !step.RecoveryUndecided {
				t.Errorf("empty probe did not report undetermined recovery; asked %v", asked)
			}
		}
		if step.Kind == Repeat {
			t.Errorf("knee repeated without evidence of recovery; asked %v", asked)
		}
	}
	if probes != MaxProbes {
		t.Errorf("ran %d probes; want %d", probes, MaxProbes)
	}
}

func TestSearch_AnEmptyProbeCanBeFollowedByRecovery(t *testing.T) {
	broken := false
	var asked []int
	probes := 0
	target := func(rps int) engine.Report {
		if broken && rps == plan.From {
			probes++
			if probes == 1 {
				return engine.Report{Sent: rps * 10, Methods: []engine.MethodReport{{Method: "a.B/C", Sent: rps * 10}}}
			}
		}
		if rps > 170 {
			broken = true
		}
		return capacity(170)(rps)
	}

	result, err := Search(t.Context(), plan, fake(target, &asked))
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{100, 125, 156, 195, 100, 100, 195}; !slices.Equal(asked, want) {
		t.Errorf("ran %v; want %v", asked, want)
	}
	if len(result.Notes) != 0 || result.Cause != CauseErrors {
		t.Errorf("cause %v, notes %q; want the original error break and no recovery warning", result.Cause, result.Notes)
	}
}
