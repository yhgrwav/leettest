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

package measure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	hdrhistogram "github.com/HdrHistogram/hdrhistogram-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/clock"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

const (
	recoveryLiveLimit  = 19_000
	recoveryLiveWindow = 10 * time.Second
	recoveryLiveMethod = "/grpc.health.v1.Health/Check"
	recoveryLiveID     = "x-leettest-fixture-id"
)

type liveRecoveryProfile struct {
	name                        string
	noisy, unrecovered, partial bool
	status, reason, text        string
	confirmationUS              int64
}

// The fixture independently chooses behavior by arrival ordinal, never by
// the generator's counters, timestamps, reported latency or expected result.
func (p liveRecoveryProfile) choice(ordinal int) (time.Duration, codes.Code) {
	delay, code := 20*time.Millisecond, codes.OK

	if ordinal > 6000 && (ordinal <= 15000 || p.unrecovered) {
		delay = 80 * time.Millisecond
	}

	if p.noisy {
		delay += time.Duration(ordinal%3-1) * time.Millisecond
		// 500 genuine server errors, away from the stage edges so small
		// arrival reorder does not contaminate the baseline or post windows.
		if ordinal > 6500 && ordinal <= 10500 && ordinal%8 == 0 {
			code = codes.Internal
		}
	}

	return delay, code
}

type liveRecoveryArrival struct {
	id, ordinal       int
	arrived           time.Time
	delay, actualHold time.Duration
	code              codes.Code
	completed         bool
}

type liveRecoveryJournal struct {
	grpc_health_v1.UnimplementedHealthServer
	mu              sync.Mutex
	profile         liveRecoveryProfile
	entries         []liveRecoveryArrival
	count, rejected int
	stop            func()
}

func (j *liveRecoveryJournal) Check(ctx context.Context, _ *grpc_health_v1.HealthCheckRequest) (*grpc_health_v1.HealthCheckResponse, error) {
	arrived := time.Now()
	md, _ := metadata.FromIncomingContext(ctx)
	ids := md.Get(recoveryLiveID)
	id := 0
	if len(ids) == 1 {
		id, _ = strconv.Atoi(ids[0])
	}
	j.mu.Lock()
	if j.count >= len(j.entries) || id < 1 || id > recoveryLiveLimit {
		j.rejected++
		j.mu.Unlock()

		return nil, status.Error(codes.ResourceExhausted, "fixture budget or identity invalid")
	}
	at := j.count
	j.count++
	ordinal := at + 1
	delay, code := j.profile.choice(ordinal)
	j.entries[at] = liveRecoveryArrival{id: id, ordinal: ordinal, arrived: arrived, delay: delay, code: code}
	stop := j.stop
	j.mu.Unlock()

	if j.profile.partial && ordinal == 14000 && stop != nil {
		stop()
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		j.mu.Lock()
		j.entries[at].actualHold, j.entries[at].completed = time.Since(arrived), true
		j.mu.Unlock()
		if code != codes.OK {
			return nil, status.Error(code, "controlled fixture failure")
		}

		return &grpc_health_v1.HealthCheckResponse{Status: grpc_health_v1.HealthCheckResponse_SERVING}, nil
	case <-ctx.Done():
		j.mu.Lock()
		j.entries[at].actualHold = time.Since(arrived)
		j.mu.Unlock()

		return nil, status.FromContextError(ctx.Err()).Err()
	}
}

type liveRecoveryClient struct {
	id                    int
	scheduled, sent, done time.Time
	category              engine.Category
	notSent, fatal        bool
}

// This wrapper records exact public Sender outcomes and planned ticks, and
// passes only a small synthetic integer over loopback to join arrival rows.
// No caller-provided metadata, body or error text is retained.
type liveRecoverySender struct {
	*grpcsender.Sender
	count   atomic.Int64
	entries []liveRecoveryClient
}

func (s *liveRecoverySender) Send(ctx context.Context, req engine.Request) (engine.Outcome, error) {
	n := s.count.Add(1)
	if n > int64(len(s.entries)) {
		return engine.Outcome{}, fmt.Errorf("fixture client exceeded %d calls", len(s.entries))
	}
	id := int(n)
	ctx = metadata.AppendToOutgoingContext(ctx, recoveryLiveID, strconv.Itoa(id))
	out, err := s.Sender.Send(ctx, req)
	s.entries[id-1] = liveRecoveryClient{id: id, scheduled: req.ScheduledAt, sent: out.SentAt, done: out.DoneAt, category: out.Category, notSent: out.NotSent, fatal: err != nil}

	return out, err
}

type liveRecoveryEvidence struct {
	Profile, GoVersion, RunError                                                   string
	StartedAt                                                                      time.Time
	Before, After, Planned, SendingEnded, Duration                                 time.Duration
	Scheduled, Sent, Failed, NotSent, Aborted, ClientCount, ArrivalCount, Rejected int
	Incomplete, GeneratorLimited, ClockUnreliable                                  bool
	Recovery                                                                       *engine.RecoveryEvidence
	// Cross-checks use integer offsets, raw timestamps, and ordinal arrival
	// volumes, independent from the product's aggregation.
	CumulativeArrivals [8]int
}

func liveRecoveryOffset(t, origin time.Time) string {
	if t.IsZero() || origin.IsZero() {
		return ""
	}

	return strconv.FormatInt(t.Sub(origin).Nanoseconds(), 10)
}

func liveRecoverySave(t *testing.T, dir string, journal *liveRecoveryJournal, sender *liveRecoverySender, ev liveRecoveryEvidence, reportJSON, reportText []byte) {
	t.Helper()
	ev.ClientCount = int(sender.count.Load())
	journal.mu.Lock()
	defer journal.mu.Unlock()
	ev.ArrivalCount, ev.Rejected = journal.count, journal.rejected
	raw, err := json.MarshalIndent(ev, "", "  ")
	if err != nil {
		t.Error(err)

		return
	}
	if err := os.WriteFile(filepath.Join(dir, "evidence.json"), raw, 0o600); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), reportJSON, 0o600); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.txt"), reportText, 0o600); err != nil {
		t.Error(err)
	}
	if err := onsetCSV(filepath.Join(dir, "arrivals.csv"), []string{"ordinal", "id", "arrival_ns", "hold_selected_ns", "hold_actual_ns", "selected_code", "completed"}, journal.count, func(i int) []string {
		a := &journal.entries[i]

		return []string{strconv.Itoa(a.ordinal), strconv.Itoa(a.id), liveRecoveryOffset(a.arrived, ev.StartedAt), strconv.FormatInt(a.delay.Nanoseconds(), 10), strconv.FormatInt(a.actualHold.Nanoseconds(), 10), a.code.String(), strconv.FormatBool(a.completed)}
	}); err != nil {
		t.Error(err)
	}
	if err := onsetCSV(filepath.Join(dir, "client.csv"), []string{"id", "scheduled_ns", "sent_ns", "done_ns", "category", "not_sent", "fatal"}, min(ev.ClientCount, len(sender.entries)), func(i int) []string {
		c := &sender.entries[i]

		return []string{strconv.Itoa(c.id), liveRecoveryOffset(c.scheduled, ev.StartedAt), liveRecoveryOffset(c.sent, ev.StartedAt), liveRecoveryOffset(c.done, ev.StartedAt), c.category.Name(), strconv.FormatBool(c.notSent), strconv.FormatBool(c.fatal)}
	}); err != nil {
		t.Error(err)
	}
}

// Integer fixture geometry, independent of engine.Stage.Ticks and the
// recovery ledger. The two fixed rates divide one second exactly.
func liveRecoveryTick(at time.Duration) (int, bool) {
	switch {
	case at < 0:
		return 0, false
	case at < 30*time.Second:
		return int(at / (5 * time.Millisecond)), at%(5*time.Millisecond) == 0
	case at < 40*time.Second:
		x := at - 30*time.Second

		return 6000 + int(x/(2*time.Millisecond)), x%(2*time.Millisecond) == 0
	case at < 80*time.Second:
		x := at - 40*time.Second

		return 11000 + int(x/(5*time.Millisecond)), x%(5*time.Millisecond) == 0
	default:
		return 0, false
	}
}

type liveRecoveryTrace struct {
	samples       [8][]time.Duration
	count, failed [8]int
	spikeFailed   int
}

// Match exact per-call evidence, independently reconstruct the half-open tick
// membership and check arrivals against the plan at ten-second boundaries.
func liveRecoveryCheckTrace(j *liveRecoveryJournal, s *liveRecoverySender, r engine.Report, ev *liveRecoveryEvidence) (liveRecoveryTrace, error) {
	var trace liveRecoveryTrace
	n := int(s.count.Load())
	if j.rejected != 0 || j.count != n || n > recoveryLiveLimit || n != r.Sent || r.NotSent != 0 || r.Aborted != 0 || r.Scheduled != recoveryLiveLimit {
		return trace, fmt.Errorf("fixture counts: arrived %d, client %d, rejected %d, sent %d, unsent %d, scheduled %d, aborted %d", j.count, n, j.rejected, r.Sent, r.NotSent, r.Scheduled, r.Aborted)
	}
	if !j.profile.partial && n != recoveryLiveLimit || j.profile.partial && (n < 14000 || n >= 14200) {
		return trace, fmt.Errorf("unexpected bounded count %d (partial %v)", n, j.profile.partial)
	}

	ids, ticks := make([]bool, n), make([]bool, recoveryLiveLimit)
	for i, a := range j.entries[:n] {
		if a.id < 1 || a.id > n || ids[a.id-1] || a.ordinal != i+1 {
			return trace, fmt.Errorf("duplicate, invalid or missing arrival identity at ordinal %d", i+1)
		}
		ids[a.id-1] = true
		c := &s.entries[a.id-1]
		wantDelay, wantCode := j.profile.choice(i + 1)
		wantCategory := engine.CategorySuccess
		if wantCode == codes.Internal {
			wantCategory = engine.CategoryServerFault
		}
		if c.id != a.id || c.fatal || c.notSent || c.category != wantCategory || a.code != wantCode || !a.completed || a.delay != wantDelay ||
			a.actualHold < wantDelay || c.sent.IsZero() || c.done.IsZero() || c.sent.Before(c.scheduled) || c.done.Before(c.sent) ||
			a.arrived.Before(c.scheduled) || c.done.Before(a.arrived.Add(a.actualHold)) {
			return trace, fmt.Errorf("mismatched or uncompleted client/arrival %d", i+1)
		}
		at := c.scheduled.Sub(r.StartedAt)
		tick, ok := liveRecoveryTick(at)
		if !ok || tick >= n || ticks[tick] {
			return trace, fmt.Errorf("scheduled tick absent, repeated or outside the prefix: %v", at)
		}
		ticks[tick] = true
		w := int(at / recoveryLiveWindow)
		trace.count[w]++
		if c.category != engine.CategorySuccess {
			trace.failed[w]++
			if w == 3 {
				trace.spikeFailed++
			}
		} else {
			trace.samples[w] = append(trace.samples[w], c.done.Sub(c.scheduled))
		}
		offset := a.arrived.Sub(r.StartedAt)
		if offset < 0 || offset > 81*time.Second {
			return trace, fmt.Errorf("arrival %d outside fixture schedule: %v", i+1, offset)
		}
		for k := range ev.CumulativeArrivals {
			if offset < time.Duration(k+1)*recoveryLiveWindow {
				ev.CumulativeArrivals[k]++
			}
		}
	}

	// Expected boundary counts follow only from the fixed fixture. A
	// one-second arrival tolerance allows small transport/scheduling jitter,
	// but not arrival bursts concentrated at the wrong stage.
	cumulative := [8]int{2000, 4000, 6000, 11000, 13000, 15000, 17000, 19000}
	for i, want := range cumulative {
		want = min(want, n)
		tolerance := 200
		if i == 2 || i == 3 {
			tolerance = 500
		}
		got := ev.CumulativeArrivals[i]
		if got < want-tolerance || got > want+tolerance {
			return trace, fmt.Errorf("at %ds: %d arrivals, want %d ± %d", 10*(i+1), got, want, tolerance)
		}
	}
	for i, present := range ticks[:n] {
		if !present {
			return trace, fmt.Errorf("missing planned tick %d", i)
		}
	}
	wantFailures := 0
	if j.profile.noisy {
		wantFailures = 500
	}
	if trace.spikeFailed != wantFailures || r.Failed != wantFailures {
		return trace, fmt.Errorf("controlled spike errors: %d on wire, %d reported, want %d", trace.spikeFailed, r.Failed, wantFailures)
	}

	return trace, nil
}

// Independent exact integer nearest rank from the raw values, followed by
// the HDR library's bucket geometry at that one value (not the product's
// percentile implementation). Check both edges, not just approximate p99.
func liveRecoveryQuantile(values []time.Duration, percent int) (metrics.Quantile, error) {
	if len(values) == 0 {
		return metrics.Quantile{}, nil
	}
	slices.Sort(values)
	rank := (percent*len(values) + 99) / 100
	value := values[rank-1]
	h := hdrhistogram.New(1, int64(time.Hour), 3)
	if err := h.RecordValue(value.Nanoseconds()); err != nil {
		return metrics.Quantile{}, err
	}
	for _, bar := range h.Distribution() {
		if bar.Count == 1 {
			return metrics.Quantile{Defined: true, Exact: true, Low: time.Duration(bar.From), Value: time.Duration(bar.To)}, nil
		}
	}

	return metrics.Quantile{}, fmt.Errorf("single raw rank did not map to one HDR bucket")
}

func liveRecoveryCheckBucket(values []time.Duration, p int, got metrics.Quantile) error {
	want, err := liveRecoveryQuantile(values, p)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("p%d got %+v, want %+v (%d raw values)", p, got, want, len(values))
	}

	return nil
}

// Decode the actual user-facing output, independently, because saved report
// readers deliberately ignore optional recovery data. Bounds are exact ns.
type liveRecoveryJSON struct {
	Recovery *struct {
		CallIndex        int                      `json:"call_index"`
		Method           string                   `json:"method"`
		SpikeStage       int                      `json:"spike_stage"`
		WindowUS         int64                    `json:"window_us"`
		TolerancePercent string                   `json:"tolerance_percent"`
		BaselineSamples  int                      `json:"baseline_samples"`
		BaselineLow      *int64                   `json:"baseline_p99_low_ns"`
		BaselineHigh     *int64                   `json:"baseline_p99_high_ns"`
		SpikePlanned     int                      `json:"spike_planned"`
		SpikeSent        int                      `json:"spike_sent"`
		SpikeFailed      int                      `json:"spike_failed"`
		PostTailNS       int64                    `json:"post_tail_ns"`
		Status           string                   `json:"status"`
		Reason           string                   `json:"reason"`
		ConfirmationUS   *int64                   `json:"confirmation_us"`
		Windows          []liveRecoveryJSONWindow `json:"windows"`
	} `json:"recovery"`
}

type liveRecoveryJSONWindow struct {
	Phase    string  `json:"phase"`
	Index    int     `json:"index"`
	StartNS  int64   `json:"start_ns"`
	WidthNS  int64   `json:"width_ns"`
	Planned  int     `json:"planned"`
	Sent     int     `json:"sent"`
	Failed   int     `json:"failed"`
	Samples  int     `json:"samples"`
	Low      *int64  `json:"p99_low_ns"`
	High     *int64  `json:"p99_high_ns"`
	Quality  string  `json:"quality"`
	Relation *string `json:"relation"`
}

func liveRecoveryCheckAnalysis(p liveRecoveryProfile, run cli.RunReport, trace liveRecoveryTrace, data []byte) error {
	e := run.Recovery
	if e == nil || !e.Terminal || e.Fatal || e.PlanDone == p.partial || run.Incomplete != p.partial ||
		e.Method != recoveryLiveMethod || e.SpikeStart != 30*time.Second || e.SpikeEnd != 40*time.Second || e.PostEnd != 80*time.Second ||
		e.SpikePlanned != 5000 || e.SpikeSeen != 5000 || e.SpikeSent != 5000 || e.SpikeFailed != trace.spikeFailed || e.SpikeInvalid != 0 || e.PostTail != 0 ||
		e.BaselineSamples != 6000 || len(e.Windows) != 7 || run.Planned != 80*time.Second {
		return fmt.Errorf("missing or inconsistent terminal recovery geometry")
	}
	if p.partial && (run.SendingEnded < 54*time.Second || run.SendingEnded >= 56*time.Second) {
		return fmt.Errorf("graceful stop is outside its expected second post window: %v", run.SendingEnded)
	}

	var doc liveRecoveryJSON
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	a := doc.Recovery
	if a == nil || a.CallIndex != 1 || a.Method != recoveryLiveMethod || a.SpikeStage != 2 || a.WindowUS != recoveryLiveWindow.Microseconds() ||
		a.TolerancePercent != "25%" || a.BaselineSamples != 6000 || a.SpikePlanned != 5000 || a.SpikeSent != 5000 ||
		a.SpikeFailed != trace.spikeFailed || a.PostTailNS != 0 || len(a.Windows) != 7 || a.Status != p.status || a.Reason != p.reason {
		return fmt.Errorf("unexpected JSON recovery block: %+v", a)
	}
	if p.confirmationUS == 0 && a.ConfirmationUS != nil || p.confirmationUS != 0 && (a.ConfirmationUS == nil || *a.ConfirmationUS != p.confirmationUS) {
		return fmt.Errorf("unexpected recovery confirmation")
	}

	baseline := make([]time.Duration, 0, 6000)
	for i := 0; i < 3; i++ {
		baseline = append(baseline, trace.samples[i]...)
	}
	if err := liveRecoveryCheckBucket(baseline, 50, e.BaselineP50); err != nil {
		return err
	}
	if err := liveRecoveryCheckBucket(baseline, 99, e.BaselineP99); err != nil {
		return err
	}
	step := max(run.ClockStepBefore, run.ClockStepAfter)
	baseLow, baseHigh := (e.BaselineP99.Low - step).Nanoseconds(), (e.BaselineP99.Value + step).Nanoseconds()
	if a.BaselineLow == nil || a.BaselineHigh == nil || *a.BaselineLow != baseLow || *a.BaselineHigh != baseHigh {
		return fmt.Errorf("baseline interval is not the independent rank bucket widened by the clock")
	}
	for i := range e.Windows {
		w, printed := &e.Windows[i], &a.Windows[i]
		bucket, phase, index := i, "baseline", i+1
		if i >= 3 {
			bucket, phase, index = i+1, "post", i-2
		}
		if w.Phase != phase || w.Index != index || w.Start != time.Duration(bucket)*recoveryLiveWindow || w.Width != recoveryLiveWindow ||
			w.Planned != 2000 || w.Seen != trace.count[bucket] || w.Sent != trace.count[bucket] || w.Failed != trace.failed[bucket] ||
			w.Samples != len(trace.samples[bucket]) || w.Invalid != 0 ||
			printed.Phase != phase || printed.Index != index || printed.StartNS != w.Start.Nanoseconds() || printed.WidthNS != recoveryLiveWindow.Nanoseconds() ||
			printed.Planned != w.Planned || printed.Sent != w.Sent || printed.Failed != w.Failed || printed.Samples != w.Samples {
			return fmt.Errorf("window %s/%d geometry, counts or JSON diverge from raw trace", phase, index)
		}
		if err := liveRecoveryCheckBucket(trace.samples[bucket], 50, w.P50); err != nil {
			return err
		}
		if err := liveRecoveryCheckBucket(trace.samples[bucket], 99, w.P99); err != nil {
			return err
		}
		if p.partial && bucket >= 5 {
			if printed.Quality != "incomplete" || printed.Low != nil || printed.High != nil || printed.Relation != nil {
				return fmt.Errorf("partial or pending window %d is not excluded", bucket)
			}
			continue
		}

		low, high := (w.P99.Low - step).Nanoseconds(), (w.P99.Value + step).Nanoseconds()
		if printed.Quality != "eligible" || printed.Low == nil || printed.High == nil || *printed.Low != low || *printed.High != high {
			return fmt.Errorf("window %d is not eligible or its widened bucket differs", bucket)
		}
		if phase == "baseline" {
			if printed.Relation != nil {
				return fmt.Errorf("baseline window received a post relation")
			}
			continue
		}

		// 25% tolerance is the exact ratio 5/4. The fixed fixture has
		// sub-second observations, so multiplication is safely bounded.
		relation := "uncertain"
		switch {
		case 4*high <= 5*baseLow:
			relation = "within"
		case 4*low > 5*baseHigh:
			relation = "above"
		}
		expected := "above"
		if !p.unrecovered && bucket >= 6 {
			expected = "within"
		}
		if printed.Relation == nil || *printed.Relation != relation || relation != expected {
			return fmt.Errorf("window %d: measured %s, expected %s", bucket, relation, expected)
		}
	}

	return nil
}

// Ground: signal — real local TCP gRPC calls follow a controlled baseline,
// a spike, then independent delayed recovery/no recovery/early stop. This
// is not ordinary CI and must not run while another measurement is active.
func TestLiveRecoveryProfile(t *testing.T) {
	if os.Getenv("LEETTEST_LIVE_RECOVERY") != "1" || runtime.GOOS != "linux" {
		t.Skip("opt in to the Linux live recovery acceptance test")
	}
	base := os.Getenv("LEETTEST_RECOVERY_EVIDENCE_DIR")
	if !filepath.IsAbs(base) {
		t.Fatal("LEETTEST_RECOVERY_EVIDENCE_DIR must be an absolute existing directory")
	}
	if stat, err := os.Stat(base); err != nil || !stat.IsDir() {
		t.Fatal("LEETTEST_RECOVERY_EVIDENCE_DIR must be an existing directory")
	}
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 0 {
		t.Fatal("LEETTEST_RECOVERY_EVIDENCE_DIR must be fresh and empty")
	}
	profiles := []liveRecoveryProfile{
		{name: "clean", status: "confirmed", reason: "confirmed_within_tolerance", text: "recovery confirmed", confirmationUS: 40_000_000},
		{name: "noisy-spike-errors", noisy: true, status: "confirmed", reason: "confirmed_within_tolerance", text: "recovery confirmed", confirmationUS: 40_000_000},
		{name: "unrecovered", unrecovered: true, status: "not_confirmed", reason: "no_confirmed_pair", text: "recovery not confirmed"},
		{name: "partial", partial: true, status: "insufficient_data", reason: "post_incomplete", text: "insufficient recovery evidence"},
	}
	for _, profile := range profiles {
		// Serial only; stop on first red, never retry or hide bad data.
		if !t.Run(profile.name, func(t *testing.T) { runLiveRecoveryProfile(t, base, profile) }) {
			return
		}
	}
}

func runLiveRecoveryProfile(t *testing.T, base string, profile liveRecoveryProfile) {
	t.Helper()
	dir := filepath.Join(base, profile.name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("create fresh profile folder: %v", err)
	}
	journal := &liveRecoveryJournal{profile: profile, entries: make([]liveRecoveryArrival, recoveryLiveLimit)}
	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := grpc.NewServer(grpc.WaitForHandlers(true))
	grpc_health_v1.RegisterHealthServer(target, journal)
	go func() { _ = target.Serve(lis) }()
	sender := &liveRecoverySender{
		Sender:  grpcsender.New(grpcsender.Options{Target: lis.Addr().String(), DialOptions: []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}}),
		entries: make([]liveRecoveryClient, recoveryLiveLimit),
	}
	ev := liveRecoveryEvidence{Profile: profile.name, GoVersion: runtime.Version()}
	var reportJSON, reportText bytes.Buffer
	t.Cleanup(func() {
		_ = sender.Close()
		target.Stop() // WaitForHandlers joins even canceled handlers before evidence is written.
		_ = lis.Close()
		liveRecoverySave(t, dir, journal, sender, ev, reportJSON.Bytes(), reportText.Bytes())
	})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	if connectErr := sender.Connect(ctx); connectErr != nil {
		ev.RunError = "connect"
		t.Fatal(connectErr)
	}
	calls := []engine.Call{{
		Method: recoveryLiveMethod, Timeout: time.Second, Profile: true,
		Stages: []engine.Stage{
			{StartRPS: 200, TargetRPS: 200, Duration: 30 * time.Second},
			{StartRPS: 500, TargetRPS: 500, Duration: 10 * time.Second},
			{StartRPS: 200, TargetRPS: 200, Duration: 40 * time.Second},
		},
	}}
	before := clock.StepOf(time.Now)
	eng, err := engine.New(engine.Options{
		Calls: calls, Sender: sender, MaxInFlight: engine.InFlightNeed(calls),
		WaitFloor: engine.WaitFloorFor(before), ClockStep: before,
		Recovery: &engine.RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: recoveryLiveWindow, TolerancePercent: "25%"},
	})
	if err != nil {
		ev.RunError = "engine construction"
		t.Fatal(err)
	}
	journal.mu.Lock()
	journal.stop = eng.Stop
	journal.mu.Unlock()
	runErr := eng.Run(ctx)
	after := clock.StepOf(time.Now)
	raw := eng.Report()
	// No handler should remain once the caller drains; join anyway to retain
	// every actual hold on failure before reading the raw arrival trace.
	target.Stop()
	run := cli.RunReport{Language: cli.English, Report: raw, ClockStepBefore: before, ClockStepAfter: after, ClockStep: max(before, after)}
	ev.StartedAt, ev.Before, ev.After = raw.StartedAt, before, after
	ev.Planned, ev.SendingEnded, ev.Duration = raw.Planned, raw.SendingEnded, raw.Duration
	ev.Scheduled, ev.Sent, ev.Failed, ev.NotSent, ev.Aborted = raw.Scheduled, raw.Sent, raw.Failed, raw.NotSent, raw.Aborted
	ev.Incomplete, ev.GeneratorLimited, ev.ClockUnreliable, ev.Recovery = raw.Incomplete, cli.GeneratorLate(run), cli.ClockTooCoarse(run), raw.Recovery
	outcome := cli.OutcomeComplete
	switch {
	case runErr != nil || ev.GeneratorLimited || ev.ClockUnreliable || raw.Aborted != 0 || raw.RequestRejected || raw.CapHit != nil:
		outcome = cli.OutcomeInvalid
	case raw.Incomplete:
		outcome = cli.OutcomeIncomplete
	}
	if jsonErr := cli.WriteJSON(&reportJSON, cli.JSONRun{Target: "loopback fixture", Name: profile.name, Version: "test", Outcome: outcome, StartedAt: raw.StartedAt, Run: run}); jsonErr != nil {
		t.Fatal(jsonErr)
	}
	cli.PrintReport(&reportText, "loopback fixture", run)
	t.Log(reportText.String())
	if runErr != nil {
		ev.RunError = "engine run"
		t.Fatal(runErr)
	}
	if outcome == cli.OutcomeInvalid || before <= 0 || after <= 0 {
		t.Fatal("invalid fixture measurement; raw evidence retained, no recovery claim")
	}
	trace, err := liveRecoveryCheckTrace(journal, sender, raw, &ev)
	if err != nil {
		t.Fatal(err)
	}
	if err := liveRecoveryCheckAnalysis(profile, run, trace, reportJSON.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reportText.String(), "recovery after load spike (client observation):") || !strings.Contains(reportText.String(), profile.text) {
		t.Fatal("missing recovery observation in public text report")
	}
}
