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

package cli

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// JSONSchemaVersion changes only with a major version, when a field is renamed,
// removed or changes type. Added fields and added enum values keep it. testdata/schema_v1.txt is the
// schema it names.
const JSONSchemaVersion = 1

// Outcomes of a run as JSON names them; each matches one exit code.
const (
	OutcomeComplete   = "complete"
	OutcomeInvalid    = "invalid"
	OutcomeIncomplete = "incomplete"
)

// reasonThresholdsUndecided is the invalid reason of a run whose own pass:
// limits could not be decided; leettest compare does not count it.
const reasonThresholdsUndecided = "thresholds_undecided"

// JSONRun is what the JSON report needs beyond the engine's report.
type JSONRun struct {
	Target    string
	Name      string
	Version   string
	Outcome   string
	StartedAt time.Time
	Run       RunReport
}

// JSONReport is the report as --output json writes it. A pointer is the only
// thing that may be null: a value the run did not produce, never a zero that
// could pass for a measurement. Durations are whole microseconds.
type JSONReport struct {
	SchemaVersion int `json:"schema_version"`
	// Mode is "run" here; a breaking-point search writes "breakpoint" and
	// another object (BreakpointReport).
	Mode            string `json:"mode"`
	LeetTestVersion string `json:"leettest_version"`
	Target          string `json:"target"`
	// Name is what the run is called: the config's name, else the one
	// service, else the config file's name (ServiceLabel). Always a string.
	Name string `json:"name"`
	// MethodsSource is where the methods came from: reflection, proto or
	// protoset; null when the run resolved none (-fake).
	MethodsSource *string `json:"methods_source"`
	Outcome       string  `json:"outcome"`
	// InvalidReasons are why the run is invalid: in_flight_cap, nothing_measured,
	// clock_step, thresholds_undecided.
	InvalidReasons []string `json:"invalid_reasons"`
	// WindowsOmitted names the methods the windows cap cut; [] when none.
	WindowsOmitted []string `json:"windows_omitted"`
	// TailWaitCause is the client-side wait that set the tail: generator, stream
	// or connection; null without that verdict.
	TailWaitCause *string `json:"tail_wait_cause"`
	// GeneratorLimit is the limit of its own the generator hit when the run is
	// invalid for generator_late (GeneratorLimit): gomaxprocs, cpu_quota, cpu,
	// schedule or unknown; null for any other run.
	GeneratorLimit *string `json:"generator_limit"`
	// StopReason is who ended the run before its end of its own accord:
	// "error_spike" when load.stop_on_errors did; null otherwise. Stop says
	// where and on what numbers, and is null with it.
	StopReason *string   `json:"stop_reason"`
	Stop       *jsonStop `json:"stop"`
	// SeqOverflow is set with stop_reason "seq_overflow": the call and the
	// largest seq its field holds; null otherwise.
	SeqOverflow *jsonSeqOverflow `json:"seq_overflow"`
	// ClockStepNS is the host clock step: every latency and wait is +/- it.
	ClockStepNS int64  `json:"clock_step_ns"`
	StartedAt   string `json:"started_at"`
	DurationUS  int64  `json:"duration_us"`
	PlannedUS   int64  `json:"planned_us"`
	WarmupUS    int64  `json:"warmup_us"`
	// Settings echo what the run was started with, as configured.
	Settings jsonSettings `json:"settings"`
	// MetadataRefresh is what the refresh of app.metadata did; null without one.
	// A step inside a search carries null: the search has the object.
	MetadataRefresh *jsonMetadataRefresh `json:"metadata_refresh"`
	// Passport is the config and the machine of the run, at the top of a run's
	// report; a step inside a search has none and the key is left out.
	Passport          *jsonPassport   `json:"passport,omitempty"`
	Sent              int             `json:"sent"`
	Failed            int             `json:"failed"`
	Aborted           int             `json:"aborted"`
	NotSent           int             `json:"not_sent"`
	NotSentGenerator  int             `json:"not_sent_generator"`
	NotSentStream     int             `json:"not_sent_stream"`
	NotSentConnection int             `json:"not_sent_connection"`
	WarmupSent        int             `json:"warmup_sent"`
	WarmupFailed      int             `json:"warmup_failed"`
	WarmupNotSent     int             `json:"warmup_not_sent"`
	CapHit            *jsonCapHit     `json:"cap_hit"`
	StartLag          jsonStartLag    `json:"start_lag"`
	Schedule          jsonSchedule    `json:"schedule"`
	Connections       *jsonConns      `json:"connections"`
	ClientWaits       jsonClientWaits `json:"client_waits"`
	GeneratorCPU      *jsonGenCPU     `json:"generator_cpu"`
	// Traffic is null without a measured window.
	Traffic *jsonTraffic `json:"traffic"`
	Methods []jsonMethod `json:"methods"`
	// Scenarios is one entry per scenario of the run: the iteration as a unit,
	// next to the calls of its steps, which are in Methods. An empty array
	// without scenarios, never null.
	Scenarios []jsonScenario `json:"scenarios"`
	// Flows is one entry per flow: what went through each of its pools. Empty
	// for a run without flows.
	Flows     []jsonFlow      `json:"flows"`
	Unchecked []jsonUnchecked `json:"unchecked"`
	// Thresholds are the verdicts on the limits the config set, in its order;
	// null when it set none.
	Thresholds *[]jsonThreshold `json:"thresholds"`
	// Notes are the text report's notes: for people, and reworded freely.
	Notes []string `json:"notes"`
	// Recovery is optional final observation; saved readers ignore its shape.
	Recovery jsonRecovery `json:"recovery,omitzero"`
}

// jsonSettings is a run's configured settings: the cap and the connections
// as set, the warm-up and the ramp in whole microseconds.
type jsonSettings struct {
	Mode        string `json:"mode"`
	MaxInFlight int    `json:"max_in_flight"`
	Connections int    `json:"connections"`
	WarmupUS    int64  `json:"warmup_us"`
	RampUS      int64  `json:"ramp_us"`
	// Compression is "gzip" or null.
	Compression *string `json:"compression"`
	// StopOnErrors is load.stop_on_errors as written in the config ("5%",
	// "100%"), null when left out.
	StopOnErrors *string `json:"stop_on_errors"`
	// IdleTimeoutUS is app.idle_timeout in whole microseconds, null when left
	// out: 0 would read as a timeout of 0.
	IdleTimeoutUS *int64 `json:"idle_timeout_us"`
}

// settingsOf is the echo as JSON has it; nil, which nobody told, gives zeros
// and is never filled in from what the run measured.
func settingsOf(s *RunSettings) jsonSettings {
	if s == nil {
		return jsonSettings{}
	}

	out := jsonSettings{Mode: s.Mode, MaxInFlight: s.MaxInFlight, Connections: s.Connections, WarmupUS: micros(s.Warmup), RampUS: micros(s.Ramp), Compression: compressionOf(s.Compression), StopOnErrors: writtenLimit(s.StopOnErrors)}
	if s.IdleTimeout > 0 {
		us := micros(s.IdleTimeout)
		out.IdleTimeoutUS = &us
	}

	return out
}

// compressionOf is the configured compression, null for none.
func compressionOf(name string) *string {
	if name == "" {
		return nil
	}

	return &name
}

// jsonRequestBytes is the mean request body in bytes: the message and what
// went on the wire.
type jsonRequestBytes struct {
	Raw  float64 `json:"raw"`
	Wire float64 `json:"wire"`
}

// jsonTraffic is the message bodies the measured calls moved, in raw bits per
// second (the text report scales the unit, this does not): requests as they
// went out, replies of successful calls before decompression. Without HTTP/2
// frames, headers and TLS.
type jsonTraffic struct {
	SentBitsPerSecond     float64 `json:"sent_bits_per_second"`
	ReceivedBitsPerSecond float64 `json:"received_bits_per_second"`
}

// jsonWarmup is a method's warm-up measured apart from the run.
type jsonWarmup struct {
	Calls int           `json:"calls"`
	P50   *jsonQuantile `json:"p50"`
	// P99 is null while the warm-up has fewer observations than
	// metrics.MinCount(0.99).
	P99 *jsonQuantile `json:"p99"`
	// ResponseBytes is null when no warm-up call succeeded.
	ResponseBytes *float64 `json:"response_bytes"`
}

type jsonQuantile struct {
	US int64 `json:"us"`
	// NS is the value in whole nanoseconds, as the histogram holds it; US is
	// the same value truncated to microseconds.
	NS         int64 `json:"ns"`
	LowerBound bool  `json:"lower_bound"`
}

// UnmarshalJSON reads a quantile of a report written before `ns` existed as
// its microseconds in nanoseconds, never as 0 ns beside a nonzero `us`.
func (q *jsonQuantile) UnmarshalJSON(data []byte) error {
	var read struct {
		US         int64  `json:"us"`
		NS         *int64 `json:"ns"`
		LowerBound bool   `json:"lower_bound"`
	}
	if err := json.Unmarshal(data, &read); err != nil {
		return err
	}

	*q = jsonQuantile{US: read.US, LowerBound: read.LowerBound}
	if read.NS != nil {
		q.NS = *read.NS

		return nil
	}

	q.NS = min(read.US, math.MaxInt64/1000) * 1000

	return nil
}

type jsonCapHit struct {
	AtUS         int64 `json:"at_us"`
	Unsent       int   `json:"unsent"`
	OverDeadline int   `json:"over_deadline"`
}

type jsonStartLag struct {
	P99 *jsonQuantile `json:"p99"`
	Max *jsonQuantile `json:"max"`
}

// jsonSchedule says whether the generator waited to each call's moment
// exactly, and if not, why: the engine's reasons (no_precise_sleep,
// clock_step, gomaxprocs). Always present; the list is empty when exact.
type jsonSchedule struct {
	Exact           bool     `json:"exact"`
	NotExactReasons []string `json:"not_exact_reasons"`
}

type jsonConns struct {
	Open       int `json:"open"`
	Reconnects int `json:"reconnects"`
	// FirstLimit and LastLimit are the one connection's limits; with several
	// they are null, the limits are per connection.
	FirstLimit   *int `json:"first_limit"`
	LastLimit    *int `json:"last_limit"`
	LimitChanges int  `json:"limit_changes"`
	// Resolved is the addresses the target stands for; null with one
	// connection.
	Resolved *[]string `json:"resolved"`
	// InFlightLimit is the most calls the target lets the run have in flight:
	// the one connection's limit, or the sum of all of them; null while any
	// connection announced none.
	InFlightLimit *int `json:"in_flight_limit"`
	// PerConnection is one object per connection; null with one.
	PerConnection *[]jsonLink `json:"per_connection"`
	// ClosedIdleOurs, ClosedIdlePeer and ClosedBusy count how the connections
	// were closed (see CloseStats); PeerIdleMinUS is the shortest idle time of
	// the other side's closes, null while there was none. All null when the
	// sender does not count.
	ClosedIdleOurs *int   `json:"closed_idle_ours"`
	ClosedIdlePeer *int   `json:"closed_idle_peer"`
	ClosedBusy     *int   `json:"closed_busy"`
	PeerIdleMinUS  *int64 `json:"peer_idle_min_us"`
}

// jsonLink is one connection of several. Failed counts the calls that failed
// on it and those that never went out because it was not ready;
// StreamWaited and NotSentStream are the calls that waited for a stream and
// those that expired waiting.
type jsonLink struct {
	Address       string        `json:"address"`
	Calls         int           `json:"calls"`
	Failed        int           `json:"failed"`
	StreamWaited  int           `json:"stream_waited"`
	NotSentStream int           `json:"not_sent_stream"`
	P99           *jsonQuantile `json:"p99"`
	FirstLimit    *int          `json:"first_limit"`
	LastLimit     *int          `json:"last_limit"`
	LimitChanges  int           `json:"limit_changes"`
}

// limitsOf is a connection's first and last limit as JSON tells them: both
// null when it never announced one, the last null when only a change was seen.
func limitsOf(announced bool, first, last uint32, changes int) (firstLimit, lastLimit *int) {
	// 0 is a limit a target may announce: unannounced is null, not 0.
	if announced || changes > 0 {
		f, l := int(first), int(last)
		firstLimit = &f
		if announced {
			lastLimit = &l
		}
	}

	return firstLimit, lastLimit
}

type jsonLatency struct {
	Min *jsonQuantile `json:"min"`
	P50 *jsonQuantile `json:"p50"`
	P90 *jsonQuantile `json:"p90"`
	P95 *jsonQuantile `json:"p95"`
	P99 *jsonQuantile `json:"p99"`
	// P999 is null while the method has fewer observations than
	// metrics.MinCount(0.999).
	P999 *jsonQuantile `json:"p999"`
	Max  *jsonQuantile `json:"max"`
}

type jsonAnswers struct {
	Count int           `json:"count"`
	P50   *jsonQuantile `json:"p50"`
	P90   *jsonQuantile `json:"p90"`
	P95   *jsonQuantile `json:"p95"`
	P99   *jsonQuantile `json:"p99"`
	Max   *jsonQuantile `json:"max"`
}

type jsonCode struct {
	Code       string `json:"code"`
	Count      int    `json:"count"`
	FromTarget bool   `json:"from_target"`
}

// jsonDataset is how a call used its dataset file; the file as the config
// wrote it, and the counts of engine.DatasetReport.
type jsonDataset struct {
	File string `json:"file"`
	// SHA256 is the sha256 of the file as it is on disk, hex: what sha256sum prints.
	SHA256  string `json:"sha256"`
	Records int    `json:"records"`
	Used    int    `json:"used"`
	UsedMax int    `json:"used_max"`
	// Order is "file", "random", "weighted" or "zipf"; Seed the seed of an order
	// that draws, null for the file's.
	Order string  `json:"order"`
	Seed  *uint64 `json:"seed"`
	// Reuse is false when the call sends each record at most once.
	Reuse bool `json:"reuse"`
}

// jsonTemplates is how a call used its templates: the placeholders its data
// has (sorted) and the requests of the call handed to workers in the process,
// ramp and warm-up included.
type jsonTemplates struct {
	Placeholders []string `json:"placeholders"`
	LastSeq      uint64   `json:"last_seq"`
}

// jsonSeqOverflow is the call whose seq reached the limit of its field and
// ended the run, and that limit.
type jsonSeqOverflow struct {
	Method string `json:"method"`
	Limit  uint64 `json:"limit"`
}

// jsonExpectFailure lists a rule, never the configured or received value.
type jsonExpectFailure struct {
	Path     string `json:"path"`
	Operator string `json:"operator"`
	Count    int    `json:"count"`
}

// jsonStartAfter is output-only plan metadata. Compare never consumes it:
// schema-v1 readers previously ignored any value of this field. Do not retain
// or validate foreign values on input; the default marshaler still writes an
// exact integer (omitempty skips zero).
type jsonStartAfter int64

func (d *jsonStartAfter) UnmarshalJSON(_ []byte) error {
	*d = 0
	return nil
}

type jsonMethod struct {
	// Method is the row's key: the gRPC method, with the scenario and step
	// added when the method is in the run more than once. GRPCMethod is the
	// method the row called; Scenario and Step are null for a plain call.
	Method     string  `json:"method"`
	Scenario   *string `json:"scenario"`
	Step       *int    `json:"step"`
	GRPCMethod string  `json:"grpc_method"`
	// InvalidReason says the method measured nothing about load: request_error,
	// client_error, bad_response or mixed; null when it did.
	InvalidReason     *string        `json:"invalid_reason"`
	Sent              int            `json:"sent"`
	Failed            int            `json:"failed"`
	Aborted           int            `json:"aborted"`
	NotSent           int            `json:"not_sent"`
	NotSentGenerator  int            `json:"not_sent_generator"`
	NotSentStream     int            `json:"not_sent_stream"`
	NotSentConnection int            `json:"not_sent_connection"`
	WarmupSent        int            `json:"warmup_sent"`
	WarmupFailed      int            `json:"warmup_failed"`
	WarmupNotSent     int            `json:"warmup_not_sent"`
	RPS               *float64       `json:"rps"`
	TimeoutUS         int64          `json:"timeout_us"`
	PlannedRPSLow     int            `json:"planned_rps_low"`
	PlannedRPSHigh    int            `json:"planned_rps_high"`
	PlannedDurationUS int64          `json:"planned_duration_us"`
	StartAfterNS      jsonStartAfter `json:"start_after_ns,omitempty"`
	// RequestBytes is null without compression.
	RequestBytes *jsonRequestBytes `json:"request_bytes"`
	// ResponseBytes is the mean reply body of the measured successes, after
	// decompression; null when none succeeded.
	ResponseBytes *float64 `json:"response_bytes"`
	// Warmup is null when the warm-up left no observation.
	Warmup                *jsonWarmup         `json:"warmup"`
	Latency               jsonLatency         `json:"latency"`
	P99WithoutClientWaits *jsonQuantile       `json:"p99_without_client_waits"`
	Observations          int                 `json:"observations"`
	Censored              int                 `json:"censored"`
	InvalidLatencies      int                 `json:"invalid_latencies"`
	TimedOut              int                 `json:"timed_out"`
	TimedOutAfterWait     int                 `json:"timed_out_after_wait"`
	CutOff                int                 `json:"cut_off"`
	Unreachable           int                 `json:"unreachable"`
	Unclassified          int                 `json:"unclassified"`
	OutsideTimeline       int                 `json:"outside_timeline"`
	RequestError          jsonAnswers         `json:"request_error"`
	Overload              jsonAnswers         `json:"overload"`
	Failure               jsonAnswers         `json:"failure"`
	BadResponse           jsonAnswers         `json:"bad_response"`
	ExpectFailures        []jsonExpectFailure `json:"expect_failures,omitzero"`
	ClientError           int                 `json:"client_error"`
	FailureCodes          []jsonCode          `json:"failure_codes"`
	// ErrorSamples is {} on a row without examples, and without
	// -error-samples.
	ErrorSamples         map[string][]jsonErrorSample `json:"error_samples"`
	SlowestCalls         jsonSlowCalls                `json:"slowest_calls,omitzero"`
	SilentFromS          *int                         `json:"silent_from_s"`
	SilentSentRPS        *int                         `json:"silent_sent_rps"`
	SilentPlannedRPSLow  *int                         `json:"silent_planned_rps_low"`
	SilentPlannedRPSHigh *int                         `json:"silent_planned_rps_high"`
	LastAnswerAtUS       *int64                       `json:"last_answer_at_us"`
	Dataset              *jsonDataset                 `json:"dataset"`
	Templates            *jsonTemplates               `json:"templates"`
	Seconds              []jsonSecond                 `json:"seconds"`
	Windows              []jsonWindow                 `json:"windows"`
	// Profile is the row's call's load.calls[].stages; null without them.
	Profile *jsonProfile `json:"profile"`
}

// jsonScenario is one scenario: Iterations counts the iterations that ended,
// Categories splits them by how they ended and adds up to Iterations. Latency
// is from the tick to the end of the last step; Observations is the count
// behind it and Censored how many of those only have a lower bound.
type jsonScenario struct {
	Name         string               `json:"name"`
	Iterations   int                  `json:"iterations"`
	Categories   jsonScenarioOutcomes `json:"categories"`
	Latency      jsonScenarioLatency  `json:"latency"`
	Observations int                  `json:"observations"`
	Censored     int                  `json:"censored"`
	Steps        []jsonScenarioStep   `json:"steps"`
	// Profile is the optional stage breakdown of entire iterations.
	Profile *jsonScenarioProfile `json:"profile,omitzero"`
}

// jsonScenarioOutcomes holds the 11 contract names of the categories, each a
// count, zeros included.
type jsonScenarioOutcomes struct {
	Success      int `json:"success"`
	RequestError int `json:"request_error"`
	Overload     int `json:"overload"`
	Failure      int `json:"failure"`
	TimedOut     int `json:"timed_out"`
	CutOff       int `json:"cut_off"`
	Unreachable  int `json:"unreachable"`
	ClientError  int `json:"client_error"`
	BadResponse  int `json:"bad_response"`
	Aborted      int `json:"aborted"`
	Unclassified int `json:"unclassified"`
}

// jsonScenarioLatency is null where the percentile is not defined: p99 below
// the minimum count.
type jsonScenarioLatency struct {
	P50 *jsonQuantile `json:"p50"`
	P99 *jsonQuantile `json:"p99"`
}

// jsonScenarioStep is how far the iterations got at one step, in the engine's
// counters (engine.ScenarioStepReport).
type jsonScenarioStep struct {
	Method      string `json:"method"`
	Reached     int    `json:"reached"`
	FailedHere  int    `json:"failed_here"`
	AbortedHere int    `json:"aborted_here"`
	NotSentHere int    `json:"not_sent_here"`
	NotReached  int    `json:"not_reached"`
}

// jsonWindow is one time window of a method, counted from the end of the
// warm-up. P50US and P99US are null in a window without observations;
// P99Bound is true when the window's p99 is a lower bound (a censored
// observation reaches it). The numbers are display only.
type jsonWindow struct {
	StartUS  int64  `json:"start_us"`
	WidthUS  int64  `json:"width_us"`
	Sent     int    `json:"sent"`
	Failed   int    `json:"failed"`
	P50US    *int64 `json:"p50_us"`
	P99US    *int64 `json:"p99_us"`
	P99Bound bool   `json:"p99_bound"`
}

// jsonSecond counts each category under its Category.Name, but for success.
type jsonSecond struct {
	Warmup             bool  `json:"warmup"`
	Begun              int   `json:"begun"`
	Succeeded          int   `json:"succeeded"`
	Overload           int   `json:"overload"`
	Failure            int   `json:"failure"`
	ClientError        int   `json:"client_error"`
	BadResponse        int   `json:"bad_response"`
	RequestError       int   `json:"request_error"`
	TimedOut           int   `json:"timed_out"`
	NotSentGenerator   int   `json:"not_sent_generator"`
	NotSentStream      int   `json:"not_sent_stream"`
	NotSentConnection  int   `json:"not_sent_connection"`
	Unreachable        int   `json:"unreachable"`
	CutOff             int   `json:"cut_off"`
	Aborted            int   `json:"aborted"`
	Unclassified       int   `json:"unclassified"`
	InFlight           int   `json:"in_flight"`
	LagCalls           int   `json:"lag_calls"`
	LagSumUS           int64 `json:"lag_sum_us"`
	LagMaxUS           int64 `json:"lag_max_us"`
	ObservedCalls      int   `json:"observed_calls"`
	ObservedLagSumUS   int64 `json:"observed_lag_sum_us"`
	TransportWaitSumUS int64 `json:"transport_wait_sum_us"`
	ServiceTimeSumUS   int64 `json:"service_time_sum_us"`
	// PlannedRPS is the rate the plan offered, the mean over the second, to
	// three places so that the same number prints on every platform.
	// ScheduledSent and ScheduledFailed count the calls scheduled for this
	// second that went out and that failed: by the moment of scheduling, where
	// the category counters above are by the moment of finishing.
	PlannedRPS      float64 `json:"planned_rps"`
	ScheduledSent   int     `json:"scheduled_sent"`
	ScheduledFailed int     `json:"scheduled_failed"`
}

type jsonUnchecked struct {
	Method string `json:"method"`
	// Reason is for scripts: reflection_off or reflection_failed. Error is
	// for people and changes with grpc-go.
	Reason string `json:"reason"`
	Error  string `json:"error"`
}

// canonicalCodes are the gRPC codes as grpc/grpc doc/statuscodes.md names
// them, keyed by grpc-go's String.
var canonicalCodes = func() map[string]string {
	names := []string{
		"OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND",
		"ALREADY_EXISTS", "PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION",
		"ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED", "INTERNAL", "UNAVAILABLE", "DATA_LOSS",
		"UNAUTHENTICATED",
	}
	m := make(map[string]string, len(names))
	for i, name := range names {
		m[codes.Code(i).String()] = name
	}

	return m
}()

func micros(d time.Duration) int64 { return d.Microseconds() }

func quantile(q metrics.Quantile) *jsonQuantile {
	if !q.Defined {
		return nil
	}

	return &jsonQuantile{US: micros(q.Value), NS: q.Value.Nanoseconds(), LowerBound: !q.Exact}
}

func answers(r engine.RefusalLatency) jsonAnswers {
	return jsonAnswers{
		Count: r.Count, P50: quantile(r.P50), P90: quantile(r.P90), P95: quantile(r.P95),
		P99: quantile(r.P99), Max: quantile(r.Max),
	}
}

// NewJSONReport builds the JSON report of a finished run.
func NewJSONReport(run JSONRun) JSONReport {
	run.Run.Target = run.Target
	r := &run.Run.Report

	out := jsonRunFacts(run)
	out.StartLag = startLagJSON(r)
	out.Schedule = scheduleJSON(r.ScheduleNotExact)
	out.CapHit = capHitJSON(r.CapHit)
	out.Connections = connectionsOf(r.Connections, run.Run.Closes)
	out.Methods = methodsJSON(r.Methods, r.Warmup, out.Settings.Compression, r.SlowestCallsEnabled)
	out.Scenarios = scenariosJSON(r.Scenarios)
	addProfiles(out.Methods, out.Scenarios, r.Profiles)
	out.Flows = flowsJSON(run.Run.Flows)
	out.Notes = notesJSON(run.Run)
	out.InvalidReasons = invalidReasonsJSON(run.Run, out.Methods)
	out.WindowsOmitted = append([]string{}, run.Run.WindowsOmitted...)
	out.Unchecked = uncheckedJSON(run.Run.Unchecked)
	out.Recovery = recoveryJSON(run.Run)

	return out
}

func jsonRunFacts(run JSONRun) JSONReport {
	r := &run.Run.Report

	return JSONReport{
		SchemaVersion:     JSONSchemaVersion,
		Mode:              ModeRun,
		LeetTestVersion:   run.Version,
		Target:            run.Target,
		Name:              run.Name,
		MethodsSource:     run.Run.MethodsSource.kind(),
		Outcome:           run.Outcome,
		StartedAt:         run.StartedAt.UTC().Format(time.RFC3339Nano),
		DurationUS:        micros(r.Duration),
		PlannedUS:         micros(r.Planned),
		WarmupUS:          micros(r.Warmup),
		Settings:          settingsOf(run.Run.Settings),
		MetadataRefresh:   metadataRefreshJSON(run.Run.MetadataRefresh),
		Passport:          passportJSON(run.Run.Passport),
		Sent:              r.Sent,
		Failed:            r.Failed,
		Aborted:           r.Aborted,
		NotSent:           r.NotSent,
		NotSentGenerator:  r.NotSentGenerator,
		NotSentStream:     r.NotSentStream,
		NotSentConnection: r.NotSentConnection,
		WarmupSent:        r.WarmupSent,
		WarmupFailed:      r.WarmupFailed,
		WarmupNotSent:     r.WarmupNotSent,
		StopReason:        stopReasonJSON(run.Run),
		Stop:              stopJSON(run.Run.Stop, run.Run.StopPlanned),
		SeqOverflow:       seqOverflowJSON(r.SeqOverflow),
		TailWaitCause:     tailWaitCause(*r),
		GeneratorLimit:    generatorLimitJSON(run.Run),
		ClockStepNS:       int64(run.Run.ClockStep),
		ClientWaits: jsonClientWaits{
			GeneratorCalls: r.GeneratorCauseCalls, StreamCalls: r.StreamCauseCalls, ConnectionCalls: r.ConnectionCauseCalls,
			GeneratorTailCalls: r.GeneratorTailCalls, StreamTailCalls: r.StreamTailCalls, ConnectionTailCalls: r.ConnectionTailCalls,
		},
		GeneratorCPU: genCPUOf(run.Run.GeneratorCPU),
		Traffic:      trafficJSON(r.Traffic),
		Thresholds:   thresholdsJSON(run.Run.Thresholds),
	}
}

func trafficJSON(t *engine.Traffic) *jsonTraffic {
	if t == nil {
		return nil
	}

	return &jsonTraffic{SentBitsPerSecond: t.SentBitsPerSecond, ReceivedBitsPerSecond: t.ReceivedBitsPerSecond}
}

func warmupJSON(w *engine.WarmupReport) *jsonWarmup {
	if w == nil {
		return nil
	}

	return &jsonWarmup{Calls: w.Calls, P50: quantile(w.P50), P99: quantile(w.P99), ResponseBytes: w.ResponseBytes}
}

func startLagJSON(r *engine.Report) jsonStartLag {
	out := jsonStartLag{P99: quantile(startLagP99(*r))}
	// The maximum is exact, but there is none without a call.
	if r.StartLagP99.Defined {
		out.Max = &jsonQuantile{US: micros(r.StartLagMax), NS: r.StartLagMax.Nanoseconds()}
	}

	return out
}

func capHitJSON(c *engine.CapHit) *jsonCapHit {
	if c == nil {
		return nil
	}

	return &jsonCapHit{AtUS: micros(c.At), Unsent: c.Unsent, OverDeadline: c.OverDeadline}
}

func connectionsOf(c *engine.Connections, closes *CloseStats) *jsonConns {
	if c == nil {
		return nil
	}

	conns := &jsonConns{Open: c.Open, Reconnects: c.Reconnects, LimitChanges: c.LimitChanges}
	conns.ClosedIdleOurs, conns.ClosedIdlePeer, conns.ClosedBusy, conns.PeerIdleMinUS = closesFields(closes)

	if severalConnections(c) {
		resolved := append([]string{}, c.Resolved...)
		links := make([]jsonLink, len(c.Each))

		for i := range c.Each {
			l := &c.Each[i]
			links[i] = jsonLink{
				Address: l.Address, Calls: l.Calls, Failed: l.Failed, StreamWaited: l.StreamWaited,
				NotSentStream: l.NotSentStream, P99: quantile(l.P99), LimitChanges: l.LimitChanges,
			}
			links[i].FirstLimit, links[i].LastLimit = limitsOf(l.LimitAnnounced, l.FirstLimit, l.LastLimit, l.LimitChanges)
		}

		conns.Resolved, conns.PerConnection = &resolved, &links

		if c.InFlightAnnounced {
			limit := c.InFlightLimit
			conns.InFlightLimit = &limit
		}
	} else {
		conns.FirstLimit, conns.LastLimit = limitsOf(c.LimitAnnounced, c.FirstLimit, c.LastLimit, c.LimitChanges)
		conns.InFlightLimit = conns.LastLimit
	}

	return conns
}

func methodsJSON(methods []engine.MethodReport, warmup time.Duration, compression *string, slowestEnabled bool) []jsonMethod {
	out := make([]jsonMethod, 0, len(methods))
	for i := range methods {
		m := jsonMethodOf(&methods[i], warmup)
		if slowestEnabled {
			m.SlowestCalls = slowCallsJSON(methods[i].SlowestCalls)
		}
		// Without compression raw and wire are the same number: null.
		if b := methods[i].RequestBytes; b != nil && compression != nil {
			m.RequestBytes = &jsonRequestBytes{Raw: b.Raw, Wire: b.Wire}
		}
		out = append(out, m)
	}

	return out
}

func scenariosJSON(scenarios []engine.ScenarioReport) []jsonScenario {
	out := make([]jsonScenario, 0, len(scenarios))
	for i := range scenarios {
		s := &scenarios[i]
		by := s.ByCategory
		entry := jsonScenario{
			Name: s.Name, Iterations: s.Iterations,
			Categories: jsonScenarioOutcomes{
				Success: by[engine.CategorySuccess], RequestError: by[engine.CategoryClientFault],
				Overload: by[engine.CategoryOverload], Failure: by[engine.CategoryServerFault],
				TimedOut: by[engine.CategoryTimeout], CutOff: by[engine.CategoryCutOff],
				Unreachable: by[engine.CategoryUnreachable], ClientError: by[engine.CategoryClientError],
				BadResponse: by[engine.CategoryBadResponse], Aborted: by[engine.CategoryAborted],
				Unclassified: by[engine.CategoryUnknown],
			},
			Latency:      jsonScenarioLatency{P50: quantile(s.P50), P99: quantile(s.P99)},
			Observations: s.Latencies, Censored: s.Censored,
			Steps: make([]jsonScenarioStep, 0, len(s.Steps)),
		}
		for _, st := range s.Steps {
			entry.Steps = append(entry.Steps, jsonScenarioStep{
				Method: st.Method, Reached: st.Reached, FailedHere: st.FailedHere, AbortedHere: st.AbortedHere,
				NotSentHere: st.NotSentHere, NotReached: st.NotReached,
			})
		}
		out = append(out, entry)
	}

	return out
}

func notesJSON(run RunReport) []string {
	notes := runNotes(run)
	if note := uncheckedNote(run.Unchecked); note != "" {
		notes = append(notes, note)
	}
	// Notes read as the text report prints them.
	for i := range notes {
		notes[i] = asciiText(notes[i])
	}

	return notes
}

func invalidReasonsJSON(run RunReport, methods []jsonMethod) []string {
	out := make([]string, 0, 2)
	if run.CapHit != nil {
		out = append(out, "in_flight_cap")
	}
	for i := range methods {
		if methods[i].InvalidReason != nil {
			out = append(out, "nothing_measured")

			break
		}
	}
	if FlowsStarved(run) {
		out = append(out, "flow_starved")
	}
	if ClockTooCoarse(run) {
		out = append(out, "clock_step")
	}
	if GeneratorLate(run) {
		out = append(out, reasonGeneratorLate)
	}
	if thresholdsUndecided(run.Thresholds) {
		out = append(out, reasonThresholdsUndecided)
	}

	return out
}

func uncheckedJSON(unchecked []Unchecked) []jsonUnchecked {
	out := make([]jsonUnchecked, 0, len(unchecked))
	for _, u := range unchecked {
		reason := "reflection_failed"
		if errors.Is(u.Err, descriptor.ErrReflectionUnsupported) {
			reason = "reflection_off"
		}
		msg := ""
		if u.Err != nil {
			msg = u.Err.Error()
		}
		out = append(out, jsonUnchecked{Method: u.Method, Reason: reason, Error: msg})
	}

	return out
}

func expectFailuresJSON(failures []engine.ExpectFailure) []jsonExpectFailure {
	if failures == nil {
		return nil
	}
	out := make([]jsonExpectFailure, len(failures))
	for i, f := range failures {
		out[i] = jsonExpectFailure{Path: f.Path, Operator: f.Operator, Count: f.Count}
	}
	return out
}

func jsonMethodOf(m *engine.MethodReport, warmup time.Duration) jsonMethod {
	out := jsonMethod{
		Method: m.Method, GRPCMethod: m.GRPCMethod, InvalidReason: invalidReason(m), Sent: m.Sent, Failed: m.Failed, Aborted: m.Aborted,
		NotSent: m.NotSent, NotSentGenerator: m.NotSentGenerator, NotSentStream: m.NotSentStream,
		NotSentConnection: m.NotSentConnection,
		WarmupSent:        m.WarmupSent, WarmupFailed: m.WarmupFailed, WarmupNotSent: m.WarmupNotSent,
		TimeoutUS: micros(m.Timeout), PlannedRPSLow: m.RPSLow, PlannedRPSHigh: m.RPSHigh,
		PlannedDurationUS: micros(m.PlannedDuration), StartAfterNS: jsonStartAfter(m.StartAfter),
		ResponseBytes: m.ResponseBytes, Warmup: warmupJSON(m.Warmup),
		Latency: jsonLatency{
			Min: quantile(m.Min), P50: quantile(m.P50), P90: quantile(m.P90),
			P95: quantile(m.P95), P99: quantile(m.P99), P999: quantile(m.P999), Max: quantile(m.Max),
		},
		P99WithoutClientWaits: quantile(m.P99WithoutClientWaits),
		Observations:          m.Latencies, Censored: m.Censored, InvalidLatencies: m.Invalid,
		TimedOut: m.TimedOut, TimedOutAfterWait: m.TimedOutAfterWait,
		CutOff: m.CutOff, Unreachable: m.Unanswered, Unclassified: m.Unclassified,
		OutsideTimeline: m.OutsideTimeline,
		RequestError:    answers(m.Rejected), Overload: answers(m.Overload), Failure: answers(m.Failure),
		BadResponse: answers(m.BadResponse), ExpectFailures: expectFailuresJSON(m.ExpectFailures), ClientError: m.ClientError,
		FailureCodes: make([]jsonCode, 0, len(m.FailureCodes)),
		SilentFromS:  m.SilentFrom,
		Seconds:      make([]jsonSecond, 0, len(m.Seconds)),
		Windows:      make([]jsonWindow, 0, len(m.Windows)),
	}
	if m.Scenario != "" {
		out.Scenario, out.Step = &m.Scenario, &m.Step
	}
	// The rate belongs to a silence: none without one.
	if m.SilentFrom != nil {
		out.SilentSentRPS = &m.SentRPS
		// No stage in that second: unknown, which a 0 would hide.
		if m.SilentPlannedHigh > 0 {
			out.SilentPlannedRPSLow, out.SilentPlannedRPSHigh = &m.SilentPlannedLow, &m.SilentPlannedHigh
		}
	}
	// No call, no rate: a zero would read as a target that took none. NaN or
	// Inf would fail the whole encoding and leave stdout empty.
	if m.Sent > 0 && !math.IsNaN(m.RPS) && !math.IsInf(m.RPS, 0) {
		rps := m.RPS
		out.RPS = &rps
	}
	if m.LastAnswerAt != nil {
		at := micros(*m.LastAnswerAt)
		out.LastAnswerAtUS = &at
	}
	if d := m.Dataset; d != nil {
		out.Dataset = &jsonDataset{File: d.File, SHA256: d.SHA256, Records: d.Records, Used: d.Used, UsedMax: d.UsedMax, Order: "file", Reuse: !d.Once}
		if d.Random {
			out.Dataset.Order, out.Dataset.Seed = "random", &d.Seed
		}
		if d.Choice != "" {
			out.Dataset.Order, out.Dataset.Seed = d.Choice, &d.Seed
		}
	}
	if t := m.Templates; t != nil {
		out.Templates = &jsonTemplates{Placeholders: append([]string{}, t.Placeholders...), LastSeq: t.LastSeq}
	}
	for _, c := range m.FailureCodes {
		name, ok := canonicalCodes[c.Code]
		if !ok {
			name = c.Code
		}
		out.FailureCodes = append(out.FailureCodes, jsonCode{Code: name, Count: c.Count, FromTarget: c.FromTarget})
	}
	out.ErrorSamples = errorSamplesJSON(m.ErrorSamples)
	for i := range m.Seconds {
		s := &m.Seconds[i]
		out.Seconds = append(out.Seconds, jsonSecond{
			Warmup: time.Duration(i)*time.Second < warmup,
			Begun:  s.Begun, Succeeded: s.Succeeded, Overload: s.Overload, Failure: s.Failure,
			ClientError: s.ClientError, BadResponse: s.BadResponse, RequestError: s.RequestFailed,
			TimedOut: s.TimedOut, NotSentGenerator: s.NotSentGenerator, NotSentStream: s.NotSentStream,
			NotSentConnection: s.NotSentConnection, Unreachable: s.Unanswered, CutOff: s.CutOff,
			Aborted: s.Aborted, Unclassified: s.Unclassified, InFlight: s.InFlight,
			LagCalls: s.LagCalls, LagSumUS: micros(s.LagSum), LagMaxUS: micros(s.LagMax),
			ObservedCalls: s.ObservedCalls, ObservedLagSumUS: micros(s.ObservedLagSum),
			TransportWaitSumUS: micros(s.TransportWaitSum), ServiceTimeSumUS: micros(s.ServiceTimeSum),
			PlannedRPS: math.Round(s.PlannedRPS*1000) / 1000, ScheduledSent: s.ScheduledSent, ScheduledFailed: s.ScheduledFailed,
		})
	}
	for _, w := range m.Windows {
		out.Windows = append(out.Windows, jsonWindow{
			StartUS: micros(w.Start), WidthUS: micros(w.Width), Sent: w.Sent, Failed: w.Failed,
			P50US: windowQuantileUS(w.P50), P99US: windowQuantileUS(w.P99),
			P99Bound: w.P99.Defined && !w.P99.Exact,
		})
	}

	return out
}

// windowQuantileUS is a quantile's value in microseconds, null when the window
// has no observations for it.
func windowQuantileUS(q metrics.Quantile) *int64 {
	if !q.Defined {
		return nil
	}
	us := micros(q.Value)

	return &us
}

// WriteJSON writes the report as one JSON object and a newline.
func WriteJSON(w io.Writer, run JSONRun) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)

	return enc.Encode(NewJSONReport(run))
}

// jsonGenCPU is how much of the CPU available to the process the generator
// used. Share and each of Seconds are of all the available cores and may pass
// 1: time in system calls runs outside the Ps. A second no reading covers is
// null, never 0.
type jsonGenCPU struct {
	AvailableCores float64    `json:"available_cores"`
	Share          float64    `json:"share"`
	BusySeconds    int        `json:"busy_seconds"`
	FirstBusy      *int       `json:"first_busy_s"`
	Seconds        []*float64 `json:"seconds"`
}

func genCPUOf(g *GeneratorCPU) *jsonGenCPU {
	if g == nil {
		return nil
	}

	return &jsonGenCPU{
		AvailableCores: g.AvailableCores, Share: g.Share, BusySeconds: g.BusySeconds,
		FirstBusy: g.FirstBusy, Seconds: g.Seconds,
	}
}

// jsonClientWaits count the calls that waited over the floor for each cause,
// in all and among those that set each method's p99: the numbers tail_wait_cause
// ranks.
type jsonClientWaits struct {
	GeneratorCalls      int `json:"generator_calls"`
	StreamCalls         int `json:"stream_calls"`
	ConnectionCalls     int `json:"connection_calls"`
	GeneratorTailCalls  int `json:"generator_tail_calls"`
	StreamTailCalls     int `json:"stream_tail_calls"`
	ConnectionTailCalls int `json:"connection_tail_calls"`
}

// tailWaitCause is engine.Report.WaitVerdict's cause, as JSON names it.
func tailWaitCause(report engine.Report) *string {
	c, _, ok := report.WaitVerdict()
	if !ok {
		return nil
	}
	name := string(c)

	return &name
}

// invalidReason is why a method measured nothing about load, by the rule of
// invalidNote, or nil when it did.
func invalidReason(m *engine.MethodReport) *string {
	if invalidNote(m, "") == "" {
		return nil
	}
	reason := "mixed"
	switch m.Sent {
	case m.Rejected.Count:
		reason = "request_error"
	case m.ClientError:
		reason = "client_error"
	case m.BadResponse.Count:
		reason = "bad_response"
	}

	return &reason
}

// jsonFlow is the pools of one flow. The values that went through them are
// never in the report: only counts.
type jsonFlow struct {
	Name  string     `json:"name"`
	Pools []jsonPool `json:"pools"`
}

type jsonPool struct {
	Name       string `json:"name"`
	MaxRecords int    `json:"max_records"`
	Consume    bool   `json:"consume"`
	// Put is the records put in; Taken the records given out; Replaced the
	// records pushed out by newer ones when the pool was full; Empty the ticks
	// of a part that found too few records and sent nothing; Peak the most the
	// pool held at once.
	Put      int `json:"put"`
	Taken    int `json:"taken"`
	Replaced int `json:"replaced"`
	Empty    int `json:"empty"`
	Peak     int `json:"peak"`
}

func flowsJSON(flows []FlowReport) []jsonFlow {
	if len(flows) == 0 {
		return []jsonFlow{}
	}

	out := make([]jsonFlow, len(flows))

	for i, flow := range flows {
		out[i] = jsonFlow{Name: flow.Name, Pools: make([]jsonPool, len(flow.Pools))}

		for k, p := range flow.Pools {
			out[i].Pools[k] = jsonPool{
				Name: p.Name, MaxRecords: p.Max, Consume: p.Consume,
				Put: p.Put, Taken: p.Taken, Replaced: p.Displaced, Empty: p.Empty, Peak: p.Peak,
			}
		}
	}

	return out
}
