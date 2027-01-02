package measure

import (
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

// Ground: contract — counts alone cannot distinguish a ramp from the same
// requests sent in a burst. Observe the handler's clock, not the timestamp
// the generator attached to a request. The in-memory transport and virtual
// clock exclude host timer jitter; this does not measure real network timing.
func TestProfile_StandObservesRampAndStageTiming(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := stand.Start(nil)
		defer target.Stop()
		sender := grpcsender.New(grpcsender.Options{Target: target.Target(), DialOptions: []grpc.DialOption{target.DialOption()}})
		if err := sender.Connect(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sender.Close() }()

		stages := []engine.Stage{
			{StartRPS: 0, TargetRPS: 8, Duration: time.Second},
			{StartRPS: 8, TargetRPS: 0, Duration: time.Second},
			{StartRPS: 4, TargetRPS: 4, Duration: time.Second / 2},
		}
		calls := []engine.Call{{Method: target.Method(), Timeout: time.Second, Stages: stages, Profile: true}}
		run, err := engine.New(engine.Options{
			Calls: calls, Sender: sender, MaxInFlight: engine.InFlightNeed(calls),
			ClockStep: time.Millisecond, // timer waits, not a spin on the virtual clock
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := run.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		// In the first second, 4*t² reaches 0, 1, 2, 3. In the next
		// second, 8*t - 4*t² reaches those same counts. Each stage owns
		// its opening tick; the final hold emits at 0 and 250 ms.
		wantUS := []int{0, 500000, 707107, 866025, 1000000, 1133975, 1292893, 1500000, 2000000, 2250000}
		got := target.Arrivals()
		if len(got) != len(wantUS) {
			t.Fatalf("stand saw %d arrivals, want %d", len(got), len(wantUS))
		}
		start := run.Report().StartedAt
		for i, at := range got {
			gotOffset, want := at.Sub(start), time.Duration(wantUS[i])*time.Microsecond
			if (gotOffset - want).Abs() > time.Microsecond {
				t.Errorf("arrival %d at %v, want %v (rounded to a microsecond)", i, gotOffset, want)
			}
		}
	})
}
