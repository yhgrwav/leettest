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

package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/stats"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/test/stand"
)

const timingCapacity = rate*runSeconds + 1

type timingKey struct{}
type timingRow struct {
	tick                                 time.Time
	scheduleBegin, beginEnd, scheduleEnd time.Duration
}

// A trace belongs to one scheduled RPC, bound to its context for all gRPC
// stats events. Count attempts, not just their last timestamps. Do not retain
// requests, replies, metadata, or the original error text.
type pairedTrace struct {
	mu                                               sync.Mutex
	tick, begin, endBegin, end, productEnd           time.Time
	begins, ends                                     int
	retry, rpcFailed, completed, success, outOfOrder bool
}

type timingCapture struct {
	mu       sync.Mutex
	slots    [timingCapacity]pairedTrace
	used     int
	overflow bool
}

// Reserve exactly one slot per Send. If the fixed stand exceeds its oracle's
// accepted maximum, do not allocate more; let the call run unchanged and
// reject the diagnostic afterwards.
func (c *timingCapture) reserve(tick time.Time) *pairedTrace {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used == len(c.slots) {
		c.overflow = true
		return nil
	}
	trace := &c.slots[c.used]
	trace.tick = tick
	c.used++
	return trace
}

// The normal Sender has its own stats handler. grpc's additive DialOption
// supplies this second observer in the diagnostic test only.
type timingStats struct{}

func (timingStats) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context   { return ctx }
func (timingStats) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context { return ctx }
func (timingStats) HandleConn(context.Context, stats.ConnStats)                       {}
func (timingStats) HandleRPC(ctx context.Context, evt stats.RPCStats) {
	trace, _ := ctx.Value(timingKey{}).(*pairedTrace)
	if trace == nil {
		return
	}
	switch e := evt.(type) {
	case *stats.Begin:
		trace.mu.Lock()
		defer trace.mu.Unlock()
		trace.outOfOrder = trace.outOfOrder || trace.ends != 0 || trace.completed
		trace.begins = min(2, trace.begins+1)
		trace.begin = e.BeginTime
		trace.retry = trace.retry || e.IsTransparentRetryAttempt
	case *stats.End:
		trace.mu.Lock()
		defer trace.mu.Unlock()
		trace.outOfOrder = trace.outOfOrder || trace.begins != 1 || trace.completed
		trace.ends = min(2, trace.ends+1)
		trace.endBegin, trace.end = e.BeginTime, e.EndTime
		trace.rpcFailed = trace.rpcFailed || e.Error != nil
	}
}

func (r *pairedTrace) complete(out engine.Outcome, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.outOfOrder = r.outOfOrder || r.completed || r.ends != 1
	r.completed = true
	r.productEnd = out.DoneAt
	r.success = err == nil && out.Category == engine.CategorySuccess && !out.NotSent &&
		out.Stream != nil && out.Stream.End == engine.StreamEOF && out.Stream.Messages == 3 &&
		out.Stream.Bytes == 4 && !out.Stream.UnexpectedBreak
}

func (r *pairedTrace) row() (timingRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.completed || !r.success || r.rpcFailed || r.retry || r.outOfOrder || r.begins != 1 || r.ends != 1 {
		return timingRow{}, errors.New("expected one successful RPC attempt and a complete stream")
	}
	if r.tick.IsZero() || r.begin.IsZero() || r.endBegin.IsZero() || r.end.IsZero() || r.productEnd.IsZero() {
		return timingRow{}, errors.New("missing timing event")
	}
	if !r.begin.Equal(r.endBegin) || !r.end.Equal(r.productEnd) || r.begin.Before(r.tick) || !r.end.After(r.begin) {
		return timingRow{}, errors.New("inconsistent timing events")
	}
	row := timingRow{r.tick, r.begin.Sub(r.tick), r.end.Sub(r.begin), r.productEnd.Sub(r.tick)}
	if row.scheduleBegin+row.beginEnd != row.scheduleEnd {
		return timingRow{}, errors.New("timing intervals do not add up")
	}
	return row, nil
}

func (c *timingCapture) rows(expected int) ([]timingRow, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.overflow || c.used != expected || expected <= 0 {
		return nil, errors.New("timing capture does not match the observed call count")
	}
	rows := make([]timingRow, c.used)
	for i := range rows {
		row, err := c.slots[i].row()
		if err != nil {
			return nil, fmt.Errorf("call %d: %w", i+1, err)
		}
		rows[i] = row
	}
	slices.SortFunc(rows, func(a, b timingRow) int { return a.tick.Compare(b.tick) })
	for i := 1; i < len(rows); i++ {
		if rows[i-1].tick.Equal(rows[i].tick) {
			return nil, errors.New("duplicate scheduled tick")
		}
	}
	return rows, nil
}

type diagnosticStreamSender interface {
	engine.Sender
	engine.StreamEventSource
	engine.StreamDrainer
}

type timingSender struct {
	diagnosticStreamSender
	capture *timingCapture
}

func (s timingSender) Send(ctx context.Context, req engine.Request) (engine.Outcome, error) {
	trace := s.capture.reserve(req.ScheduledAt)
	if trace != nil {
		ctx = context.WithValue(ctx, timingKey{}, trace)
	}
	out, err := s.diagnosticStreamSender.Send(ctx, req)
	if trace != nil {
		trace.complete(out, err)
	}
	return out, err
}

func writeTimingCSV(w io.Writer, rows []timingRow) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"ordinal", "scheduled_offset_ns", "scheduled_to_begin_ns", "begin_to_end_ns", "scheduled_to_end_ns"}); err != nil {
		return err
	}
	for i, r := range rows {
		if err := c.Write([]string{strconv.Itoa(i + 1), strconv.FormatInt(r.tick.Sub(rows[0].tick).Nanoseconds(), 10),
			strconv.FormatInt(r.scheduleBegin.Nanoseconds(), 10), strconv.FormatInt(r.beginEnd.Nanoseconds(), 10),
			strconv.FormatInt(r.scheduleEnd.Nanoseconds(), 10)}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

func rawTimingPercentile(rows []timingRow, p int, value func(timingRow) time.Duration) time.Duration {
	values := make([]time.Duration, len(rows))
	for i, r := range rows {
		values[i] = value(r)
	}
	slices.Sort(values)
	return values[(len(values)*p+99)/100-1]
}

func checkTimingQuantiles(rows []timingRow, duration engine.StreamLatency) error {
	if len(rows) == 0 || int64(len(rows)) != duration.Count {
		return errors.New("raw sample count and duration histogram disagree")
	}
	for _, q := range []struct {
		p   int
		hdr metrics.Quantile
	}{{50, duration.P50}, {90, duration.P90}, {99, duration.P99}} {
		raw := rawTimingPercentile(rows, q.p, func(r timingRow) time.Duration { return r.scheduleEnd })
		// A histogram reports the bucket's upper edge, not the exact raw
		// duration. The same-call raw rank must land in the reported bucket.
		if !q.hdr.Defined || !q.hdr.Exact || raw < q.hdr.Floor() || raw > q.hdr.Value {
			return fmt.Errorf("raw p%d and LeetTest duration histogram disagree", q.p)
		}
	}
	return nil
}

// Test-only, explicitly opt in on an idle Linux machine. Uses the same local
// finite stand and schedule as K27, but the Go API + additional stats handler;
// not the untouched CLI, and never an input or substitute for the 2 ms gate.
func TestK27PairedTimingDiagnostic(t *testing.T) {
	path := os.Getenv("LEETTEST_K27_TRACE_OUT")
	if path == "" {
		t.Skip("set LEETTEST_K27_TRACE_OUT only for an authorized isolated diagnostic")
	}
	if runtime.GOOS != "linux" || !filepath.IsAbs(path) {
		t.Fatal("diagnostic requires Linux and an absolute new evidence file")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("diagnostic evidence path must not already exist")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	lis, err := new(net.ListenConfig).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const serving = health.HealthCheckResponse_SERVING
	target := stand.StartWatchOn(lis, stand.WatchPlan{Messages: []stand.WatchMessage{
		{After: 20 * time.Millisecond, Status: serving}, {After: 8 * time.Millisecond}, {After: 8 * time.Millisecond, Status: serving},
	}, EndDelay: 28 * time.Millisecond}, grpc.WaitForHandlers(true))
	defer target.Stop()
	base := grpcsender.New(grpcsender.Options{Target: target.Target(), Connections: 1, DialOptions: []grpc.DialOption{grpc.WithStatsHandler(timingStats{})}})
	defer func() { _ = base.Close() }()
	if connectErr := base.Connect(ctx); connectErr != nil {
		t.Fatal(connectErr)
	}
	calls := []engine.Call{{Method: method, Timeout: 3 * time.Second, Stream: &engine.StreamOptions{MaxDuration: 2 * time.Second},
		Stages: []engine.Stage{{StartRPS: rate, TargetRPS: rate, Duration: runSeconds * time.Second}}}}
	selected, ok := base.WithServerStreams(calls).(diagnosticStreamSender)
	if !ok {
		t.Fatal("sender does not expose server-stream events")
	}
	capture := new(timingCapture)
	eng, err := engine.New(engine.Options{Calls: calls, Sender: timingSender{selected, capture}, MaxInFlight: 5000, Windows: true})
	if err != nil {
		t.Fatal(err)
	}
	if runErr := eng.Run(ctx); runErr != nil {
		t.Fatal(runErr)
	}
	target.Stop()
	obs := target.WatchStats()
	if oracleErr := checkOracle(obs); oracleErr != nil {
		t.Fatal(oracleErr)
	}
	report := eng.Report()
	if report.Incomplete || report.CapHit != nil || len(report.ScheduleNotExact) > 0 || report.Failed != 0 || report.NotSent != 0 ||
		report.Aborted != 0 || report.Sent != obs.Started || len(report.Methods) != 1 {
		t.Fatal("no complete, exactly scheduled single-method diagnostic")
	}
	m := report.Methods[0]
	streamed := m.Streaming
	if m.Method != method || streamed == nil || m.Sent != obs.Started || streamed.Censored.Count != 0 ||
		streamed.Duration.Count != int64(obs.Started) || streamed.FirstMessage.Count != int64(obs.Started) ||
		streamed.Gaps.Count != int64(obs.Sent-obs.Started) || streamed.MessagesReceived != uint64(obs.Sent) || streamed.BytesReceived != uint64(obs.Bytes) {
		t.Fatal("diagnostic report and stand observations do not agree")
	}
	rows, err := capture.rows(obs.Started)
	if err != nil {
		t.Fatal(err)
	}
	if quantileErr := checkTimingQuantiles(rows, streamed.Duration); quantileErr != nil {
		t.Fatal(quantileErr)
	}

	// Store only numeric timings, after the run. Never overwrite an earlier
	// file, even if another process created it between the initial check and now.
	var csvBytes bytes.Buffer
	if csvErr := writeTimingCSV(&csvBytes, rows); csvErr != nil {
		t.Fatal(csvErr)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	n, writeErr := f.Write(csvBytes.Bytes())
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil || n != csvBytes.Len() {
		t.Fatal("could not write complete timing evidence")
	}
	t.Logf("diagnostic only: %d captured RPCs; scheduled→Begin, Begin→End, scheduled→End", len(rows))
	for _, p := range []int{50, 90, 99} {
		t.Logf("raw p%d: %s %s %s", p,
			rawTimingPercentile(rows, p, func(r timingRow) time.Duration { return r.scheduleBegin }),
			rawTimingPercentile(rows, p, func(r timingRow) time.Duration { return r.beginEnd }),
			rawTimingPercentile(rows, p, func(r timingRow) time.Duration { return r.scheduleEnd }))
	}
}

func syntheticTiming(c *timingCapture, tick time.Time) (*pairedTrace, context.Context) {
	trace := c.reserve(tick)
	return trace, context.WithValue(context.Background(), timingKey{}, trace)
}

func fullTimingOutcome(end time.Time) engine.Outcome {
	return engine.Outcome{Category: engine.CategorySuccess, DoneAt: end, Stream: &engine.StreamOutcome{End: engine.StreamEOF, Messages: 3, Bytes: 4}}
}

// Ground: contract - two different calls may finish out of order. The
// scheduler tick and stats events must stay paired by call, never by rank.
func TestPairedTiming_SameCallAndOutOfOrder(t *testing.T) {
	var c timingCapture
	origin := time.Now()
	first, a := syntheticTiming(&c, origin)
	second, b := syntheticTiming(&c, origin.Add(50*time.Millisecond))
	h := timingStats{}
	aBegin, aEnd := origin.Add(8*time.Millisecond), origin.Add(95*time.Millisecond)
	bBegin, bEnd := origin.Add(51*time.Millisecond), origin.Add(123*time.Millisecond)
	h.HandleRPC(b, &stats.Begin{BeginTime: bBegin})
	h.HandleRPC(a, &stats.Begin{BeginTime: aBegin})
	h.HandleRPC(b, &stats.End{BeginTime: bBegin, EndTime: bEnd})
	second.complete(fullTimingOutcome(bEnd), nil)
	h.HandleRPC(a, &stats.End{BeginTime: aBegin, EndTime: aEnd})
	first.complete(fullTimingOutcome(aEnd), nil)
	rows, err := c.rows(2)
	if err != nil {
		t.Fatal(err)
	}
	want := []timingRow{
		{origin, 8 * time.Millisecond, 87 * time.Millisecond, 95 * time.Millisecond},
		{origin.Add(50 * time.Millisecond), time.Millisecond, 72 * time.Millisecond, 73 * time.Millisecond},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %d, want %d", len(rows), len(want))
	}
	for i, r := range rows {
		if r != want[i] || r.scheduleBegin+r.beginEnd != r.scheduleEnd {
			t.Errorf("row %d not paired by original call: %+v", i, r)
		}
	}
}

// Ground: boundary - missing or ambiguous clock/attempt data must not be
// converted to a measured zero or a falsely exact whole-RPC interval.
func TestPairedTiming_RejectsMissingRetryAndInconsistentClock(t *testing.T) {
	origin := time.Now()
	begin, end := origin.Add(time.Millisecond), origin.Add(70*time.Millisecond)
	for _, tc := range []struct {
		name        string
		beginEvents []stats.Begin
		endEvents   []stats.End
		complete    bool
		outcome     engine.Outcome
		err         error
	}{
		{"missing begin", nil, []stats.End{{BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"missing end", []stats.Begin{{BeginTime: begin}}, nil, true, fullTimingOutcome(end), nil},
		{"zero begin", []stats.Begin{{}}, []stats.End{{EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"zero end", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin}}, true, fullTimingOutcome(end), nil},
		{"mismatched begin", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin.Add(time.Nanosecond), EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"transparent retry", []stats.Begin{{BeginTime: begin, IsTransparentRetryAttempt: true}}, []stats.End{{BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"multiple begin", []stats.Begin{{BeginTime: begin}, {BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"multiple end", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}, {BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"before scheduled tick", []stats.Begin{{BeginTime: origin.Add(-time.Millisecond)}}, []stats.End{{BeginTime: origin.Add(-time.Millisecond), EndTime: end}}, true, fullTimingOutcome(end), nil},
		{"end before begin", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: origin}}, true, fullTimingOutcome(origin), nil},
		{"product fallback", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end.Add(time.Nanosecond)), nil},
		{"rpc error", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end, Error: errors.New("CANARY")}}, true, fullTimingOutcome(end), nil},
		{"sender error", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}}, true, fullTimingOutcome(end), errors.New("CANARY")},
		{"incomplete", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}}, false, engine.Outcome{}, nil},
		{"censored", []stats.Begin{{BeginTime: begin}}, []stats.End{{BeginTime: begin, EndTime: end}}, true, engine.Outcome{Category: engine.CategoryAborted, DoneAt: end, Stream: &engine.StreamOutcome{End: engine.StreamMaxDuration}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c timingCapture
			trace, ctx := syntheticTiming(&c, origin)
			h := timingStats{}
			for i := range tc.beginEvents {
				h.HandleRPC(ctx, &tc.beginEvents[i])
			}
			for i := range tc.endEvents {
				h.HandleRPC(ctx, &tc.endEvents[i])
			}
			if tc.complete {
				trace.complete(tc.outcome, tc.err)
			}
			if rows, err := c.rows(1); err == nil || rows != nil {
				t.Error("incomplete or ambiguous timing evidence accepted")
			}
		})
	}
}

func TestPairedTiming_BoundedCapacity(t *testing.T) {
	var c timingCapture
	now := time.Now()
	for i := range timingCapacity {
		if c.reserve(now.Add(time.Duration(i)*time.Millisecond)) == nil {
			t.Fatalf("capacity at index %d", i)
		}
	}
	if c.reserve(now.Add(time.Hour)) != nil {
		t.Fatal("buffer grew beyond fixed K27 capacity")
	}
	if rows, err := c.rows(timingCapacity); err == nil || rows != nil {
		t.Fatal("overflow accepted as full evidence")
	}
}

// The wrapper changes only the private context value and preserves the
// selected production sender, including its stream observer/drain methods.
type syntheticTimingSender struct {
	send     func(context.Context, engine.Request) (engine.Outcome, error)
	drained  bool
	observer engine.StreamObserver
}

func (s *syntheticTimingSender) Send(ctx context.Context, req engine.Request) (engine.Outcome, error) {
	return s.send(ctx, req)
}
func (s *syntheticTimingSender) SetStreamObserver(o engine.StreamObserver) { s.observer = o }
func (s *syntheticTimingSender) BeginStreamDrain()                         { s.drained = true }

func TestPairedTiming_WrapperPreservesRequestAndContext(t *testing.T) {
	var capture timingCapture
	origin := time.Now()
	req := engine.Request{Method: method, Payload: []byte("CANARY"), ScheduledAt: origin, Deadline: origin.Add(time.Second)}
	type unrelated struct{}
	ctx := context.WithValue(t.Context(), unrelated{}, 42)
	inner := &syntheticTimingSender{send: func(ctx context.Context, r engine.Request) (engine.Outcome, error) {
		if ctx.Value(unrelated{}) != 42 || r.Method != req.Method || !bytes.Equal(r.Payload, req.Payload) || r.ScheduledAt != req.ScheduledAt || r.Deadline != req.Deadline {
			t.Error("diagnostic changed the underlying request or context")
		}
		begin, end := origin.Add(time.Millisecond), origin.Add(80*time.Millisecond)
		h := timingStats{}
		// Non-timing events must not contribute, including those outside the
		// wrapper's RPC context.
		h.HandleRPC(t.Context(), &stats.Begin{BeginTime: begin})
		h.HandleRPC(ctx, &stats.Begin{BeginTime: begin})
		h.HandleRPC(ctx, &stats.InPayload{})
		h.HandleRPC(ctx, &stats.End{BeginTime: begin, EndTime: end})
		return fullTimingOutcome(end), nil
	}}
	s := timingSender{inner, &capture}
	s.BeginStreamDrain()
	if !inner.drained {
		t.Fatal("drain notification not forwarded")
	}
	if _, err := s.Send(ctx, req); err != nil {
		t.Fatal(err)
	}
	rows, err := capture.rows(1)
	if err != nil {
		t.Fatal(err)
	}
	var csvBytes bytes.Buffer
	if err := writeTimingCSV(&csvBytes, rows); err != nil {
		t.Fatal(err)
	}
	const want = "ordinal,scheduled_offset_ns,scheduled_to_begin_ns,begin_to_end_ns,scheduled_to_end_ns\n1,0,1000000,79000000,80000000\n"
	if csvBytes.String() != want {
		t.Errorf("CSV not the numeric paired durations: %q", csvBytes.String())
	}
}

func TestPairedTiming_OrdinalAndReportCount(t *testing.T) {
	var capture timingCapture
	origin := time.Now()
	for range 2 {
		trace, ctx := syntheticTiming(&capture, origin)
		begin, end := origin.Add(time.Millisecond), origin.Add(80*time.Millisecond)
		h := timingStats{}
		h.HandleRPC(ctx, &stats.Begin{BeginTime: begin})
		h.HandleRPC(ctx, &stats.End{BeginTime: begin, EndTime: end})
		trace.complete(fullTimingOutcome(end), nil)
	}
	for _, want := range []int{1, 2} {
		if _, err := capture.rows(want); err == nil {
			t.Error("wrong count or repeated tick accepted")
		}
	}
}

func TestPairedTiming_RawWholeRankMatchesHistogramBucket(t *testing.T) {
	rows := make([]timingRow, 200)
	hist := metrics.NewUncensoredLatencies()
	for i := range rows {
		d := time.Duration(70000000 + i*12345)
		// Different rank orders in the components are deliberate; summing
		// percentile values instead of per-call intervals is not valid.
		r := timingRow{scheduleBegin: time.Duration(200-i) * time.Microsecond, scheduleEnd: d}
		r.beginEnd = d - r.scheduleBegin
		rows[i] = r
		hist.Record(d)
	}
	snap := hist.Snapshot()
	report := engine.StreamLatency{Count: snap.Count(), P50: snap.Percentile(.5), P90: snap.Percentile(.9), P99: snap.Percentile(.99)}
	if err := checkTimingQuantiles(rows, report); err != nil {
		t.Fatal(err)
	}
	report.P99.Value -= time.Millisecond
	if err := checkTimingQuantiles(rows, report); err == nil {
		t.Error("incorrect histogram accepted")
	}
	if err := checkTimingQuantiles(nil, report); err == nil {
		t.Error("missing raw rows accepted")
	}
}

// Synthetic concurrent callbacks use no sockets, timers or generators.
func TestPairedTiming_ConcurrentSyntheticEvents(t *testing.T) {
	var capture timingCapture
	origin := time.Now()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			tick := origin.Add(time.Duration(i) * time.Millisecond)
			trace, ctx := syntheticTiming(&capture, tick)
			delay := time.Duration(i+1) * time.Microsecond
			begin, end := tick.Add(delay), tick.Add(delay+64*time.Millisecond)
			h := timingStats{}
			h.HandleRPC(ctx, &stats.Begin{BeginTime: begin})
			h.HandleRPC(ctx, &stats.End{BeginTime: begin, EndTime: end})
			trace.complete(fullTimingOutcome(end), nil)
		})
	}
	wg.Wait()
	rows, err := capture.rows(32)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		if r.scheduleBegin != time.Duration(i+1)*time.Microsecond || r.beginEnd != 64*time.Millisecond || r.scheduleEnd != r.scheduleBegin+r.beginEnd {
			t.Fatalf("mispaired concurrent RPC at ordered tick %d", i)
		}
	}
}

func TestPairedTiming_CallbackOrderMustBeKnown(t *testing.T) {
	var capture timingCapture
	origin := time.Now()
	trace, ctx := syntheticTiming(&capture, origin)
	begin, end := origin.Add(time.Millisecond), origin.Add(80*time.Millisecond)
	h := timingStats{}
	// Even apparently consistent timestamps are not evidence if the stats
	// callbacks do not supply one complete attempt in order.
	h.HandleRPC(ctx, &stats.End{BeginTime: begin, EndTime: end})
	h.HandleRPC(ctx, &stats.Begin{BeginTime: begin})
	trace.complete(fullTimingOutcome(end), nil)
	if _, err := capture.rows(1); err == nil {
		t.Error("out-of-order attempt accepted")
	}
}
