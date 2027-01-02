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

package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrNoCalls = errors.New("engine has no calls")
	// The report is per method: two calls to one would merge into a row
	// stating one call's rate and timeout for both.
	ErrDuplicateMethod = errors.New("method appears in more than one call")
	ErrFakeFailure     = errors.New("fake sender failure")
	// ErrScenarioNeedsName is a call with Next and no Scenario.
	ErrScenarioNeedsName = errors.New("a call with steps needs a scenario name")
	// ErrScenario is a call with a Scenario name and no Next.
	ErrScenario = errors.New("scenario needs next steps: add them or drop the name")
	// ErrStepDatasetOnce is a step whose Dataset has Once set: a step's rows
	// are never spent, only wrapped, and Once on one would be ignored.
	ErrStepDatasetOnce = errors.New("a step's dataset does not support Once")
)

type Call struct {
	Method string
	// Payload is the request when the call has no dataset.
	Payload []byte
	// Payloads are the requests of a dataset call, one record each; request
	// number S goes out with Payloads[S mod len], or in the order of the
	// Dataset counter when that one is shuffled. Used only with Dataset; nil
	// or empty: Payload.
	Payloads [][]byte
	// Dataset is set for a call whose Payloads are a file's records: what the
	// report says of them. A pointer, so that the Call stays small to copy.
	Dataset *DatasetRef
	// Template is set for a call whose body is made per request; Payload and
	// Payloads are not used with it.
	Template *Template
	Timeout  time.Duration
	Stages   []Stage
	// Profile says Stages are a load profile the user wrote: the report then
	// has a row for each stage (Report.Profiles). Not for a call with Next.
	Profile      bool
	KeepResponse bool
	// Scenario names the scenario this call opens: a fixed sequence of calls
	// run as one scheduled iteration. The call itself is step 1, Next are the
	// steps after it. Empty for a plain call; Next needs it.
	Scenario string
	Next     []Step
	// Extract takes the values the call's reply gives the later steps, into vals
	// (Values of them, by index); nil when the call extracts nothing. An error is
	// a value the reply did not have: the call's result becomes bad_response.
	Extract func(resp []byte, vals []string) error
	// Values is how many names the scenario extracts in all: the length of the
	// slice an iteration makes. Zero: no slice is made.
	Values int
	// Gate is asked before each tick of a call of a flow: false skips the tick
	// (nothing is built, sent or counted by the engine; the caller counts what
	// it skipped). Nil asks nothing. It is called from the one goroutine that
	// hands the call's requests out, just before the body is built.
	Gate func() bool
	// Put is given the reply of each successful request of a flow call, which
	// must be kept (KeepResponse). An error is a reply the client could not
	// use: the call's result becomes bad_response. Nil takes no reply.
	Put func(resp []byte) error

	// key is the key of the call's report row (RowKeys), stored by New; empty
	// means Method, as for a call built by hand.
	key string
	// CheckedReplies marks report rows with reply checks even if none failed.
	// Index 0 is the call's own reply; 1 is its first following step.
	CheckedReplies map[int]bool
	// startAfter marks the leading idle stage of a delayed flow part.
	startAfter time.Duration
}

// DelayStart prefixes a flow part's schedule with a tick-free interval. The
// active stages, deadlines and number of requests do not change. Set the
// delay after building the stages and before constructing a dispatcher or engine.
func (c *Call) DelayStart(delay time.Duration) error {
	if delay < 0 {
		return errors.New("start_after must be nonnegative")
	}
	if c.startAfter != 0 {
		return errors.New("start_after already set")
	}
	if delay == 0 {
		return nil
	}
	if len(c.Stages) == 0 {
		return ErrNoStages
	}
	if c.Profile || c.Scenario != "" || len(c.Next) > 0 {
		return errors.New("start_after is only available for flow parts")
	}
	duration, _, err := stagePlanBounds(c.Stages)
	if err != nil {
		return err
	}
	if delay > math.MaxInt64-duration {
		return errors.New("start_after plus stages exceeds time.Duration")
	}
	c.Stages = append([]Stage{{Duration: delay}}, c.Stages...)
	c.startAfter = delay
	return nil
}

// extractOf is the function that takes the values out of the reply of step k of
// an iteration (0 is the call itself), nil when it takes none.
func (c *Call) extractOf(k int) func([]byte, []string) error {
	if k == 0 {
		return c.Extract
	}

	return c.Next[k-1].Extract
}

// Step is a call of a scenario after its first. Each step is sent when the
// one before it ended in success, and is judged by its own Timeout.
type Step struct {
	Method  string
	Payload []byte
	Timeout time.Duration
	// Build makes the step's body for the iteration whose seq is given, with the
	// values the earlier steps extracted in this iteration (nil when the
	// scenario extracts nothing); nil sends Payload.
	Build func(seq uint64, vals []string) []byte
	// Extract is as Call.Extract, for this step's reply.
	Extract func(resp []byte, vals []string) error
	// Payloads are the requests of a dataset step, one record each, and Dataset
	// is what the report says of them, its Counter the step's own position.
	// Iteration S sends Payloads[S mod len], or the Counter's shuffled row; nil
	// Payloads: Payload.
	Payloads [][]byte
	Dataset  *DatasetRef

	// key is as Call.key, for the step's row.
	key string
}

// payload is the body of the call's next request: the record at S mod n, where
// S is the number of requests the call has handed out so far. Reading S moves
// nothing, so building a request does not use up its record. A templated call
// does not come here (Call.newRequest): the body check stays small enough
// to be inlined, as it was before templates (BenchmarkNewRequest_Plain).
func (c *Call) payload() []byte {
	if c.Dataset == nil || len(c.Payloads) == 0 {
		return c.Payload
	}

	counter := c.Dataset.Counter
	if counter.picked != nil {
		return c.Payloads[counter.picked.Load()]
	}

	return c.Payloads[counter.Handed()%len(c.Payloads)]
}

// handedOut counts one request of the call as handed out, once it has left the
// dispatcher: a request built and never sent used no record.
func (c *Call) handedOut() {
	if c.Dataset != nil {
		c.Dataset.Counter.add()
	}
	if len(c.Next) > 0 {
		c.stepsHandedOut()
	}
}

// stepsHandedOut moves the counter of every dataset step once: per iteration
// handed out, not per step sent, so a step an iteration never reached still
// spent its row.
func (c *Call) stepsHandedOut() {
	for k := range c.Next {
		if ref := c.Next[k].Dataset; ref != nil {
			ref.Counter.add()
		}
	}
}

// checkStepDatasets refuses a step whose dataset has Once: its rows wrap and
// are never spent, so the flag would be ignored without a word.
func (c *Call) checkStepDatasets() error {
	for k := range c.Next {
		if ref := c.Next[k].Dataset; ref != nil && ref.Once {
			return fmt.Errorf("%s: %w: %s", c.Method, ErrStepDatasetOnce, c.Next[k].Method)
		}
	}

	return nil
}

// stepRows is the row each dataset step takes in the iteration being built,
// indexed as Next, read before handedOut moves the counters; nil when no step
// of the call has a dataset, which allocates nothing.
func (c *Call) stepRows() []int32 {
	var rows []int32

	for k := range c.Next {
		step := &c.Next[k]
		if step.Dataset == nil || len(step.Payloads) == 0 {
			continue
		}
		if rows == nil {
			rows = make([]int32, len(c.Next))
		}

		rows[k] = int32(step.Dataset.Counter.row(len(step.Payloads))) //nolint:gosec // a row is below len(Payloads), a file of records that fit in memory
	}

	return rows
}

// spent says the call needs a record for its next request and has none: a Once
// call whose file has all gone out. Lazy on purpose: the last record handed out
// does not end anything, a tick that needs one more does.
func (c *Call) spent() bool {
	return c.Dataset != nil && c.Dataset.Once && len(c.Payloads) > 0 && c.Dataset.Counter.Handed() >= len(c.Payloads)
}

// seqOverflow is the error of a templated call whose next request would carry
// a seq above the largest its field holds; nil otherwise. The seq is never
// built, so it cannot wrap.
func (c *Call) seqOverflow() error {
	if c.Template == nil || c.Template.Max == 0 || uint64(c.Template.Counter.Handed())+1 <= c.Template.Max { //nolint:gosec // Handed counts Add(1) calls from zero, never negative
		return nil
	}

	return &SeqOverflowError{Method: c.rowKey(), Limit: c.Template.Max, LimitAt: c.Template.MaxAt}
}

// SeqOverflowError is what the dispatcher and the scheduler return when the
// next request of a templated call would carry a seq above Limit. Run turns it
// into an end of the run with a report; it is ErrSeqOverflow.
type SeqOverflowError struct {
	Method string
	Limit  uint64
	// LimitAt is Template.MaxAt: the step with the narrowest field, if it is a step.
	LimitAt string
}

func (e *SeqOverflowError) Error() string {
	return fmt.Sprintf("%s: %s: the largest seq the field holds is %d", e.Method, ErrSeqOverflow, e.Limit)
}

func (e *SeqOverflowError) Unwrap() error { return ErrSeqOverflow }

// DatasetExhaustedError is what the dispatcher returns when a Once call has no
// record left for a tick; Run turns it into a gentle end of the run.
type DatasetExhaustedError struct {
	Method, File string
}

func (e *DatasetExhaustedError) Error() string {
	return fmt.Sprintf("%s: dataset %s has no record left", e.Method, e.File)
}

// DatasetRef is what the engine knows of a call's dataset besides the records.
type DatasetRef struct {
	// File is the path as the config wrote it; the report carries it.
	File string
	// SHA256 is the sha256 of the file, hex; the report carries it.
	SHA256 string
	// Counter is S of the call, shared by every run that carries this Call
	// (copies of it included); nil gives each run a count of its own.
	Counter *RecordCounter
	// Once: no record is handed out twice. The call that needs a record after
	// the last one went out ends the run gently (Report.DatasetExhausted).
	// Honoured by Engine; Scheduler.Run refuses it (ErrOnceNeedsEngine).
	Once bool
}

// counted is call with a counter of its own if it has a dataset and no counter:
// the count of one run, dropped with it.
func counted(call Call) Call {
	if call.Dataset != nil && call.Dataset.Counter == nil {
		ref := *call.Dataset
		ref.Counter = NewRecordCounter()
		call.Dataset = &ref
	}
	if call.Template != nil && call.Template.Counter == nil {
		tpl := *call.Template
		tpl.Counter = NewRecordCounter()
		call.Template = &tpl
	}
	if call.stepsNeedCounter() {
		// A copy of Next: the caller's slice and its steps stay as they were.
		call.Next = slices.Clone(call.Next)

		for k := range call.Next {
			if ref := call.Next[k].Dataset; ref != nil && ref.Counter == nil {
				own := *ref
				own.Counter = NewRecordCounter()
				call.Next[k].Dataset = &own
			}
		}
	}

	return call
}

func (c *Call) needsCounter() bool {
	return (c.Dataset != nil && c.Dataset.Counter == nil) || (c.Template != nil && c.Template.Counter == nil) || c.stepsNeedCounter()
}

// stepsNeedCounter says some dataset step has no counter.
func (c *Call) stepsNeedCounter() bool {
	for k := range c.Next {
		if ref := c.Next[k].Dataset; ref != nil && ref.Counter == nil {
			return true
		}
	}

	return false
}

// countedCalls is calls with every dataset call counted; calls itself when
// there is nothing to add, a copy otherwise: the caller's slice is not touched.
func countedCalls(calls []Call) []Call {
	var out []Call

	for i, call := range calls {
		if !call.needsCounter() {
			continue
		}
		if out == nil {
			out = slices.Clone(calls)
		}
		out[i] = counted(call)
	}

	if out == nil {
		return calls
	}

	return out
}

// RecordCounter counts the requests of one call the dispatcher has handed out,
// for as long as it lives: a run continues the count of the one before it.
// Only the dispatcher moves it; any goroutine may read it.
type RecordCounter struct {
	n atomic.Int64
	// shuffle is set for a random order; nil is the file's.
	shuffle *shuffler
	// choice is set when every request picks its record on its own (weighted or
	// zipf); nil otherwise.
	choice *chooser
	// picked is where shuffle or choice says which record is next; nil walks
	// the file. One field, so that payload stays small enough to be inlined.
	picked *atomic.Int32
}

// NewShuffledCounter is a counter for a dataset of n records handed out in a
// random order: each pass is a fresh permutation, from the generator seeded by
// seed (0 to MaxShuffleSeed). The same seed, n and number of requests give the
// same order. n must be the number of the call's Payloads.
func NewShuffledCounter(n int, seed uint64) *RecordCounter {
	if n < 1 {
		return &RecordCounter{}
	}

	shuffle := newShuffler(n, seed)

	return &RecordCounter{shuffle: shuffle, picked: &shuffle.current}
}

// NewRecordCounter is a counter at zero.
func NewRecordCounter() *RecordCounter {
	return &RecordCounter{}
}

// NewWeightedCounter is a counter for a dataset of n records where every
// request picks its record on its own: record i with the weight of weights[i]
// over their sum, with replacement. The weights are checked by pkg/config; here
// they only build the table. seed (0 to MaxShuffleSeed) is the draw's, so the
// same weights, n and number of requests give the same records.
func NewWeightedCounter(n int, seed uint64, weights []int64) *RecordCounter {
	return newChoiceCounter(newWeightedChooser(n, weights), seed)
}

// NewZipfCounter is a counter for a dataset of n records where every request
// picks its record on its own by rank: rank 1 is the file's first record, and
// record i has the weight 1/i over the sum of 1/j for all j in the file — a
// Zipf with an exponent of 1. seed is the draw's, as in NewWeightedCounter.
func NewZipfCounter(n int, seed uint64) *RecordCounter {
	return newChoiceCounter(newZipfChooser(n), seed)
}

// Handed is how many requests have been handed out so far.
func (c *RecordCounter) Handed() int {
	if c == nil {
		return 0
	}

	return int(c.n.Load())
}

// row is the record the next request takes of n: the one the shuffle or the
// draw stands on, or S mod n. Reading S moves nothing.
func (c *RecordCounter) row(n int) int {
	if c.picked != nil {
		return int(c.picked.Load())
	}

	return c.Handed() % n
}

func (c *RecordCounter) add() {
	if c != nil {
		c.n.Add(1)
		if c.shuffle != nil {
			c.shuffle.step()
		}
		if c.choice != nil {
			c.choice.drawn()
		}
	}
}

type Options struct {
	Calls       []Call
	Sender      Sender
	MaxInFlight int
	Warmup      time.Duration
	// WaitFloor replaces StreamWaitFloor when set: see WaitFloorFor.
	WaitFloor time.Duration
	// ClockStep is the clock step the caller measured before the run; the
	// verdict on the schedule uses it. 0: the engine measures it itself.
	ClockStep time.Duration
	// Windows asks for the report's time windows over the measured part of the
	// run. Off, a run holds none: a step of a breakpoint search leaves it off.
	Windows bool
	// SlowestCalls retains bounded, explicit evidence from completed RPCs.
	SlowestCalls bool
	// ErrorSamples, when set, keeps the first distinct masked failure examples
	// per row and category for the report. It returns the status message of a
	// failed call's error, empty when there is none; the result is masked
	// before anything keeps it. nil collects nothing.
	ErrorSamples func(error) string
	// Recovery selects one spike observation; nil keeps ordinary collection.
	Recovery *RecoveryOptions
}

type Engine struct {
	checks *expectLedger
	opts   Options
	stats  *Stats
	pool   *WorkerPool

	// targets is each method's highest planned rate, worked out once: the
	// live view asks for it on every frame.
	targets map[string]int

	stopOnce sync.Once
	stopped  chan struct{}
	// incomplete is set when the run ended before its plan: stopped or aborted.
	incomplete atomic.Bool
	// exhausted is the dataset that ran out and ended the run, if one did.
	exhausted atomic.Pointer[DatasetExhausted]
	// seqOverflow is the templated call whose seq reached its field's limit
	// and ended the run, if one did.
	seqOverflow atomic.Pointer[SeqOverflow]
	// capHit is set when the run ended on the in-flight cap.
	capHit atomic.Pointer[InFlightCapError]
	// startedAt is when Run started, for the moment of a cap hit.
	startedAt time.Time
	// notExact is why the dispatcher did not wait to each moment exactly,
	// taken from it once Run built it.
	notExact []string
	// links is the address of each connection when the sender has two or more,
	// asked once in New; nil otherwise.
	links []string
	// handed is each dataset method's S as at the end of this run, set once at
	// its end: the counter goes on with the next run, the report does not.
	handed atomic.Pointer[map[string]runCount]
	// Separate ledger; nil on ordinary runs.
	slowest  *slowestLedger
	recovery *recoveryLedger
}

// CheckOptions validates everything about the calls and limits that New does,
// without a sender. A caller can reject a bad config before paying for a
// connection, and build the engine once the request bodies are ready.
func CheckOptions(opts Options) error {
	if len(opts.Calls) == 0 {
		return ErrNoCalls
	}
	if opts.MaxInFlight < 1 {
		return fmt.Errorf("%w: %d", ErrInvalidInFlightCap, opts.MaxInFlight)
	}
	// The names of scenarios, the keys of the rows (RowKeys) and the methods of
	// all calls and steps are one namespace, in which a method may repeat (each
	// repeat has a row of its own, a repeated plain call keyed "(call k)") and
	// nothing else may: a scenario named as another scenario, a method or a key
	// would be read as that row.
	var (
		keys      = RowKeys(opts.Calls)
		scenarios = make(map[string]int, len(opts.Calls))
		rows      = make(map[string]int, len(opts.Calls))
		methods   = make(map[string]int, len(opts.Calls))
	)
	clash := func(i, j int, name string) error {
		return fmt.Errorf("call %d: %w: %s, as call %d", i, ErrDuplicateMethod, name, j)
	}
	for i := range opts.Calls {
		call := &opts.Calls[i]
		switch {
		case len(call.Next) > 0 && call.Scenario == "":
			return fmt.Errorf("call %d: %w: %s", i, ErrScenarioNeedsName, call.Method)
		case len(call.Next) == 0 && call.Scenario != "":
			return fmt.Errorf("call %d: %w: %s", i, ErrScenario, call.Scenario)
		}
		if call.Scenario != "" {
			for _, taken := range []map[string]int{scenarios, methods, rows} {
				if j, ok := taken[call.Scenario]; ok {
					return clash(i, j, call.Scenario)
				}
			}
			scenarios[call.Scenario] = i
		}
		for k := range keys[i] {
			method := call.Method
			if k > 0 {
				method = call.Next[k-1].Method
			}
			if j, ok := rows[keys[i][k]]; ok {
				return clash(i, j, keys[i][k])
			}
			if j, ok := scenarios[keys[i][k]]; ok {
				return clash(i, j, keys[i][k])
			}
			if j, ok := scenarios[method]; ok {
				return clash(i, j, method)
			}
			rows[keys[i][k]] = i
			if _, ok := methods[method]; !ok {
				methods[method] = i
			}
		}
		if err := call.checkStepDatasets(); err != nil {
			return fmt.Errorf("call %d: %w", i, err)
		}
	}

	if err := checkInFlightBudget(opts.Calls, opts.MaxInFlight); err != nil {
		return err
	}

	if err := checkPlanBounds(opts.Calls); err != nil {
		return err
	}
	return checkRecovery(opts)
}

func New(opts Options) (*Engine, error) {
	if opts.Sender == nil {
		return nil, ErrNoSender
	}
	if err := CheckOptions(opts); err != nil {
		return nil, err
	}
	opts.Calls = countedCalls(keyedCalls(opts.Calls))

	e := &Engine{
		checks:  checksFor(opts.Calls),
		opts:    opts,
		stats:   NewStats(),
		pool:    NewWorkerPool(opts.Sender, opts.MaxInFlight),
		stopped: make(chan struct{}),
	}
	if opts.SlowestCalls {
		e.slowest = slowestFor(opts.Calls)
	}
	if opts.WaitFloor > 0 {
		e.stats.SetWaitFloor(opts.WaitFloor)
	}
	if opts.Recovery != nil {
		e.recovery = newRecoveryLedger(*opts.Recovery, opts.Calls[opts.Recovery.CallIndex-1], e.stats.floor)
	}
	e.stats.errorMessage = opts.ErrorSamples
	e.targets = e.targetRates()

	// The sender has connected by now: it is asked for its connections once.
	if reporter, ok := opts.Sender.(LinkReporter); ok {
		if links := reporter.Links(); len(links) > 1 {
			e.links = slices.Clone(links)
			e.stats.SetLinks(len(links))
		}
	}

	return e, nil
}

// Stop ends the run gently: nothing new is scheduled, and calls in flight run
// to their own deadline and are recorded as usual. Run then returns nil, but
// the report is marked incomplete. Cancelling Run's context aborts instead.
// Safe to call at any time and more than once.
func (e *Engine) Stop() {
	e.stopOnce.Do(func() { close(e.stopped) })
}

// Snapshot is SnapshotInto with fresh memory: for an occasional look.
func (e *Engine) Snapshot() Snapshot {
	var snapshot Snapshot
	e.SnapshotInto(&snapshot, NewLiveBuffer(), true)

	return snapshot
}

// SnapshotInto is Stats.SnapshotInto plus what the engine knows: calls in
// flight, the planned length, each method's target rate.
func (e *Engine) SnapshotInto(dst *Snapshot, buf *LiveBuffer, percentiles bool) {
	e.stats.SnapshotInto(dst, buf, percentiles)
	dst.InFlight = e.pool.inFlightCount()
	dst.Total = e.plannedDuration()

	for i := range dst.Methods {
		dst.Methods[i].TargetRPS = e.targets[dst.Methods[i].Method]
	}
}

func (e *Engine) targetRates() map[string]int {
	rates := make(map[string]int, len(e.opts.Calls))

	for _, call := range e.opts.Calls {
		for _, stage := range call.Stages {
			if peak := max(stage.StartRPS, stage.TargetRPS); peak > rates[call.rowKey()] {
				rates[call.rowKey()] = peak
			}
		}
	}

	return rates
}

// Calls returns the calls this engine was built for.
func (e *Engine) Calls() []Call {
	return e.opts.Calls
}

func (e *Engine) plannedDuration() time.Duration {
	var longest time.Duration

	for _, call := range e.opts.Calls {
		var total time.Duration
		for _, stage := range call.Stages {
			total += stage.Duration
		}
		if total > longest {
			longest = total
		}
	}

	return longest
}

// timelineSlack covers what a lagging generator begins past the plan. The
// drain ends within the longest timeout and an abort records the abort moment,
// so only a generator more than this far behind lands outside — and a run
// that far behind is invalid by its lag anyway.
const timelineSlack = 10 * time.Second

// timelineSpan is how long the per-second timelines are reserved for: the plan,
// the longest a call can live past it, and the slack.
func (e *Engine) timelineSpan() time.Duration {
	return e.plannedDuration() + e.longestTimeout() + timelineSlack
}

// longestTimeout is the longest a call can live: a scenario's iteration lives
// the sum of its steps' timeouts.
func (e *Engine) longestTimeout() time.Duration {
	var longest time.Duration
	for i := range e.opts.Calls {
		call := &e.opts.Calls[i]
		held := call.Timeout
		for k := range call.Next {
			held += call.Next[k].Timeout
		}
		longest = max(longest, held)
	}

	return longest
}

// Report is meant for after Run returns: it copies the per-second timelines
// under the lock every worker records through. For live data use Snapshot.
func (e *Engine) Report() Report {
	// Read the optional terminal marker before the stats. If recovery is
	// terminal, all of its old counter writes have already completed; if it
	// is not, this snapshot cannot claim a confirmed recovery.
	var recovery *RecoveryEvidence
	if e.recovery != nil {
		recovery = e.recovery.evidence()
	}
	report := e.stats.Report()
	report.Recovery = recovery
	if e.checks != nil {
		e.checks.fill(report.Methods)
	}
	if e.slowest != nil {
		report.SlowestCallsEnabled = true
		e.slowest.fill(report.Methods)
	}
	report.Incomplete = e.incomplete.Load()
	report.DatasetExhausted = e.exhausted.Load()
	report.SeqOverflow = e.seqOverflow.Load()
	report.Planned = e.plannedDuration()
	for _, call := range e.opts.Calls {
		report.Scheduled += ScheduledAfter(call.Stages, e.opts.Warmup)
	}
	report.StartedAt = e.startedAt
	report.ScheduleNotExact = e.notExact

	report.Connections = e.connections()
	report.Profiles = e.stats.profileReports(report.SendingEnded, report.Incomplete)

	if hit := e.capHit.Load(); hit != nil {
		report.CapHit = &CapHit{At: hit.At.Sub(e.startedAt), Unsent: 1, OverDeadline: hit.OverDeadline}
	}

	for i := range report.Methods {
		m := &report.Methods[i]
		m.GRPCMethod = m.Method
		for _, call := range e.opts.Calls {
			for k, step := range call.Next {
				if step.rowKey() == m.Method {
					m.Scenario, m.Step, m.GRPCMethod = call.Scenario, k+2, step.Method
					m.Timeout = step.Timeout
					if step.Dataset != nil {
						m.Dataset = e.datasetReport(step.rowKey(), step.Dataset, len(step.Payloads))
					}
				}
			}
			if call.rowKey() != m.Method {
				continue
			}

			m.GRPCMethod = call.Method
			if call.Scenario != "" {
				m.Scenario, m.Step = call.Scenario, 1
			}
			m.Timeout = call.Timeout
			m.StartAfter = call.startAfter
			m.PlannedDuration = -call.startAfter
			for _, stage := range call.Stages {
				m.PlannedDuration += stage.Duration
			}
			if call.Dataset != nil {
				m.Dataset = e.datasetReport(call.rowKey(), call.Dataset, len(call.Payloads))
			}
			if call.Template != nil {
				m.Templates = e.templatesReport(call)
			}
			m.RPSLow, m.RPSHigh = ratesOver(call.Stages, max(e.opts.Warmup, call.startAfter), math.MaxInt64)
			if m.SilentFrom != nil {
				m.SilentPlannedLow, m.SilentPlannedHigh = ratesInWindow(call.Stages, *m.SilentFrom)
			}
		}
	}

	return report
}

// runCount is what a dataset or templated row had counted when its run ended.
type runCount struct {
	handed int
	// distinct and most are those of a chooser; 0 without one.
	distinct, most int
}

// countOf is what counter has counted now.
func countOf(counter *RecordCounter) runCount {
	count := runCount{handed: counter.Handed()}
	if counter != nil && counter.choice != nil {
		count.distinct = int(counter.choice.distinct.Load())
		count.most = int(counter.choice.most.Load())
	}

	return count
}

// datasetReport is how the call or step of row key used its file of n records,
// from S at the end of this run: the requests (for a step, iterations) handed
// out in the process to that moment, warm-up included. While the run is on, S
// is the counter's now.
func (e *Engine) datasetReport(key string, ref *DatasetRef, n int) *DatasetReport {
	count := countOf(ref.Counter)
	if ended := e.handed.Load(); ended != nil {
		count = (*ended)[key]
	}
	s := count.handed

	report := &DatasetReport{File: ref.File, SHA256: ref.SHA256, Records: n, Used: min(s, n)}
	if n > 0 {
		report.UsedMax = (s + n - 1) / n
	}
	report.Once = ref.Once
	switch {
	case ref.Counter.choice != nil:
		// An order walks the file, so S tells how far it got; a draw does not.
		report.Choice, report.Seed = ref.Counter.choice.name, ref.Counter.choice.seed
		report.Draws, report.Used, report.UsedMax = s, count.distinct, count.most
	case ref.Counter.shuffle != nil:
		report.Random, report.Seed = true, ref.Counter.shuffle.seed
	}

	return report
}

// templatesReport is how call used its templates: its seq at the end of this
// run, as for a dataset's S.
func (e *Engine) templatesReport(call Call) *TemplatesReport {
	n := call.Template.Counter.Handed()
	if ended := e.handed.Load(); ended != nil {
		n = (*ended)[call.rowKey()].handed
	}

	return &TemplatesReport{Placeholders: call.Template.Placeholders, LastSeq: uint64(n)} //nolint:gosec // n is Handed(), or a copy of it at the end: a count from zero, never negative
}

// noteHanded keeps each dataset and templated call's count at the end of the run.
func (e *Engine) noteHanded() {
	ended := make(map[string]runCount)

	for _, call := range e.opts.Calls {
		switch {
		case call.Dataset != nil:
			ended[call.rowKey()] = countOf(call.Dataset.Counter)
		case call.Template != nil:
			ended[call.rowKey()] = runCount{handed: call.Template.Counter.Handed()}
		}

		for k := range call.Next {
			if ref := call.Next[k].Dataset; ref != nil {
				ended[call.Next[k].rowKey()] = countOf(ref.Counter)
			}
		}
	}

	e.handed.Store(&ended)
}

// connections is what the sender says about its connections, with the engine's
// count of what each of several carried joined in. Nil when the sender tells
// nothing and has one connection.
func (e *Engine) connections() *Connections {
	var (
		conns Connections
		known bool
	)

	if r, ok := e.opts.Sender.(ConnectionReporter); ok {
		conns, known = r.Connections()
	}

	counts := e.stats.LinkCounts()
	if counts == nil {
		if known {
			return &conns
		}

		return nil
	}

	if !known {
		// A sender that cannot vouch for its handshakes, such as one with
		// credentials of the caller's, still has these connections: they are
		// shown with no limit, which was not read.
		conns = Connections{Open: len(e.links)}

		for _, addr := range e.links {
			if !slices.Contains(conns.Resolved, addr) {
				conns.Resolved = append(conns.Resolved, addr)
			}
		}
	}

	// Never the sender's own slice: the engine adds its counts to a copy.
	each := make([]LinkReport, len(counts))
	if len(conns.Each) == len(counts) {
		copy(each, conns.Each)
	}

	for i, c := range counts {
		if each[i].Address == "" {
			each[i].Address = e.links[i]
		}

		each[i].Calls, each[i].Failed, each[i].StreamWaited, each[i].P99 = c.Calls, c.Failed, c.StreamWaited, c.P99
		each[i].NotSentStream = c.NotSentStream
	}

	conns.Each = each

	return &conns
}

// ScheduledAfter counts the ticks the schedule of stages places at or after
// warmup: the calls the run measures.
func ScheduledAfter(stages []Stage, warmup time.Duration) int {
	var at time.Duration
	n := 0
	for _, stage := range stages {
		var cutoff time.Duration
		if warmup > at {
			cutoff = warmup - at
		}
		count := stage.ticksAfter(cutoff)
		if count > math.MaxInt-n {
			return math.MaxInt
		}
		n += count
		at += stage.Duration
	}

	return n
}

// ratesOver is the lowest and highest planned rate of the stages that overlap
// [from, to). Of a ramp it counts the rate at the two ends of the overlap, not
// the whole range of the stage: the whole number below the lower one and the
// whole number above the higher. A window at or past the plan's end gives 0, 0,
// which a config cannot ask for (warmup < duration), a library caller can.
func ratesOver(stages []Stage, from, to time.Duration) (low, high int) {
	var at time.Duration

	first := true
	for _, stage := range stages {
		start, end := at, at+stage.Duration
		at = end
		if end <= from || start >= to {
			continue
		}

		floorIn, ceilIn := stage.rateBounds(max(start, from) - start)
		floorOut, ceilOut := stage.rateBounds(min(end, to) - start)
		lo, hi := min(floorIn, floorOut), max(ceilIn, ceilOut)
		if first {
			low, high, first = lo, hi, false

			continue
		}
		low, high = min(low, lo), max(high, hi)
	}

	return low, high
}

// ratesInWindow is the lowest and highest planned rate of the stages that
// overlap second max(0, from-1); 0, 0 when none does or their rate is 0.
func ratesInWindow(stages []Stage, from int) (low, high int) {
	second := time.Duration(max(0, from-1)) * time.Second
	return ratesOver(stages, second, second+time.Second)
}

// Run executes the plan once; an Engine is not reused. Cancelling ctx aborts
// the run, Stop ends it gently.
func (e *Engine) Run(ctx context.Context) (runErr error) {
	if e.recovery != nil {
		defer func() {
			natural := runErr == nil && !e.incomplete.Load() && !isStopped(e.stopped) && e.stats.recoveryPlanWalked()
			e.recovery.finish(runErr != nil, natural)
		}()
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	requests := make(chan Request, e.opts.MaxInFlight)
	var results chan Result
	var sampled chan sampledResult
	if e.slowest == nil {
		results = make(chan Result, e.opts.MaxInFlight)
	} else {
		sampled = make(chan sampledResult, e.opts.MaxInFlight)
	}

	methods := make([]string, 0, len(e.opts.Calls))
	for i := range e.opts.Calls {
		call := &e.opts.Calls[i]
		methods = append(methods, call.rowKey())
		e.stats.setMethodStages(call.rowKey(), call.Stages)

		if call.Scenario != "" {
			steps := make([]string, 0, len(call.Next)+1)
			steps = append(steps, call.rowKey())
			for k := range call.Next {
				steps = append(steps, call.Next[k].rowKey())
			}
			methods = append(methods, steps[1:]...)
			e.stats.setScenario(call.Scenario, steps)
		}
		if call.Profile {
			key := call.rowKey()
			if call.Scenario != "" {
				key = call.Scenario
			}
			e.stats.setProfile(i+1, key, call.Stages)
		}
	}
	if e.opts.Windows {
		e.stats.SetWindows(max(0, e.plannedDuration()-e.opts.Warmup))
		for _, call := range e.opts.Calls {
			var planned time.Duration
			for _, stage := range call.Stages {
				planned += stage.Duration
			}
			e.stats.setMethodPlan(call.rowKey(), max(0, planned-e.opts.Warmup))
		}

		// The memory cap: only the eight methods with the highest planned rate
		// carry windows; a scenario step shares its scenario call's rate. Ties
		// keep config order. Below the cap nobody is cut and nothing is noted.
		rates := e.targetRates()
		for _, call := range e.opts.Calls {
			if call.Scenario == "" {
				continue
			}
			for k := range call.Next {
				rates[call.Next[k].rowKey()] = rates[call.rowKey()]
			}
		}
		if len(methods) > 8 {
			keep, omitted := topWindowed(methods, rates, windowsCap)
			e.stats.setWindowCap(keep, omitted)
		}
	}
	e.stats.Reserve(e.timelineSpan(), methods...)
	// Measured before moment zero: on a coarse clock it takes milliseconds.
	dispatcher := newDispatcher(e.opts.Calls, e.opts.ClockStep)
	e.notExact = dispatcher.notExact
	e.startedAt = time.Now()
	dispatcher.start = e.startedAt
	e.stats.Start(e.startedAt, e.opts.Warmup)
	// Nothing is scheduled past the plan, so rates never divide by more than
	// it; a stop reports an earlier moment below.
	e.stats.EndSending(e.startedAt.Add(e.plannedDuration()))

	scheduleCtx, stopScheduling := context.WithCancel(runCtx)
	defer stopScheduling()

	// Wait for the settled sending-end watcher solely for optional analytics.
	// The ordinary rate/time accounting and watcher itself keep their existing
	// semantics. No channel allocation if recovery is disabled.
	var sendingDone chan struct{}
	if e.recovery != nil {
		sendingDone = make(chan struct{})
	}
	go func() {
		if sendingDone != nil {
			defer close(sendingDone)
		}
		select {
		case <-e.stopped:
			e.stats.EndSending(time.Now())
			stopScheduling()
		case <-scheduleCtx.Done():
			e.stats.EndSending(time.Now())
		}
	}()

	var (
		schedulers  sync.WaitGroup
		scheduleMu  sync.Mutex
		scheduleErr error
	)

	schedulers.Go(func() {
		err := dispatcher.Run(scheduleCtx, requests)
		if err == nil {
			e.stats.planWalked()
		}
		if over := (*SeqOverflowError)(nil); errors.As(err, &over) {
			// The next seq does not fit its field: the plan is cut short, calls
			// in flight finish, and the run still reports what went out.
			e.seqOverflow.Store(&SeqOverflow{Method: over.Method, Limit: over.Limit, LimitAt: over.LimitAt})
			e.incomplete.Store(true)
			stopScheduling()
			scheduleMu.Lock()
			scheduleErr = err
			scheduleMu.Unlock()

			return
		}
		if spent := (*DatasetExhaustedError)(nil); errors.As(err, &spent) {
			// A file ran out: the plan is cut short like a Stop, calls in flight finish.
			e.exhausted.Store(&DatasetExhausted{Method: spent.Method, File: spent.File})
			e.incomplete.Store(true)
			stopScheduling()

			return
		}
		if err != nil && ctx.Err() == nil && isStopped(e.stopped) {
			// Stopped by Stop, not by a failure: the plan was cut short.
			e.incomplete.Store(true)
			return
		}
		if err != nil {
			scheduleMu.Lock()
			scheduleErr = err
			scheduleMu.Unlock()
		}
	})

	go func() {
		schedulers.Wait()
		close(requests)
	}()

	var collector sync.WaitGroup
	var sendErr error
	if sampled == nil {
		if e.recovery == nil {
			collector.Go(func() { e.collect(results) })
		} else {
			collector.Go(func() { e.collectRecovery(results) })
		}
		sendErr = e.pool.Run(runCtx, requests, results)
	} else {
		if e.recovery == nil {
			collector.Go(func() { e.collectSampled(sampled) })
		} else {
			collector.Go(func() { e.collectSampledRecovery(sampled) })
		}
		sendErr = e.pool.runSampled(runCtx, requests, sampled)
	}
	cancel()

	// The dispatcher has handed out its last request once it returns; S is read
	// then, not while it may still move.
	schedulers.Wait()
	if sendingDone != nil {
		<-sendingDone
	}
	e.noteHanded()

	if sampled == nil {
		close(results)
	} else {
		close(sampled)
	}
	collector.Wait()

	e.stats.Finish(time.Now())

	if ctx.Err() != nil {
		e.incomplete.Store(true)
	}

	if capErr := (*InFlightCapError)(nil); errors.As(sendErr, &capErr) {
		e.capHit.Store(capErr)
		e.incomplete.Store(true)
	}

	if sendErr != nil {
		return sendErr
	}

	scheduleMu.Lock()
	defer scheduleMu.Unlock()

	return scheduleErr
}

func isStopped(stopped <-chan struct{}) bool {
	select {
	case <-stopped:
		return true
	default:
		return false
	}
}
