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

package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

var (
	ErrInvalidIP           = errors.New("got empty IP")
	ErrInvalidPort         = errors.New("got invalid port")
	ErrNoCalls             = errors.New("no calls configured")
	ErrInvalidMethod       = errors.New("method must look like package.Service/Method")
	ErrInvalidRPS          = errors.New("rps must be positive")
	ErrInvalidDuration     = errors.New("duration must be positive")
	ErrInvalidWarmup       = errors.New("warmup must not be negative")
	ErrInvalidRamp         = errors.New("ramp must not be negative")
	ErrEmptyName           = errors.New("name must not be empty: leave it out to use the service or file name")
	ErrDuplicateMethod     = errors.New("a report name is used twice")
	ErrFractionalRPS       = errors.New("rps must be a whole number of requests")
	ErrWarmupCoversTheCall = errors.New("warmup must be shorter than the call: otherwise nothing of it is measured")
	ErrInvalidMetadata     = errors.New("invalid metadata")
	ErrTLSFilesWithoutTLS  = errors.New("ca, cert, key and server_name need TLS: remove them or set app.tls: true")
	ErrCertWithoutKey      = errors.New("cert and key go together: set both or neither")
	ErrInvalidTimeout      = errors.New("timeout must be positive: without one, requests to a hung target pile up until the in-flight cap ends the run")
	ErrDataAndDataset      = errors.New("data and dataset are both set; use one")
	ErrEmptyDatasetPath    = errors.New("dataset must be the path of a file")
	// ErrTimeoutTooLong is a timeout of 1h or more: the histogram keeps no longer latency.
	ErrTimeoutTooLong = errors.New("the histogram keeps no longer latency")
	// ErrDatasetOrder is a dataset_order that is not one of the orders below.
	ErrDatasetOrder = errors.New("dataset_order must be file, random, weighted or zipf")
	// ErrOrderWithoutDataset is dataset_order or dataset_seed on a call without a dataset.
	ErrOrderWithoutDataset = errors.New("dataset_order and dataset_seed need a dataset")
	// ErrSeedWithoutRandom is dataset_seed without dataset_order: random.
	ErrSeedWithoutRandom = errors.New("dataset_seed needs dataset_order: random")
	// ErrDatasetSeed is a dataset_seed outside 0 to 2^53-1.
	ErrDatasetSeed = errors.New("dataset_seed must be a whole number from 0 to 9007199254740991")
	// ErrDatasetReuse is a dataset_reuse that is not true or false.
	ErrDatasetReuse = errors.New("dataset_reuse must be true or false")
	// ErrReuseWithoutDataset is dataset_reuse on a call without a dataset.
	ErrReuseWithoutDataset = errors.New("dataset_reuse needs a dataset")
	// ErrDatasetWeights is dataset_weights written as none, or a list that is
	// not one weight per record: a wrong length, a value that is not a whole
	// number, a negative one, or a sum that is not between 1 and 2^53-1.
	ErrDatasetWeights = errors.New("dataset_weights must be one whole number from 0 to 9007199254740991 per record, at least one of them above 0")
	// ErrWeightsWithoutWeighted is dataset_weights without dataset_order: weighted.
	ErrWeightsWithoutWeighted = errors.New("dataset_weights needs dataset_order: weighted")
	// ErrWeightedNeedsWeights is dataset_order: weighted without dataset_weights.
	ErrWeightedNeedsWeights = errors.New("dataset_order: weighted needs dataset_weights")
	// ErrChoiceWithoutReuse is weighted or zipf with dataset_reuse: false: both
	// draw with replacement, so a record can go out twice by design.
	ErrChoiceWithoutReuse = errors.New("dataset_order: weighted and zipf need dataset_reuse left out or true")
	// ErrStepChoice was returned for weighted or zipf on a scenario step.
	//
	// Deprecated: scenario steps now support both orders.
	ErrStepChoice = fmt.Errorf("%w: dataset_order: weighted and zipf are not supported in a step yet", ErrScenario)
	// ErrDuplicateAnchor is a YAML anchor name defined twice in the config.
	ErrDuplicateAnchor = errors.New("anchor is already defined")
	// ErrBreakpoint is a breakpoint section that cannot run as written.
	ErrBreakpoint = errors.New("invalid breakpoint")
	// ErrShortFirstStep is a search whose first step measures fewer calls than
	// a p99 needs: it is also an ErrBreakpoint.
	ErrShortFirstStep = errors.New("the first step measures too few calls for a p99")
	// ErrThreshold is a pass section that cannot be judged as written.
	ErrThreshold              = errors.New("invalid pass")
	ErrInvalidMaxResponseSize = errors.New("max_response_size must be a positive size below 2GiB with a unit: B, KB, MB, GB, KiB, MiB or GiB")
	// ErrInvalidConnections is app.connections outside 1 to 256 or not a whole
	// number.
	ErrInvalidConnections = errors.New("app.connections must be a whole number from 1 to 256")
	// ErrInvalidCompression is app.compression with a value but gzip.
	ErrInvalidCompression = errors.New("app.compression must be gzip, or left out")
	// ErrInvalidAuthority is an app.authority that cannot be an HTTP/2
	// :authority: not a host, nor a host with a port. The message names the key
	// and never prints the value.
	ErrInvalidAuthority = errors.New("invalid app.authority: must be a host name, an IPv4 or a bracketed IPv6 address, optionally with a port")
	// ErrAuthorityNeedsServerName is an app.authority under TLS without an
	// explicit app.server_name: which certificate to trust stays server_name's
	// decision and is never taken from the route.
	ErrAuthorityNeedsServerName = errors.New("app.authority needs app.server_name when TLS is on: the certificate is checked against server_name alone")
	// ErrProtoSource is app.proto or app.protoset that cannot be used as written.
	ErrProtoSource = errors.New("invalid proto source")
	// ErrInvalidLabel is a label that breaks the rules of CheckLabel or is not a string.
	ErrInvalidLabel = errors.New("invalid label")
	// ErrInvalidMode is app.mode with a value but local or real, or with none.
	ErrInvalidMode = errors.New("app.mode must be local or real, or left out")
	// ErrRealNeedsRamp is app.mode: real without load.ramp.
	ErrRealNeedsRamp = errors.New("app.mode: real needs load.ramp (a ramp from 0 to rps), e.g. load.ramp: 30s")
	// ErrInvalidHistogramsFile is an app.histograms_file with no value.
	ErrInvalidHistogramsFile = errors.New("invalid app.histograms_file")
	// ErrInvalidMetadataRefresh is an app.metadata_refresh below 1s, with no
	// value, or with no ${file:PATH} in app.metadata to read again.
	ErrInvalidMetadataRefresh = errors.New("invalid app.metadata_refresh")
	// ErrInvalidDNSRefresh is an app.dns_refresh_interval that is negative,
	// has no value, or asks for a refresh the sender cannot do: one connection,
	// an IP literal or a target with a scheme. Zero disables it.
	ErrInvalidDNSRefresh = errors.New("invalid app.dns_refresh_interval")
	// ErrInvalidKeepalive is an app.keepalive block that cannot run as written:
	// no time, a nonpositive duration, or a time below max(10s, server_min_time).
	ErrInvalidKeepalive = errors.New("invalid app.keepalive")
	// ErrInvalidStopOnErrors is a load.stop_on_errors that is not a percent
	// above 0 and up to 100, or has no value.
	ErrInvalidStopOnErrors = errors.New("invalid load.stop_on_errors")
	// ErrStopWithSearch is load.stop_on_errors beside load.breakpoint: the
	// search has its own limit, breakpoint.errors_limit.
	ErrStopWithSearch = errors.New("load.stop_on_errors and load.breakpoint do not go together: the search stops by breakpoint.errors_limit")
	// ErrRealNeedsStop is app.mode: real without load.stop_on_errors.
	ErrRealNeedsStop = errors.New("app.mode: real needs load.stop_on_errors (the run stops when failures pass this share), e.g. load.stop_on_errors: 5%")
	// ErrScenario is a scenario or steps key that cannot run as written.
	ErrScenario = errors.New("invalid scenario")
)

// errSearchNeedsRamp is ErrRealNeedsRamp for a search: the same error to
// errors.Is, the text names breakpoint.from as the rate the ramp reaches.
type errSearchNeedsRamp struct{}

func (errSearchNeedsRamp) Error() string {
	return "app.mode: real needs load.ramp (a ramp from 0 to breakpoint.from), e.g. load.ramp: 30s"
}

func (errSearchNeedsRamp) Unwrap() error { return ErrRealNeedsRamp }

// errShortFirstStep is ErrShortFirstStep with its numbers; to errors.Is it is
// an ErrBreakpoint too.
type errShortFirstStep struct{ calls, need int64 }

func (e errShortFirstStep) Error() string {
	return fmt.Sprintf("%s: the first step measures %d calls, a p99 needs %d: raise from, hold or lower settle",
		ErrBreakpoint, e.calls, e.need)
}

func (errShortFirstStep) Unwrap() []error { return []error{ErrShortFirstStep, ErrBreakpoint} }

// The values of app.mode. Left out, a config is local.
const (
	ModeLocal = "local"
	ModeReal  = "real"
)

type MasterConfig struct {
	// Name is what the header calls the run; nil leaves it to the service or file.
	Name *string `yaml:"name"`
	// RawLabels is labels as written. A value that is not a string is an error
	// and not a string made of it: 1.10 would come out as 1.1.
	RawLabels map[string]any `yaml:"labels"`
	// Labels are the checked labels; empty without any.
	Labels map[string]string `yaml:"-"`
	// SHA256 is the sha256 of the config's bytes as Parse got them, hex.
	SHA256 string `yaml:"-"`
	App    App    `yaml:"app"`
	Load   Load   `yaml:"load"`
	// Export turns on the exporters; nil is none.
	Export *Export `yaml:"export"`
}

type App struct {
	Target  ConnectionStringTarget `yaml:"target"`
	Address ConnectionString       `yaml:"-"`
	TLS     *bool                  `yaml:"tls"`
	UseTLS  bool                   `yaml:"-"`
	// RequestID generates an x-request-id header for every workload call.
	RequestID bool `yaml:"request_id"`
	// CA is a PEM file of certificates that verify the target instead of the
	// system pool. Cert and Key are a PEM client certificate and its key for a
	// target that asks for one. LoadFile makes relative paths relative to the
	// config file; Parse keeps them as written.
	CA   string `yaml:"ca"`
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
	// ServerName is the name the target's certificate is checked against and
	// sent as SNI, for a target reached by an address its certificate does not
	// name. It changes nothing else: :authority stays the address, or Authority.
	ServerName string `yaml:"server_name"`
	// Authority replaces the HTTP/2 :authority of every call, so an ingress can
	// route on a hostname the address does not carry. It changes nothing else:
	// the address dialed, the name SNI checks and the count of connections
	// stay as they are. Empty leaves :authority the address's host. Under TLS
	// it is allowed only together with ServerName, which alone decides which
	// certificate is trusted.
	Authority string `yaml:"authority"`
	// RawMetadata is the field as written. Metadata is what every call
	// carries: keys lowercased, ${NAME} replaced from the environment; nil
	// when there is none. Of a "-bin" key it holds the decoded bytes of its
	// Base64. A header with a ${file:PATH} is not in it: its value
	// is known only when the file is read, by ReadMetadata.
	RawMetadata map[string]string `yaml:"metadata"`
	fileHeaders []fileHeader
	// RawMetadataRefresh is app.metadata_refresh as written, nil when it was
	// left out. MetadataRefresh is how often every ${file:PATH} of app.metadata
	// is read again during the run, at least 1s; 0 reads each file once at the
	// start.
	// HistogramsFile is app.histograms_file: a new file the run's histograms
	// are saved to, as -histograms-file does; empty when not asked for.
	// LoadFile makes it relative to the config file.
	HistogramsFile     string         `yaml:"histograms_file"`
	RawMetadataRefresh *time.Duration `yaml:"metadata_refresh"`
	MetadataRefresh    time.Duration  `yaml:"-"`
	// RawIdleTimeout is app.idle_timeout as written, nil when it was left out.
	// IdleTimeout is how long a connection may have no call on it before the
	// client closes it, at least 1s; 0 is grpc-go's own 30 minutes.
	RawIdleTimeout *time.Duration `yaml:"idle_timeout"`
	IdleTimeout    time.Duration  `yaml:"-"`
	// RawDNSRefresh is app.dns_refresh_interval as written, nil when it was
	// left out. DNSRefresh is how long the pool waits between lookups of the
	// target's name during the run; 0 keeps the addresses fixed. Only for a
	// bare hostname with connections >= 2.
	RawDNSRefresh *time.Duration `yaml:"dns_refresh_interval"`
	DNSRefresh    time.Duration  `yaml:"-"`
	// RawKeepalive is app.keepalive as written, nil when the block was left
	// out. Keepalive is it resolved with the defaults filled; nil keeps the
	// sender's existing dial options, with no keepalive pings at all.
	RawKeepalive *Keepalive         `yaml:"keepalive"`
	Keepalive    *ResolvedKeepalive `yaml:"-"`
	// RawMaxResponseSize is the field as written, such as 16MiB; the unit is
	// required. MaxResponseBytes is it in bytes, 0 when left out: the
	// transport's own limit of 4 MiB.
	RawMaxResponseSize *string           `yaml:"max_response_size"`
	MaxResponseBytes   int               `yaml:"-"`
	Metadata           map[string]string `yaml:"-"`
	// RawConnections is the value as written, nil when it was left out.
	// Connections is how many connections the run opens to the target, 1 to
	// 256; 1 when the file leaves it out.
	RawConnections *ConnectionCount `yaml:"connections"`
	Connections    int              `yaml:"-"`
	// RawCompression is the value as written, nil when it was left out.
	// Compression is how request bodies are compressed: "gzip", or empty
	// when the file leaves it out.
	RawCompression *string `yaml:"compression"`
	Compression    string  `yaml:"-"`
	// Proto names the .proto files the methods come from instead of the
	// target's reflection; nil when app.proto is not set. RawProtoset is
	// app.protoset as written, a FileDescriptorSet file, nil when not set;
	// Protoset is its path, relative to the config file once LoadFile has read it.
	Proto       *ProtoSource `yaml:"proto"`
	RawProtoset *string      `yaml:"protoset"`
	Protoset    string       `yaml:"-"`
	// RawMode is app.mode as written, nil when it was left out. Mode is
	// ModeLocal or ModeReal once the config is read.
	RawMode *string `yaml:"mode"`
	Mode    string  `yaml:"-"`
}

// ProtoSource is app.proto: entry files, and where their imports are looked
// for. LoadFile makes both relative to the config file; Parse keeps them as
// written.
type ProtoSource struct {
	Files       []string `yaml:"files"`
	ImportPaths []string `yaml:"import_paths"`
}

type ConnectionStringTarget struct {
	IP   string `yaml:"ip"`
	Port int    `yaml:"port"`
}

type ConnectionString string

type Load struct {
	// Ramp raises every call from 0 to its rps over this long before its
	// duration starts; 0 is no ramp.
	Ramp   time.Duration `yaml:"ramp"`
	Warmup time.Duration `yaml:"warmup"`
	Calls  []Call        `yaml:"calls"`
	// Flows are sets of parts with their own rates that pass values through
	// pools. Resolving adds a call to Calls for each part.
	Flows []Flow `yaml:"flows"`
	// Breakpoint searches for the rate the one call's target breaks at,
	// instead of loading the calls at their rps; nil runs them as configured.
	Breakpoint *Breakpoint `yaml:"breakpoint"`
	// Recovery observes one explicit staged call; nil leaves the run unchanged.
	Recovery *Recovery `yaml:"recovery"`
	// RawStopOnErrors is stop_on_errors as written, nil when left out (a key
	// written with no value is refused before). StopOnErrors is it read; zero
	// when left out; 100% is kept as written (100000 thousandths) and the
	// watch for it is not made.
	RawStopOnErrors any           `yaml:"stop_on_errors"`
	StopOnErrors    share.Percent `yaml:"-"`
}

// Breakpoint is the search's profile: rates from From to To, each step Factor
// times the last or Step more, each held for Hold, its first Settle out of the
// verdict. P99Limit, when set, replaces the knee.
type Breakpoint struct {
	From     Rate          `yaml:"from"`
	To       Rate          `yaml:"to"`
	Factor   float64       `yaml:"factor"`
	Step     Rate          `yaml:"step"`
	Settle   time.Duration `yaml:"settle"`
	Hold     time.Duration `yaml:"hold"`
	P99Limit time.Duration `yaml:"p99_limit"`
	// RawErrorsLimit is errors_limit as written, nil when left out (a key
	// written with no value is refused before). ErrorsLimit is it read; zero
	// when left out, and the search then holds share.Default.
	RawErrorsLimit any           `yaml:"errors_limit"`
	ErrorsLimit    share.Percent `yaml:"-"`
	// RawPass is pass as written, nil when left out. Pass is it resolved.
	RawPass *BreakpointPass       `yaml:"pass"`
	Pass    threshold.SearchLimit `yaml:"-"`
}

// Plan is the search's plan for a call with the given timeout and in-flight
// cap (0 sizes the cap per step).
func (b Breakpoint) Plan(timeout time.Duration, maxInFlight int) breakpoint.Plan {
	return breakpoint.Plan{
		From: int(b.From), To: int(b.To), Factor: b.Factor, Step: int(b.Step),
		Settle: b.Settle, Hold: b.Hold, Timeout: timeout, MaxInFlight: maxInFlight, P99Limit: b.P99Limit,
		ErrorsLimit: b.ErrorsLimit,
	}
}

// resolveErrorsLimit reads errors_limit by the grammar of pass.errors.
func (b *Breakpoint) resolveErrorsLimit() error {
	if b.RawErrorsLimit == nil {
		return nil
	}

	limit, err := percentLimit(b.RawErrorsLimit, "breakpoint.errors_limit")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBreakpoint, err)
	}
	b.ErrorsLimit = limit

	return nil
}

// resolveStopOnErrors reads stop_on_errors by the grammar of errors_limit and
// refuses what is not a percent above 0, and the key beside a search.
func (l *Load) resolveStopOnErrors() error {
	if l.RawStopOnErrors == nil {
		return nil
	}
	if l.Breakpoint != nil {
		return ErrStopWithSearch
	}

	limit, err := percentLimit(l.RawStopOnErrors, "load.stop_on_errors")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidStopOnErrors, err)
	}
	if limit.Thousandths <= 0 {
		return fmt.Errorf("%w: load.stop_on_errors %s stops the run on the first failure of two; write a share above 0, or 100%% to turn it off",
			ErrInvalidStopOnErrors, limit.Text)
	}
	l.StopOnErrors = limit

	return nil
}

// validate refuses a section breakpoint.Plan.Rates refuses, named by the key
// its check reads first.
func (b Breakpoint) validate() error {
	if b.P99Limit < 0 {
		return fmt.Errorf("%w: breakpoint.p99_limit %s, want positive or left out", ErrBreakpoint, b.P99Limit)
	}
	_, err := b.Plan(time.Second, 0).Rates()
	if err == nil {
		// The window is hold − settle, positive once Rates accepted the plan.
		if calls, need := windowCalls(int64(b.From), b.Hold-b.Settle), metrics.MinCount(0.99); calls < need {
			return errShortFirstStep{calls: calls, need: need}
		}

		return nil
	}
	key := "settle"
	switch {
	case b.From < 1:
		key = "from"
	case b.To < b.From || errors.Is(err, breakpoint.ErrTooManyRates):
		key = "to"
	case math.IsNaN(b.Factor) || math.IsInf(b.Factor, 0) || (b.Factor != 0 && (b.Step != 0 || b.Factor <= 1)):
		key = "factor"
	case b.Step < 0:
		key = "step"
	case b.Hold <= 0:
		key = "hold"
	}

	return fmt.Errorf("%w: breakpoint.%s: %w", ErrBreakpoint, key, err)
}

// maxStages is the most stages a run may have over all its calls: each holds two
// latency histograms, about half a megabyte.
const maxStages = 100

// measuredByStages is the maximum possible measured requests or iterations
// from a validated profile, excluding the warm-up by the actual tick.
func measuredByStages(c *Call, warmup time.Duration) int {
	if c.Stages == nil {
		return 0
	}
	stages := make([]engine.Stage, len(*c.Stages))
	for i, s := range *c.Stages {
		stages[i] = engine.Stage{StartRPS: int(*s.From), TargetRPS: int(*s.To), Duration: *s.Duration}
	}

	return engine.ScheduledAfter(stages, warmup)
}

// validateStages refuses a profile a run cannot be made of, and what a profile
// cannot stand with.
func (l Load) validateStages(call *Call, i int) []error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %w: %s", call.where(i), ErrStages, fmt.Sprintf(format, args...)))
	}

	if call.RPS != 0 {
		fail("rps beside stages: the stages set the rate")
	}
	if call.Duration != 0 {
		fail("duration beside stages: the stages set the length")
	}
	if l.Breakpoint != nil {
		fail("stages with load.breakpoint: the search sets the rates")
	}
	if l.Ramp != 0 {
		fail("stages with load.ramp: write the rise as a stage")
	}
	if len(*call.Stages) == 0 {
		fail("stages must not be empty")
	}

	var total time.Duration
	var ticks uint64
	for k, s := range *call.Stages {
		at := fmt.Sprintf("stages[%d]", k)
		valid := true
		if s.Duration == nil {
			fail("%s.duration is required", at)
			valid = false
		} else if *s.Duration <= 0 {
			fail("%s.duration must be positive: %s", at, *s.Duration)
			valid = false
		}
		for _, end := range []struct {
			key  string
			rate *Rate
		}{{"from", s.From}, {"to", s.To}} {
			switch {
			case end.rate == nil:
				fail("%s.%s is required", at, end.key)
				valid = false
			case *end.rate < 0:
				fail("%s.%s must not be negative: %d", at, end.key, *end.rate)
				valid = false
			}
		}
		if !valid {
			continue
		}
		if *s.From == 0 && *s.To == 0 {
			fail("%s: from and to are both 0: such a stage sends nothing", at)
		}
		if *s.Duration > math.MaxInt64-total {
			fail("%s: the total duration of the stages is too long", at)

			break
		}
		total += *s.Duration

		count := engine.Stage{StartRPS: int(*s.From), TargetRPS: int(*s.To), Duration: *s.Duration}.Ticks()
		if count > math.MaxInt-ticks {
			fail("%s: the stages plan more requests than a run can count", at)

			break
		}
		ticks += count
	}
	if len(errs) == 0 && l.Warmup >= total {
		errs = append(errs, fmt.Errorf("%s: %w: warmup %s, duration %s",
			call.where(i), ErrWarmupCoversTheCall, l.Warmup, total))
	}

	return errs
}

// windowCalls is the calls rps sends in window, rounded down. A product that
// would overflow int64 saturates at MaxInt64/2 instead: the count only feeds an
// "enough calls for a percentile" check, where any huge value passes. Whole
// seconds are counted first, then the sub-second remainder, each guarded.
func windowCalls(rps int64, window time.Duration) int64 {
	secs := int64(window / time.Second)
	if secs > 0 && rps > math.MaxInt64/secs/2 {
		return math.MaxInt64 / 2
	}
	frac := int64(window % time.Second)
	if frac > 0 && rps > math.MaxInt64/frac {
		return math.MaxInt64 / 2
	}

	return rps*secs + rps*frac/int64(time.Second)
}

// validateSearch refuses what a search cannot run with: more than one call,
// a warm-up of its own, the rate or length a search sets per step. A ramp is
// allowed: it runs from 0 to breakpoint.from before the first step.
func (l Load) validateSearch() []error {
	var errs []error
	if len(l.Calls) > 1 {
		errs = append(errs, fmt.Errorf("%w: load.breakpoint searches one call, got %d", ErrBreakpoint, len(l.Calls)))
	}
	if l.Warmup != 0 {
		errs = append(errs, fmt.Errorf("%w: load.warmup with load.breakpoint: each step has its breakpoint.settle", ErrBreakpoint))
	}
	for i := range l.Calls {
		call := &l.Calls[i]
		if call.RPS != 0 {
			errs = append(errs, fmt.Errorf("%w: %s: rps with load.breakpoint: the search sets it", ErrBreakpoint, call.where(i)))
		}
		if call.Duration != 0 {
			errs = append(errs, fmt.Errorf("%w: %s: duration with load.breakpoint: the search sets it", ErrBreakpoint, call.where(i)))
		}
	}
	if err := l.Breakpoint.validate(); err != nil {
		errs = append(errs, err)
	}
	if l.Breakpoint.P99Limit != 0 && l.searchesScenario() {
		errs = append(errs, fmt.Errorf("%w: load.breakpoint.p99_limit with a scenario: a step's p99 is judged by the knee, "+
			"a limit for every step or for the iteration is not decided yet; leave p99_limit out", ErrBreakpoint))
	}

	return errs
}

func (l Load) searchesScenario() bool {
	for i := range l.Calls {
		if l.Calls[i].isScenario() {
			return true
		}
	}

	return false
}

// Rate is a whole number of requests per second. A fractional one is refused
// rather than truncated: the run would drive a load nobody asked for.
type Rate int

func (r *Rate) UnmarshalYAML(raw []byte) error {
	text := strings.Trim(strings.TrimSpace(string(raw)), `"'`)

	n, err := strconv.Atoi(text)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrFractionalRPS, text)
	}
	*r = Rate(n)

	return nil
}

// ConnectionCount is app.connections as written, quotes at the ends removed.
// The number is read in resolveConnections, so a refusal can print the text.
type ConnectionCount string

func (c *ConnectionCount) UnmarshalYAML(raw []byte) error {
	*c = ConnectionCount(strings.Trim(strings.TrimSpace(string(raw)), `"'`))

	return nil
}

// The values of dataset_order, and the largest dataset_seed: 2^53-1, the
// largest integer a JSON reader on float64 holds exactly. weighted and zipf
// pick each request on its own from the file's records; file and random hand
// the records out in an order.
const (
	DatasetOrderFile     = "file"
	DatasetOrderRandom   = "random"
	DatasetOrderWeighted = "weighted"
	DatasetOrderZipf     = "zipf"
	MaxDatasetSeed       = 1<<53 - 1
)

type Call struct {
	Method   string        `yaml:"method"`
	RPS      Rate          `yaml:"rps"`
	Duration time.Duration `yaml:"duration"`
	// Data is the request body as written, built into the method's message
	// before the run; nil sends an empty message.
	Data any `yaml:"data"`
	// RawDataset is the field as written; nil means it was left out. Dataset is
	// the path as written, kept for what prints it. Records are the file's
	// requests, read by LoadFile; Parse reads no file and leaves them empty.
	RawDataset    *string         `yaml:"dataset"`
	DatasetFormat *string         `yaml:"dataset_format,omitempty"`
	CSVHeader     *CSVHeader      `yaml:"-"`
	Dataset       string          `yaml:"-"`
	Records       []DatasetRecord `yaml:"-"`
	// DatasetSHA256 is the sha256 of the dataset file, hex, as it is on disk.
	DatasetSHA256 string `yaml:"-"`
	// DatasetOrder is file, random, weighted or zipf; DatasetSeed the seed of an
	// order that draws at random. Nil when left out.
	DatasetOrder *string `yaml:"dataset_order"`
	DatasetSeed  *int64  `yaml:"dataset_seed"`
	// DatasetWeights is dataset_weights as written: nil when left out. LoadFile
	// also checks that there is one per record; Parse reads no file.
	DatasetWeights *[]int64 `yaml:"dataset_weights"`
	// DatasetReuse is dataset_reuse; nil when left out, which is true.
	DatasetReuse *bool `yaml:"dataset_reuse"`
	// Templates is templates; nil when left out, which is false.
	Templates *bool `yaml:"templates"`
	// Extract is extract as written: the name of a value to the path of a field
	// of the reply, for the later steps of the scenario to read as
	// {{extract.<name>}}. Nil when left out; only a call with steps has it.
	Extract map[string]string `yaml:"extract"`
	// Expect maps reply field paths to typed scalar equality, not_empty or regex checks.
	Expect map[string]any `yaml:"expect"`
	// RawTimeout is the field as written; nil means it was left out.
	RawTimeout *time.Duration `yaml:"timeout"`
	Timeout    time.Duration  `yaml:"-"`
	// RawPass is pass as written, nil when left out. Pass is it resolved: the
	// limits the run is judged by, empty when RawPass is nil.
	RawPass          *Pass            `yaml:"pass"`
	Pass             threshold.Limits `yaml:"-"`
	RawIterationPass *IterationPass   `yaml:"iteration_pass,omitempty"`
	IterationPass    threshold.Limits `yaml:"-"`
	// RawScenario and RawSteps are scenario and steps as written, nil when left
	// out. Scenario names the iteration this call starts and Steps are the calls
	// after it, resolved; empty and nil for a plain call.
	RawScenario *string `yaml:"scenario"`
	RawSteps    *[]Step `yaml:"steps"`
	// Stages is the call's load profile, in place of rps and duration; nil when
	// left out.
	Stages   *[]LoadStage `yaml:"stages"`
	Scenario string       `yaml:"-"`
	Steps    []Step       `yaml:"-"`
	// Flow is set for a call made from a part of a flow; nil for a call written
	// under calls.
	Flow *FlowRef `yaml:"-"`
}

// LoadStage is one stage of a call's profile: the rate moves linearly from From
// to To over Duration. Every field is required; nil is one left out.
type LoadStage struct {
	Duration *time.Duration `yaml:"duration"`
	From     *Rate          `yaml:"from"`
	To       *Rate          `yaml:"to"`
}

// ErrStages is a load.calls[].stages a run cannot be made of.
var ErrStages = errors.New("invalid stages")

// Step is one call of a scenario after the first. Timeout is RawTimeout or the
// default, never the timeout of the call.
type Step struct {
	Method     string         `yaml:"method"`
	RawTimeout *time.Duration `yaml:"timeout"`
	Timeout    time.Duration  `yaml:"-"`
	// Data is the step's request body as written, checked against the step's
	// method before the run; nil sends an empty message.
	Data any `yaml:"data"`
	// Templates says what {{uuid}} and {{seq}} in Data are. nil is the key left
	// out: a plain body, and in a templated call braces in Data are refused. false
	// sends the braces as text. true makes Data a template; it needs
	// templates: true on the call and a placeholder in Data.
	Templates *bool `yaml:"templates"`
	// Extract is the step's extract, as the call's.
	Extract map[string]string `yaml:"extract"`
	// Expect maps reply field paths to typed scalar equality, not_empty or regex checks.
	Expect map[string]any `yaml:"expect"`
	// RawDataset, Dataset, Records, DatasetSHA256, DatasetOrder and DatasetSeed
	// are the step's dataset, as the call's: the path as written, kept for what
	// prints it, the file's requests read by LoadFile, the file's sha256, and the
	// order and seed of the rows. Nil when left out.
	RawDataset     *string         `yaml:"dataset"`
	DatasetFormat  *string         `yaml:"dataset_format,omitempty"`
	CSVHeader      *CSVHeader      `yaml:"-"`
	Dataset        string          `yaml:"-"`
	Records        []DatasetRecord `yaml:"-"`
	DatasetSHA256  string          `yaml:"-"`
	DatasetOrder   *string         `yaml:"dataset_order"`
	DatasetSeed    *int64          `yaml:"dataset_seed"`
	DatasetWeights *[]int64        `yaml:"dataset_weights,omitempty"`
	// RawPass and Pass are the step's pass, as the call's: the limits of the
	// step's own row, checked against the step's timeout.
	RawPass *Pass            `yaml:"pass"`
	Pass    threshold.Limits `yaml:"-"`
}

// Pass is a call's pass: section as written, key to value, so that a wrong key
// or a wrong kind of value is refused with the key named. resolvePass reads it.
type Pass map[string]any

// IterationPass holds the optional whole-iteration limits as written.
type IterationPass map[string]any

// BreakpointPass is breakpoint.pass as written.
type BreakpointPass map[string]any

// DefaultTimeout applies to a call that sets none. It is short on purpose: in an
// open model a hung target holds rps × timeout requests in flight, and 2s keeps
// 2500 RPS under the default cap of 5000.
const DefaultTimeout = 2 * time.Second

// ResolveTimeout fills Timeout from the field or the default.
func (c *Call) ResolveTimeout() {
	if c.RawTimeout == nil {
		c.Timeout = DefaultTimeout

		return
	}
	c.Timeout = *c.RawTimeout
}

// resolveScenario fills Scenario and Steps from the fields as written.
func (c *Call) resolveScenario() {
	if c.RawScenario != nil {
		c.Scenario = *c.RawScenario
	}
	if c.RawSteps == nil {
		return
	}
	c.Steps = make([]Step, len(*c.RawSteps))
	for i, s := range *c.RawSteps {
		s.Timeout = DefaultTimeout
		if s.RawTimeout != nil {
			s.Timeout = *s.RawTimeout
		}
		if s.RawDataset != nil {
			s.Dataset = *s.RawDataset
		}
		c.Steps[i] = s
	}
}

// isScenario is a call that has a scenario or steps key, even a wrong one.
func (c Call) isScenario() bool {
	return c.RawScenario != nil || c.RawSteps != nil
}

// validateScenario checks the scenario and steps keys of call i by their path.
func (c Call) validateScenario(i int) []error {
	at := fmt.Sprintf("load.calls[%d]", i)

	if !c.isScenario() {
		if len(c.Extract) == 0 {
			return nil
		}

		return []error{fmt.Errorf("%w: %s.extract: extract needs steps: a value is read by a step after the call, "+
			"so add scenario and steps or drop the extract", ErrScenario, at)}
	}

	var errs []error

	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: %s", ErrScenario, fmt.Sprintf(format, args...)))
	}

	switch {
	case c.RawScenario == nil:
		fail("%s.steps needs %s.scenario", at, at)
	case strings.TrimSpace(*c.RawScenario) == "":
		fail("%s.scenario must not be empty", at)
	}
	switch {
	case c.RawSteps == nil:
		fail("%s.scenario needs %s.steps", at, at)
	case len(*c.RawSteps) == 0:
		fail("%s.steps must not be empty", at)
	}

	if c.RawSteps == nil {
		return errs
	}
	for k, s := range *c.RawSteps {
		step := fmt.Sprintf("%s.steps[%d]", at, k)
		switch {
		case s.Method == "":
			fail("%s.method is required", step)
		case !isMethodName(s.Method):
			errs = append(errs, fmt.Errorf("%s: %w: %q", step, ErrInvalidMethod, s.Method))
		}
		if t := s.RawTimeout; t != nil && *t <= 0 {
			errs = append(errs, fmt.Errorf("%s.timeout: %w: %s", step, ErrInvalidTimeout, *t))
		}
		if t := s.RawTimeout; t != nil && *t >= maxLatencyLimit {
			errs = append(errs, fmt.Errorf("%s.timeout: timeout %s is not below 1h: %w", step, *t, ErrTimeoutTooLong))
		}
		errs = append(errs, s.validateStepDataset(step)...)
		// The records of a file are not templated: the braces in them are refused
		// when the file is read, and templates: true is refused above.
		if s.RawDataset == nil {
			errs = append(errs, c.validateStepTemplates(step, s)...)
		}
	}

	return append(errs, c.validateExtract(at)...)
}

func (c ConnectionStringTarget) CreateConnectionString() (ConnectionString, error) {
	if c.IP == "" {
		return "", ErrInvalidIP
	}
	if c.Port < 1 || c.Port > 65535 {
		return "", fmt.Errorf("%w: %d", ErrInvalidPort, c.Port)
	}
	return ConnectionString(net.JoinHostPort(c.IP, strconv.Itoa(c.Port))), nil
}

func (a *App) ResolveTLS() {
	if a.TLS == nil {
		a.UseTLS = true
		return
	}
	a.UseTLS = *a.TLS
}

func (l Load) Validate() error {
	var errs []error

	if l.Warmup < 0 {
		errs = append(errs, fmt.Errorf("%w: %s", ErrInvalidWarmup, l.Warmup))
	}
	if l.Ramp < 0 {
		errs = append(errs, fmt.Errorf("%w: %s", ErrInvalidRamp, l.Ramp))
	}
	if len(l.Calls) == 0 {
		errs = append(errs, ErrNoCalls)
	}
	if l.Breakpoint != nil {
		errs = append(errs, l.validateSearch()...)
	}
	names := newReportNames(len(l.Calls))
	stages := 0
	for i := range l.Calls {
		if s := l.Calls[i].Stages; s != nil {
			stages += len(*s)
		}
	}
	if stages > maxStages {
		errs = append(errs, fmt.Errorf("%w: %d stages in load.calls, at most %d", ErrStages, stages, maxStages))
	}
	for i := range l.Calls {
		call := &l.Calls[i]
		checked := *call
		if call.Stages != nil {
			errs = append(errs, l.validateStages(call, i)...)
			// The stages stand in for rps and duration; the rest is checked as always.
			checked.RPS, checked.Duration = 1, time.Second
		}
		if l.Breakpoint != nil {
			// The search sets rps and duration; the rest is checked as always.
			checked.RPS, checked.Duration = 1, time.Second
		}
		if err := checked.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", call.where(i), err))
		}
		warmup := l.Warmup
		if call.Flow != nil && call.Flow.StartAfter > 0 {
			warmup = max(0, warmup) - call.Flow.StartAfter
		}
		if call.Duration > 0 && warmup >= call.Duration {
			errs = append(errs, fmt.Errorf("%s: %w: warmup %s, duration %s",
				call.where(i), ErrWarmupCoversTheCall, l.Warmup, call.Duration))
		}
		errs = append(errs, call.validateScenario(i)...)
		errs = append(errs, names.claim(call, i)...)
	}
	errs = append(errs, names.refuseScenarioNamesOfMethods()...)
	errs = append(errs, l.validateFlows()...)
	if err := l.validateRecovery(); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// reportNames is the report's namespace: a method may stand in the run many
// times (calls, heads, steps), each repeat with a row of its own — a repeated
// plain call is keyed "<method> (call k)" — and a scenario's name stands where
// a method does in the report and the JSON, so it may be neither another
// scenario's name nor any method or row key of the run.
type reportNames struct {
	plain     map[string]int    // method of a plain call -> how many plain calls of it so far
	methods   map[string]string // every method of the run -> its first place
	keys      map[string]string // generated key of a repeated plain call -> its place
	scenarios map[string]string // scenario name -> its place
	named     []scenarioName    // scenario names in file order
}

type scenarioName struct{ name, at string }

func newReportNames(calls int) *reportNames {
	return &reportNames{
		plain:     make(map[string]int, calls),
		methods:   make(map[string]string, calls),
		keys:      map[string]string{},
		scenarios: map[string]string{},
	}
}

// claim records the names call i takes and refuses a scenario name already
// taken by another scenario. A scenario name against the methods and the row
// keys is judged after every call is seen (refuseScenarioNamesOfMethods): it
// must not depend on which stands first in the file.
func (n *reportNames) claim(call *Call, i int) []error {
	var errs []error
	at := fmt.Sprintf("load.calls[%d]", i)

	if call.Method != "" {
		if !call.isScenario() {
			n.plain[call.Method]++
			if k := n.plain[call.Method]; k > 1 {
				key := call.Method + " (call " + strconv.Itoa(k) + ")"
				n.keys[key] = fmt.Sprintf("the row key of call %d", i)
			}
		}
		n.noteMethod(call.Method, fmt.Sprintf("the method of call %d", i))
	}
	if call.RawSteps != nil {
		for k, s := range *call.RawSteps {
			if s.Method != "" {
				n.noteMethod(s.Method, fmt.Sprintf("step %d of call %d", k+2, i))
			}
		}
	}
	if call.RawScenario != nil && *call.RawScenario != "" {
		name := *call.RawScenario
		place := at + ".scenario"
		if prev, taken := n.scenarios[name]; taken {
			errs = append(errs, fmt.Errorf("%s: %w: %q is already %s", place, ErrDuplicateMethod, name, prev))
		} else {
			n.scenarios[name] = fmt.Sprintf("the scenario of call %d", i)
			n.named = append(n.named, scenarioName{name, place})
		}
	}

	return errs
}

func (n *reportNames) noteMethod(method, owner string) {
	if _, seen := n.methods[method]; !seen {
		n.methods[method] = owner
	}
}

func (n *reportNames) refuseScenarioNamesOfMethods() []error {
	var errs []error
	for _, s := range n.named {
		if owner, ok := n.methods[s.name]; ok {
			errs = append(errs, fmt.Errorf("%s: %w: %q is already %s", s.at, ErrDuplicateMethod, s.name, owner))

			continue
		}
		if owner, ok := n.keys[s.name]; ok {
			errs = append(errs, fmt.Errorf("%s: %w: %q is already %s", s.at, ErrDuplicateMethod, s.name, owner))
		}
	}

	return errs
}

// where names a call the way the user can find it in the config: by its
// method when there is one, and by its place in the list either way.
func (c Call) where(i int) string {
	if c.Flow != nil {
		return fmt.Sprintf("flow %d, part %d (%s)", c.Flow.Flow, c.Flow.Part, c.Method)
	}
	if c.Method == "" {
		return fmt.Sprintf("call %d", i)
	}

	return fmt.Sprintf("call %d (%s)", i, c.Method)
}

func (c Call) Validate() error {
	var errs []error

	if !isMethodName(c.Method) {
		errs = append(errs, fmt.Errorf("%w: %q", ErrInvalidMethod, c.Method))
	}
	if c.RPS < 1 {
		errs = append(errs, fmt.Errorf("%w: %d", ErrInvalidRPS, c.RPS))
	}
	if c.Duration <= 0 {
		errs = append(errs, fmt.Errorf("%w: %s", ErrInvalidDuration, c.Duration))
	}
	if c.RawTimeout != nil && *c.RawTimeout <= 0 {
		errs = append(errs, fmt.Errorf("%w: %s", ErrInvalidTimeout, *c.RawTimeout))
	}
	if c.RawTimeout != nil && *c.RawTimeout >= maxLatencyLimit {
		errs = append(errs, fmt.Errorf("timeout %s is not below 1h: %w", *c.RawTimeout, ErrTimeoutTooLong))
	}
	if c.RawDataset != nil && strings.TrimSpace(*c.RawDataset) == "" {
		errs = append(errs, ErrEmptyDatasetPath)
	}
	if c.RawDataset != nil && c.Data != nil {
		errs = append(errs, ErrDataAndDataset)
	}
	errs = append(errs, checkDatasetFormat(c.DatasetFormat, c.RawDataset))
	errs = append(errs, c.validateDatasetOrder()...)
	errs = append(errs, validateDatasetWeights(c.DatasetOrder, c.DatasetWeights, c.RawDataset))
	errs = append(errs, c.validateTemplates()...)

	return errors.Join(errs...)
}

// validateDatasetOrder checks dataset_order, dataset_seed and dataset_reuse: the
// values, that they stand with a dataset, that the seed stands with an order
// that draws, and that an order drawing from a file keeps its records reusable.
func (c Call) validateDatasetOrder() []error {
	errs := checkDatasetOrder(c.DatasetOrder, c.DatasetSeed, c.RawDataset != nil)
	if c.DatasetReuse != nil && c.RawDataset == nil {
		errs = append(errs, ErrReuseWithoutDataset)
	}
	if c.RawDataset != nil && c.DatasetOrder != nil && c.DatasetReuse != nil && !*c.DatasetReuse &&
		(*c.DatasetOrder == DatasetOrderWeighted || *c.DatasetOrder == DatasetOrderZipf) {
		errs = append(errs, ErrChoiceWithoutReuse)
	}

	return errs
}

// validateDatasetWeights checks what dataset_weights says on its own: that it
// stands with a dataset and dataset_order: weighted, and its values. That there
// is one weight per record is checked once the file is read (checkWeightCount).
func validateDatasetWeights(order *string, weights *[]int64, file *string) error {
	weighted := order != nil && *order == DatasetOrderWeighted
	switch {
	case weights == nil && weighted && file != nil:
		return ErrWeightedNeedsWeights
	case weights == nil:
		return nil
	case file == nil:
		return fmt.Errorf("dataset_weights: %w", ErrOrderWithoutDataset)
	case !weighted:
		return ErrWeightsWithoutWeighted
	}

	var sum int64

	for k, w := range *weights {
		if w < 0 || w > MaxDatasetSeed {
			return fmt.Errorf("dataset_weights[%d] = %d: %w", k, w, ErrDatasetWeights)
		}
		if sum > MaxDatasetSeed-w {
			return fmt.Errorf("dataset_weights[%d]: the sum goes above %d: %w", k, MaxDatasetSeed, ErrDatasetWeights)
		}
		sum += w
	}
	if sum == 0 {
		return fmt.Errorf("dataset_weights has no weight above 0: %w", ErrDatasetWeights)
	}

	return nil
}

// checkWeightCount is that dataset_weights has one weight per record read.
func checkWeightCount(weights *[]int64, records int) error {
	if weights == nil || len(*weights) == records {
		return nil
	}

	return fmt.Errorf("dataset_weights has %d weights for %d records: %w",
		len(*weights), records, ErrDatasetWeights)
}

// checkDatasetOrder is the rule of dataset_order and dataset_seed for a call and
// for a step: the values, and that they stand with a dataset and, for the seed,
// with an order that draws at random.
func checkDatasetOrder(order *string, seed *int64, hasDataset bool) []error {
	var errs []error

	draws := false

	if order != nil {
		switch *order {
		case DatasetOrderFile:
		case DatasetOrderRandom, DatasetOrderWeighted, DatasetOrderZipf:
			draws = true
		default:
			errs = append(errs, fmt.Errorf("%w: %q", ErrDatasetOrder, *order))
		}
	}
	if (order != nil || seed != nil) && !hasDataset {
		errs = append(errs, ErrOrderWithoutDataset)
	}
	if seed != nil {
		if *seed < 0 || *seed > MaxDatasetSeed {
			errs = append(errs, fmt.Errorf("%w: %d", ErrDatasetSeed, *seed))
		}
		if !draws {
			errs = append(errs, ErrSeedWithoutRandom)
		}
	}

	return errs
}

// validateStepDataset checks the dataset keys of one step by its path, as a
// call's: a path, one source of the body, the order and the seed, and no
// templates: true, which a file's records do not take.
func (s Step) validateStepDataset(step string) []error {
	var errs []error

	if s.RawDataset != nil && strings.TrimSpace(*s.RawDataset) == "" {
		errs = append(errs, fmt.Errorf("%s: %w", step, ErrEmptyDatasetPath))
	}
	if s.RawDataset != nil && s.Data != nil {
		errs = append(errs, fmt.Errorf("%s: %w", step, ErrDataAndDataset))
	}
	if s.RawDataset != nil && s.TemplatesOn() {
		errs = append(errs, fmt.Errorf("%s: %w: templates: true with a dataset; the records of a file are not templated",
			step, ErrTemplatesWithDataset))
	}
	if err := checkDatasetFormat(s.DatasetFormat, s.RawDataset); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", step, err))
	}
	if err := validateDatasetWeights(s.DatasetOrder, s.DatasetWeights, s.RawDataset); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", step, err))
	}
	for _, err := range checkDatasetOrder(s.DatasetOrder, s.DatasetSeed, s.RawDataset != nil) {
		errs = append(errs, fmt.Errorf("%s: %w", step, err))
	}

	return errs
}

func isMethodName(method string) bool {
	service, name, found := strings.Cut(method, "/")

	return found &&
		name != "" &&
		strings.Contains(service, ".") &&
		!strings.HasPrefix(service, ".") &&
		!strings.HasSuffix(service, ".")
}
