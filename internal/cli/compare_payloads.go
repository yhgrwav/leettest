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
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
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
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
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
	for k, v := range call.Data {
		s.field = k
		f := method.Input.Fields().ByName(protoreflect.Name(k))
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
	if err = reportinput.CheckUnique(raw); err != nil {
		return s, errors.New("invalid or ambiguous JSON report")
	}
	if !hasPayloadObservations(raw) {
		return s, errors.New("report lacks explicit outcome counts or p99 precision")
	}
	if err = json.Unmarshal(raw, &s.report); err != nil {
		return s, errors.New("invalid JSON report")
	}
	if s.report.Passport == nil || s.report.Passport.ConfigSHA256 != fmt.Sprintf("%x", sha256.Sum256(c)) {
		return s, errors.New("report passport does not match these exact config bytes")
	}
	if err := checkPayloadReport(&s, cfg); err != nil {
		return s, err
	}
	return s, nil
}

// Older or partial reports must not turn a missing counter into a measured
// zero, or a missing precision qualifier into an exact p99.
func hasPayloadObservations(raw []byte) bool {
	type counts struct {
		Failed  *int `json:"failed"`
		Aborted *int `json:"aborted"`
		NotSent *int `json:"not_sent"`
	}
	var proof struct {
		counts
		Methods []struct {
			counts
			Latency struct {
				P99 struct {
					NS         *int64 `json:"ns"`
					LowerBound *bool  `json:"lower_bound"`
				} `json:"p99"`
			} `json:"latency"`
		} `json:"methods"`
	}
	if json.Unmarshal(raw, &proof) != nil || len(proof.Methods) != 1 {
		return false
	}
	present := func(c counts) bool { return c.Failed != nil && c.Aborted != nil && c.NotSent != nil }
	m := proof.Methods[0]
	return present(proof.counts) && present(m.counts) && m.Latency.P99.NS != nil && m.Latency.P99.LowerBound != nil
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
	if r.SchemaVersion != JSONSchemaVersion || r.Mode != ModeRun || r.Outcome != OutcomeComplete || len(r.InvalidReasons) != 0 || r.StopReason != nil || r.CapHit != nil || len(r.Unchecked) != 0 || len(r.Flows) != 0 || len(r.Scenarios) != 0 || len(r.Methods) != 1 || r.MethodsSource == nil || *r.MethodsSource != SourceProtoset {
		return errors.New("need a complete, valid, real single-method protoset run")
	}
	p := r.Passport
	if r.Settings.Mode != cfg.App.Mode || r.Settings.Connections != cfg.App.Connections || r.Settings.StopOnErrors != nil || r.Settings.MaxInFlight <= 0 || r.LeetTestVersion == "" || p.OS == "" || p.Arch == "" || p.NumCPU <= 0 || p.GOMAXPROCS <= 0 || p.GoVersion == "" || r.Target != string(cfg.App.Address) {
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
	if m.InvalidReason != nil || heldBackBy(*r, m) != "" || r.NotSent != 0 || r.Aborted != 0 || m.NotSent != 0 || m.Aborted != 0 || m.Sent <= 0 || m.Sent != r.Sent || m.Failed != r.Failed || m.Failed < 0 || m.Failed > m.Sent || int64(m.Observations) < metrics.MinCount(.99) || m.Observations > m.Sent || m.Latency.P99 == nil || m.Latency.P99.LowerBound || m.Latency.P99.NS < 0 {
		return errors.New("no usable exact p99 and complete call counts")
	}
	if cfg.App.Compression == "" {
		if r.Settings.Compression != nil || m.RequestBytes != nil {
			return errors.New("report compression differs from config")
		}
	} else if r.Settings.Compression == nil || *r.Settings.Compression != cfg.App.Compression || m.RequestBytes == nil || m.RequestBytes.Raw != float64(s.size) {
		return errors.New("reported uncompressed request size or compression differs from config")
	}
	start, err := time.Parse(time.RFC3339Nano, r.StartedAt)
	if err != nil || r.DurationUS <= 0 || r.DurationUS >= math.MaxInt64/int64(time.Microsecond) {
		return errors.New("recorded run interval is missing or invalid")
	}
	s.start = start
	// Whole microseconds truncate the observed end. Do not infer separation
	// inside the last microsecond.
	s.end = start.Add(time.Duration(max(d, r.DurationUS)) * time.Microsecond).Add(time.Microsecond - time.Nanosecond)
	return nil
}
