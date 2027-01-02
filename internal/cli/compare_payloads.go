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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yhgrwav/leettest/internal/reportinput"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// An allowlist, not the general config loader: an offline comparison never
// resolves credentials, reads a dataset, or contacts a reflection endpoint.
type payloadTemplate struct {
	App struct {
		Target      config.ConnectionStringTarget `yaml:"target"`
		TLS         *bool                         `yaml:"tls,omitempty"`
		Protoset    string                        `yaml:"protoset"`
		Compression string                        `yaml:"compression,omitempty"`
	} `yaml:"app"`
	Load struct {
		Calls []payloadCall `yaml:"calls"`
	} `yaml:"load"`
}

type payloadCall struct {
	Method   string         `yaml:"method"`
	RPS      int            `yaml:"rps"`
	Duration string         `yaml:"duration"`
	Timeout  string         `yaml:"timeout,omitempty"`
	Data     map[string]any `yaml:"data,omitempty"`
}

type payloadSide struct {
	template   payloadTemplate
	field      string
	size       int
	schema     [32]byte
	report     JSONReport
	start, end time.Time
}

// ComparePayloads compares two separate runs at one planned request rate. Output contains measurements, never
// filenames, request fields, report names, labels, or decoder diagnostics.
func ComparePayloads(ctx context.Context, args []string, w io.Writer) error {
	const usage = "usage: leettest compare-payloads BASE.yaml BASE.json NEW.yaml NEW.json"
	if len(args) == 1 && slices.Contains([]string{"-h", "--help", "-help", "--h"}, args[0]) {
		_, err := fmt.Fprintln(w, usage)
		return err
	}
	if len(args) != 4 {
		return errors.New(usage)
	}
	a, err := loadPayloadSide(ctx, args[0], args[1])
	if err != nil {
		return fmt.Errorf("base: %w", err)
	}
	b, err := loadPayloadSide(ctx, args[2], args[3])
	if err != nil {
		return fmt.Errorf("new: %w", err)
	}
	if a.field != b.field || a.schema != b.schema || !reflect.DeepEqual(a.template, b.template) {
		return errors.New("the configs differ outside one fixed string or bytes field, or their schemas differ")
	}
	if a.size == b.size {
		return errors.New("the two configured protobuf bodies have the same size")
	}
	if a.end.After(b.start) && b.end.After(a.start) {
		return errors.New("the two runs overlap")
	}
	if !reflect.DeepEqual(a.report.Settings, b.report.Settings) {
		return errors.New("reported run settings differ")
	}
	for _, d := range runDifferences(RunFile{Report: a.report}, RunFile{Report: b.report}) {
		if d.Field != "passport.config_sha256" {
			return errors.New("report target, version, method, schedule or machine passport differs")
		}
	}
	// Save the pair only after both reports have passed every guard.
	var out strings.Builder
	fmt.Fprintf(&out, "Same planned rate: %d RPS. Size is the configured uncompressed protobuf body, not wire bytes.\n", a.template.Load.Calls[0].RPS)
	for i, s := range []*payloadSide{&a, &b} {
		m := s.report.Methods[0]
		fmt.Fprintf(&out, "%s: %d B; p99 %s; failed %d/%d\n", sides[i], s.size, time.Duration(m.Latency.P99.NS), m.Failed, m.Sent)
	}
	_, err = io.WriteString(w, out.String())
	return err
}

func loadPayloadSide(ctx context.Context, cpath, rpath string) (payloadSide, error) {
	var s payloadSide
	c, err := boundedPayloadFile(cpath, 1<<20)
	if err != nil {
		return s, errors.New("cannot read config (limit: 1 MiB)")
	}
	if decodeErr := decodePayloadTemplate(c, &s.template); decodeErr != nil {
		return s, decodeErr
	}
	// The strict shape check has excluded other data sources, metadata and
	// credentials. The normal parser now validates the original bytes, so a
	// fractional rate (or any other refused config) cannot be coerced.
	cfg, err := config.Parse(c)
	if err != nil {
		return s, errors.New("invalid static config or call settings")
	}
	call := &s.template.Load.Calls[0]
	path := s.template.App.Protoset
	if filepath.Base(path) != path || !filepath.IsLocal(path) || filepath.Ext(path) != ".protoset" {
		return s, errors.New("app.protoset must name a .protoset file beside the config")
	}
	root, err := os.OpenRoot(filepath.Dir(cpath))
	if err != nil {
		return s, errors.New("cannot open config directory")
	}
	defer root.Close()
	info, err := root.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return s, errors.New("cannot read local protoset (limit: 8 MiB)")
	}
	file, err := root.Open(path)
	if err != nil {
		return s, errors.New("cannot open local protoset")
	}
	set, err := readBounded(file, 8<<20)
	if err != nil {
		return s, errors.New("cannot read local protoset")
	}
	s.schema = sha256.Sum256(set)
	resolver, err := descriptor.NewProtosetResolver(set)
	if err != nil {
		return s, errors.New("invalid local protoset")
	}
	method, err := resolver.Resolve(ctx, call.Method)
	if err != nil {
		return s, errors.New("method must resolve to one unary RPC in the protoset")
	}
	if strings.HasPrefix(string(method.Input.FullName()), "google.protobuf.") {
		return s, errors.New("well-known protobuf message JSON shapes are not supported")
	}
	if !reflect.DeepEqual(call.Data, cfg.Load.Calls[0].Data) {
		return s, errors.New("ambiguous request data")
	}
	for k, v := range call.Data {
		s.field = k
		f := method.Input.Fields().ByName(protoreflect.Name(k))
		byJSON := method.Input.Fields().ByJSONName(k)
		if byJSON != nil && byJSON != f {
			return s, errors.New("request field name conflicts with a protobuf JSON name")
		}
		if _, ok := v.(string); !ok || f == nil || f.IsMap() || f.IsList() || (f.Kind() != protoreflect.StringKind && f.Kind() != protoreflect.BytesKind) {
			return s, errors.New("data must set one singular protobuf string or bytes field by its proto name")
		}
	}
	body, err := RequestBody(method.Input, call.Data)
	if err != nil {
		return s, errors.New("request does not fit the local schema")
	}
	s.size = len(body)
	call.Data = nil // Compare every other allowed setting; never print request data.
	raw, err := boundedPayloadFile(rpath, 32<<20)
	if err != nil {
		return s, errors.New("cannot read report (limit: 32 MiB)")
	}
	if !strictPayloadReport(raw, &s.report) {
		return s, errors.New("invalid, ambiguous or incomplete JSON report")
	}
	if s.report.Passport == nil || s.report.Passport.ConfigSHA256 != fmt.Sprintf("%x", sha256.Sum256(c)) {
		return s, errors.New("report passport does not match these exact config bytes")
	}
	if err := checkPayloadReport(&s, cfg); err != nil {
		return s, err
	}
	return s, nil
}

// validatePayloadShape is deliberately stricter than the compatible readers
// used by ordinary compare and summary. Each non-omitted field of the
// current report schema must exist under its exact JSON spelling. Only
// pointers may carry null (omitted optional output extensions remain allowed).
// It runs after CheckUnique, which also bounds nesting and rejects duplicates.
func validatePayloadShape(raw json.RawMessage, typ reflect.Type) bool {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) {
		return typ.Kind() == reflect.Pointer
	}
	if typ.Kind() == reflect.Pointer {
		return validatePayloadShape(raw, typ.Elem())
	}
	switch typ.Kind() {
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return false
		}
		for field := range typ.Fields() {
			if !field.IsExported() {
				continue
			}
			name, opts, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			value, ok := fields[name]
			if !ok {
				if slices.Contains(strings.Split(opts, ","), "omitempty") || slices.Contains(strings.Split(opts, ","), "omitzero") {
					continue
				}
				return false
			}
			if !validatePayloadShape(value, field.Type) {
				return false
			}
			delete(fields, name)
		}
		return len(fields) == 0 // Also rejects case-folded aliases and unknown fields.
	case reflect.Slice, reflect.Array:
		var entries []json.RawMessage
		if json.Unmarshal(raw, &entries) != nil {
			return false
		}
		for _, entry := range entries {
			if !validatePayloadShape(entry, typ.Elem()) {
				return false
			}
		}
	case reflect.Map:
		var entries map[string]json.RawMessage
		if json.Unmarshal(raw, &entries) != nil {
			return false
		}
		for _, entry := range entries {
			if !validatePayloadShape(entry, typ.Elem()) {
				return false
			}
		}
	}
	// The typed decoder enforces the primitive's actual type below.
	return len(raw) > 0
}

func strictPayloadReport(raw []byte, out *JSONReport) bool {
	if reportinput.CheckUnique(raw) != nil || !validatePayloadShape(raw, reflect.TypeFor[JSONReport]()) {
		return false
	}
	// These output-only extensions are intentionally skipped by JSONReport's
	// compatible reader, but cannot come from our restricted workload.
	var extra struct {
		Recovery json.RawMessage `json:"recovery"`
		Methods  []struct {
			Slowest    json.RawMessage `json:"slowest_calls"`
			Expect     json.RawMessage `json:"expect_failures"`
			StartAfter json.RawMessage `json:"start_after_ns"`
		} `json:"methods"`
	}
	if json.Unmarshal(raw, &extra) != nil || extra.Recovery != nil || len(extra.Methods) != 1 || extra.Methods[0].Slowest != nil || extra.Methods[0].Expect != nil {
		return false
	}
	// Flow offsets are output-only for compatibility elsewhere: their reader
	// deliberately drops the value. Read the raw value here before trusting
	// the fixed plan. Missing or an explicit integer zero is the only case
	// consistent with this command's immediate unary schedule.
	if value := extra.Methods[0].StartAfter; value != nil {
		var offset *int64
		if json.Unmarshal(value, &offset) != nil || offset == nil || *offset != 0 {
			return false
		}
	}
	return json.Unmarshal(raw, out) == nil
}

func boundedPayloadFile(path string, limit int64) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("not a bounded regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return readBounded(f, limit)
}

func readBounded(f *os.File, limit int64) ([]byte, error) {
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("input exceeds limit")
	}
	return b, err
}

func decodePayloadTemplate(raw []byte, out *payloadTemplate) (err error) {
	bad := errors.New("need one static call and a local protoset; dynamic, credential and extra settings are not supported")
	// The YAML library can panic on malformed input. No parser diagnostics are
	// returned: they can quote the request, an unknown key or a credential.
	defer func() {
		if recover() != nil {
			err = bad
		}
	}()
	for _, t := range lexer.Tokenize(string(raw)) {
		switch t.Type {
		case token.AnchorType, token.AliasType, token.MergeKeyType, token.TagType, token.DocumentHeaderType, token.DocumentEndType, token.DirectiveType:
			return bad
		}
	}
	if err := yaml.UnmarshalWithOptions(raw, out, yaml.Strict()); err != nil || len(out.Load.Calls) != 1 || len(out.Load.Calls[0].Data) != 1 {
		return bad
	}
	return nil
}

func checkPayloadReport(s *payloadSide, cfg *config.MasterConfig) error {
	r := &s.report
	if r.SchemaVersion != JSONSchemaVersion || r.Mode != ModeRun || r.Outcome != OutcomeComplete || len(r.InvalidReasons) != 0 || r.StopReason != nil || r.CapHit != nil || r.Stop != nil || r.SeqOverflow != nil || r.GeneratorLimit != nil || r.MetadataRefresh != nil || r.Thresholds != nil || len(r.Unchecked) != 0 || len(r.Flows) != 0 || len(r.Scenarios) != 0 || len(r.Methods) != 1 || r.MethodsSource == nil || *r.MethodsSource != SourceProtoset {
		return errors.New("need a complete, valid, real single-method protoset run")
	}
	p := r.Passport
	if (p.CPUQuota != nil && *p.CPUQuota <= 0) || r.Settings.IdleTimeoutUS != nil || r.Settings.Mode != cfg.App.Mode || r.Settings.Connections != cfg.App.Connections || r.Settings.StopOnErrors != nil || r.Settings.MaxInFlight <= 0 || r.LeetTestVersion == "" || p.OS == "" || p.Arch == "" || p.NumCPU <= 0 || p.GOMAXPROCS <= 0 || p.GoVersion == "" || r.Target != string(cfg.App.Address) {
		return errors.New("report target or machine identity unavailable or inconsistent")
	}
	c := &cfg.Load.Calls[0]
	m := &r.Methods[0]
	d := c.Duration.Microseconds()
	ticks := (engine.Stage{StartRPS: int(c.RPS), TargetRPS: int(c.RPS), Duration: c.Duration}).Ticks()
	if ticks > math.MaxInt || m.Sent <= 0 || uint64(m.Sent) != ticks { // m.Sent is positive before conversion.
		return errors.New("the reported sent count does not cover the planned calls")
	}
	if d <= 0 || r.PlannedUS != d || r.WarmupUS != 0 || r.Settings.WarmupUS != 0 || r.Settings.RampUS != 0 || !r.Schedule.Exact || len(r.Schedule.NotExactReasons) != 0 || m.PlannedRPSLow != int(c.RPS) || m.PlannedRPSHigh != int(c.RPS) || m.PlannedDurationUS != d || m.TimeoutUS != c.Timeout.Microseconds() || trimSlash(m.Method) != trimSlash(c.Method) || trimSlash(m.GRPCMethod) != trimSlash(c.Method) || m.Scenario != nil || m.Step != nil || m.Dataset != nil || m.Templates != nil || m.Profile != nil {
		return errors.New("report does not match the fixed unary schedule")
	}
	if !payloadCountsOK(r, m) || !payloadTimingOK(r, m, c, ticks) || !payloadWaitEvidenceOK(r, m) {
		return errors.New("inconsistent call counts, run duration or latency evidence")
	}
	if cfg.App.Compression == "" {
		if r.Settings.Compression != nil || m.RequestBytes != nil {
			return errors.New("report compression differs from config")
		}
	} else if r.Settings.Compression == nil || *r.Settings.Compression != cfg.App.Compression || m.RequestBytes == nil || m.RequestBytes.Raw != float64(s.size) || m.RequestBytes.Wire < 0 {
		return errors.New("reported uncompressed request size or compression differs from config")
	}
	start, err := time.Parse(time.RFC3339Nano, r.StartedAt)
	if err != nil || r.DurationUS <= 0 || r.DurationUS >= math.MaxInt64/int64(time.Microsecond) {
		return errors.New("recorded run interval is missing or invalid")
	}
	s.start = start
	// Whole microseconds truncate the observed end. Do not infer separation
	// inside the last microsecond.
	s.end = start.Add(time.Duration(r.DurationUS) * time.Microsecond).Add(time.Microsecond - time.Nanosecond)
	return nil
}

// The single fixed call has no warmup, aborts or unsent calls. The failure
// categories disjointly partition Failed; successes and timed-out calls alone
// supply the service latency histogram. Refuse missing or impossible samples.
func payloadCountsOK(r *JSONReport, m *jsonMethod) bool {
	for _, n := range []int{r.Aborted, r.NotSent, r.NotSentGenerator, r.NotSentStream, r.NotSentConnection, r.WarmupSent, r.WarmupFailed, r.WarmupNotSent, m.Aborted, m.NotSent, m.NotSentGenerator, m.NotSentStream, m.NotSentConnection, m.WarmupSent, m.WarmupFailed, m.WarmupNotSent, m.InvalidLatencies, m.OutsideTimeline} {
		if n != 0 {
			return false
		}
	}
	if m.InvalidReason != nil || m.Warmup != nil || m.Sent <= 0 || m.Sent != r.Sent || m.Failed != r.Failed || m.Failed < 0 || m.Failed > m.Sent || heldBackBy(*r, m) != "" {
		return false
	}
	remaining := m.Failed
	for _, n := range []int{m.RequestError.Count, m.BadResponse.Count, m.Overload.Count, m.Failure.Count, m.TimedOut, m.CutOff, m.Unreachable, m.Unclassified, m.ClientError} {
		if n < 0 || n > remaining {
			return false
		}
		remaining -= n
	}
	if remaining != 0 || !payloadTimelineOK(m, r.DurationUS) {
		return false
	}
	for _, w := range [][2]int{{r.ClientWaits.GeneratorCalls, r.ClientWaits.GeneratorTailCalls}, {r.ClientWaits.StreamCalls, r.ClientWaits.StreamTailCalls}, {r.ClientWaits.ConnectionCalls, r.ClientWaits.ConnectionTailCalls}} {
		if w[0] < 0 || w[0] > m.Sent || w[1] < 0 || w[1] > w[0] {
			return false
		}
	}
	if m.Observations != m.Sent-m.Failed+m.TimedOut || m.Censored < 0 || m.Censored > m.Observations || m.Censored > m.TimedOut || m.TimedOutAfterWait < 0 || m.TimedOutAfterWait > m.TimedOut || m.RPS == nil || *m.RPS <= 0 {
		return false
	}
	remaining = m.Failed
	for _, c := range m.FailureCodes {
		if c.Count <= 0 || c.Count > remaining || c.Code == "" {
			return false
		}
		remaining -= c.Count
	}
	// No response size is available without successful calls. Empty replies
	// have a size (0); an absent value must never stand in for that number.
	if m.Sent == m.Failed {
		return m.ResponseBytes == nil
	}
	return m.ResponseBytes != nil && *m.ResponseBytes >= 0
}

// The saved timeline covers every call when there is no warmup, no unsent
// call and OutsideTimeline is zero. Sum by subtraction to avoid an overflow
// letting inconsistent counts masquerade as a valid report.
func payloadTimelineOK(m *jsonMethod, durationUS int64) bool {
	// timeline.used ends in the second of the last scheduled, begun or done
	// event. The truncated microsecond duration still determines that upper
	// second exactly: its missing nanoseconds cannot cross a second boundary.
	if durationUS < 0 || int64(len(m.Seconds)) > durationUS/time.Second.Microseconds()+1 {
		return false
	}
	begun, scheduled, failed := m.Sent, m.Sent, m.Failed
	inFlight := 0
	remaining := [10]int{m.Sent - m.Failed, m.RequestError.Count, m.BadResponse.Count, m.Overload.Count, m.Failure.Count, m.TimedOut, m.CutOff, m.Unreachable, m.Unclassified, m.ClientError}
	for _, sec := range m.Seconds {
		if sec.Warmup || sec.Aborted != 0 || sec.NotSentGenerator != 0 || sec.NotSentStream != 0 || sec.NotSentConnection != 0 || sec.Begun < 0 || sec.Begun > begun || sec.ScheduledSent != min(m.PlannedRPSHigh, scheduled) || sec.ScheduledFailed < 0 || sec.ScheduledFailed > sec.ScheduledSent || sec.ScheduledFailed > failed {
			return false
		}
		// The fixed-rate schedule begins at offset zero. Each full second has
		// exactly rate ticks, then at most the remaining ticks in the final
		// partial second, and zero in drain seconds.
		begun -= sec.Begun
		inFlight += sec.Begun // cumulative begins are bounded by m.Sent.
		scheduled -= sec.ScheduledSent
		failed -= sec.ScheduledFailed
		counts := [10]int{sec.Succeeded, sec.RequestError, sec.BadResponse, sec.Overload, sec.Failure, sec.TimedOut, sec.CutOff, sec.Unreachable, sec.Unclassified, sec.ClientError}
		for i, count := range counts {
			if count < 0 || count > remaining[i] || count > inFlight {
				return false
			}
			remaining[i] -= count
			inFlight -= count
		}
		if sec.InFlight != inFlight {
			return false
		}
	}
	return inFlight == 0 && begun == 0 && scheduled == 0 && failed == 0 && remaining == [10]int{}
}

// payloadTick is the exact scheduled offset of a constant-rate call. It uses
// the same floor as engine.Stage.offset, including sub-microsecond ticks. The
// caller has already checked that this index is inside the validated plan.
func payloadTick(index, rate uint64) time.Duration {
	hi, lo := bits.Mul64(index, uint64(time.Second))
	at, _ := bits.Div64(hi, lo, rate)
	return time.Duration(at) //nolint:gosec // index is below Ticks and offset < positive plan duration.
}

func payloadTimingOK(r *JSONReport, m *jsonMethod, c *config.Call, ticks uint64) bool {
	if r.DurationUS <= 0 || r.DurationUS >= math.MaxInt64/int64(time.Microsecond) || r.ClockStepNS <= 0 || r.Passport.OS != "linux" || r.Passport.GOMAXPROCS < 2 {
		return false
	}
	// The report truncates duration to whole microseconds; the true elapsed
	// interval may include the remaining 999 ns.
	elapsed := time.Duration(r.DurationUS)*time.Microsecond + time.Microsecond - time.Nanosecond
	rate := uint64(c.RPS) //nolint:gosec // validated positive fixed rate.
	if (m.LastAnswerAtUS != nil && (*m.LastAnswerAtUS < 0 || *m.LastAnswerAtUS > r.DurationUS)) || payloadTick(ticks-1, rate) > elapsed {
		return false
	}
	if int64(m.Observations) < metrics.MinCount(.99) || m.Latency.P99 == nil || m.Latency.P99.LowerBound {
		return false
	}
	q := m.Latency.P99
	// Verify the exact histogram's bucket upper endpoint, but bound its time
	// by its *lower* endpoint: the actual latency need not reach the upper edge.
	floor, ok := metrics.ExactBucketFloor(time.Duration(q.NS))
	if !ok || q.US != q.NS/1000 {
		return false
	}
	// For an exact p99 at least this many calls took at least the bucket floor.
	// Even assigning them to the earliest ticks, the last of those must fit.
	required := metrics.MinAbove(.99, int64(m.Observations))
	if required < 1 || uint64(required) > ticks || int64(m.Censored) >= required {
		return false
	}
	firstPossible := payloadTick(uint64(required-1), rate)
	if firstPossible > elapsed || floor > elapsed-firstPossible {
		return false
	}
	// Exact percentiles are monotonic. A lower-bound observation may instead
	// report its threshold or a bucket bottom: do not compare that representation
	// as though it were a measurement.
	var last int64
	for i, quantile := range []*jsonQuantile{m.Latency.Min, m.Latency.P50, m.Latency.P90, m.Latency.P95, q, m.Latency.P999, m.Latency.Max} {
		if quantile == nil {
			continue
		}
		if quantile.NS < 0 || quantile.US != quantile.NS/1000 {
			return false
		}
		if quantile.LowerBound {
			// An exact p99 means its measured rank lies at or below every
			// censored threshold. All lower ranks must therefore be exact.
			if i < 5 || time.Duration(quantile.NS) > elapsed {
				return false
			}
			continue
		}
		bottom, valid := metrics.ExactBucketFloor(time.Duration(quantile.NS))
		if !valid || bottom > elapsed || quantile.NS < last {
			return false
		}
		last = quantile.NS
	}
	return m.Latency.Min != nil && m.Latency.P50 != nil && r.ClockStepNS <= m.Latency.P50.NS/engine.ClockStepRatio && m.Latency.P90 != nil && m.Latency.P95 != nil && m.Latency.Max != nil && (m.Latency.P999 != nil) == (int64(m.Observations) >= metrics.MinCount(.999))
}

// The report writer bases tail_wait_cause on this exact production verdict.
// With one fixed method and no unsent calls its complete inputs are in the
// saved JSON. Never accept a declared cause that contradicts them. The
// preceding payload timing check has bounded the exact p99 to an HDR bucket;
// the without-waits value cannot exceed it, so Moved's arithmetic is safe.
func payloadWaitEvidenceOK(r *JSONReport, m *jsonMethod) bool {
	q := m.P99WithoutClientWaits
	if q == nil || q.NS < 0 || q.US != q.NS/1000 || q.NS > m.Latency.P99.NS {
		return false
	}
	if q.LowerBound {
		if m.Censored == 0 {
			return false
		}
	} else if _, ok := metrics.ExactBucketFloor(time.Duration(q.NS)); !ok {
		return false
	}
	verdict := tailWaitCause(engine.Report{
		Methods:             []engine.MethodReport{{P99: quantileOf(m.Latency.P99), P99WithoutClientWaits: quantileOf(q)}},
		GeneratorTailCalls:  r.ClientWaits.GeneratorTailCalls,
		StreamTailCalls:     r.ClientWaits.StreamTailCalls,
		ConnectionTailCalls: r.ClientWaits.ConnectionTailCalls,
	})
	return reflect.DeepEqual(verdict, r.TailWaitCause) && (verdict == nil || *verdict == string(engine.WaitConnection))
}
