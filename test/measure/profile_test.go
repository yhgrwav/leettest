package measure

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

func runProfile(t *testing.T, target *stand.Stand, stages []engine.Stage, timeout, stopAfter time.Duration) engine.Report {
	t.Helper()

	sender := grpcsender.New(grpcsender.Options{Target: target.Target(), DialOptions: []grpc.DialOption{target.DialOption()}})
	if err := sender.Connect(t.Context()); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = sender.Close() })

	eng, err := engine.New(engine.Options{
		Calls:       []engine.Call{{Method: target.Method(), Timeout: timeout, Stages: stages, Profile: true}},
		Sender:      sender,
		MaxInFlight: 200,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), ceiling)
	defer cancel()
	if stopAfter > 0 {
		timer := time.AfterFunc(stopAfter, eng.Stop)
		t.Cleanup(func() { timer.Stop() })
	}
	if err := eng.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}

	return eng.Report()
}

// The plan by hand: 1s at 20, 1s at 40, 1s falling 40 to 10: 20+40+25 = 85.
// Every answer takes 300ms, so the last of each stage lands after its end.
func TestProfile_EveryStageIsWhatTheStandGot(t *testing.T) {
	target := stand.Start(stand.FailEvery(4, codes.Unavailable, 300*time.Millisecond))
	t.Cleanup(target.Stop)

	report := runProfile(t, target, []engine.Stage{
		{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
		{StartRPS: 40, TargetRPS: 40, Duration: time.Second},
		{StartRPS: 40, TargetRPS: 10, Duration: time.Second},
	}, 2*time.Second, 0)
	checkNoSenderDefects(t, report)

	if len(report.Profiles) != 1 {
		t.Fatalf("profiles = %+v, want one", report.Profiles)
	}
	got := len(target.Arrivals())
	if got != 85 || report.Sent != 85 {
		t.Fatalf("stand got %d, sent %d, the plan is 85", got, report.Sent)
	}

	var sent, failed int
	for i, stage := range report.Profiles[0].Stages {
		want := []int{20, 40, 25}[i]
		if stage.Planned != want || stage.Sent != want || stage.State != engine.StageComplete {
			t.Errorf("stage %d = %+v, want %d planned and sent, complete", stage.Index, stage, want)
		}
		sent, failed = sent+stage.Sent, failed+stage.Failed
	}
	if sent != report.Sent || failed != report.Failed || failed != got/4 {
		t.Errorf("stages: sent %d failed %d; totals %d %d; the stand failed %d", sent, failed, report.Sent, report.Failed, got/4)
	}
}

// Stopped in the second stage: the first is complete, the third sent nothing.
func TestProfile_StopLeavesLaterStagesPending(t *testing.T) {
	target := stand.Start(stand.Constant(10 * time.Millisecond))
	t.Cleanup(target.Stop)

	report := runProfile(t, target, []engine.Stage{
		{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
		{StartRPS: 20, TargetRPS: 20, Duration: 2 * time.Second},
		{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
	}, time.Second, 2*time.Second)

	if len(report.Profiles) != 1 {
		t.Fatalf("profiles = %+v, want one", report.Profiles)
	}
	st := report.Profiles[0].Stages
	if st[0].State != engine.StageComplete || st[1].State != engine.StagePartial || st[2].State != engine.StagePending {
		t.Errorf("states = %s %s %s", st[0].State, st[1].State, st[2].State)
	}
	if st[0].Sent+st[1].Sent != len(target.Arrivals()) || st[2].Sent != 0 || st[2].Planned != 20 || st[2].P95.Defined {
		t.Errorf("stages = %+v, the stand got %d", st, len(target.Arrivals()))
	}
}

// Saturation: one stream, so most calls die waiting for it. What did not go
// out is planned minus sent in its stage, and none of it counts as sent.
func TestProfile_UnsentIsPlannedMinusSent(t *testing.T) {
	target := stand.StartWith(stand.Constant(200*time.Millisecond), grpc.MaxConcurrentStreams(1))
	t.Cleanup(target.Stop)

	report := runProfile(t, target, []engine.Stage{
		{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
		{StartRPS: 40, TargetRPS: 40, Duration: time.Second},
	}, 300*time.Millisecond, 0)

	if len(report.Profiles) != 1 || report.NotSent == 0 {
		t.Fatalf("profiles = %+v, not sent %d: the stand did not saturate", report.Profiles, report.NotSent)
	}
	st := report.Profiles[0].Stages
	unsent := st[0].Planned - st[0].Sent + st[1].Planned - st[1].Sent
	if unsent != report.NotSent || st[0].Sent+st[1].Sent != report.Sent || report.Sent+report.NotSent != 60 {
		t.Errorf("stages = %+v; sent %d, not sent %d, planned 60", st, report.Sent, report.NotSent)
	}
}
