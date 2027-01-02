// Copyright 2027 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ghzimport

import (
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/yhgrwav/leettest/internal/authority"
	"github.com/yhgrwav/leettest/pkg/config"
)

const Warning = "import-ghz: proposed fixed-rate plan only; scheduling, concurrency and stop semantics differ from ghz (LeetTest may wait for in-flight calls). No target was contacted."

const Usage = `Usage:
  leettest import-ghz -- ghz --call pkg.Service/Method --rps 10 --duration 10s localhost:50051
  leettest import-ghz --config file.json

Converts a fixed-rate unary plan without running a command, reading referenced files or contacting a target.
Only caller-selected local JSON files and tokenized arguments are supported. TOML, count plans, explicit concurrency,
streaming options, metadata, unsafe TLS, templated or file-backed request bodies and unrelated options are refused.
Schema and TLS files are not opened; verify that the method is unary and review the YAML before running.
Use a file on local storage: mounts and physical filesystem locality are not certified.
`

var methodName = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*\.)+[A-Za-z_][A-Za-z0-9_]*/[A-Za-z_][A-Za-z0-9_]*$`)

type target struct {
	IP   string `json:"ip"`
	Port int    `json:"port"`
}

type proto struct {
	Files       []string `json:"files"`
	ImportPaths []string `json:"import_paths"`
}

type app struct {
	Target     target `json:"target"`
	TLS        bool   `json:"tls"`
	CA         string `json:"ca,omitempty"`
	Cert       string `json:"cert,omitempty"`
	Key        string `json:"key,omitempty"`
	ServerName string `json:"server_name,omitempty"`
	Authority  string `json:"authority,omitempty"`
	Proto      *proto `json:"proto,omitempty"`
	Protoset   string `json:"protoset,omitempty"`
}

type call struct {
	Method   string          `json:"method"`
	RPS      int             `json:"rps"`
	Duration string          `json:"duration"`
	Timeout  string          `json:"timeout"`
	Data     *map[string]any `json:"data,omitempty"`
}

type plan struct {
	App  app `json:"app"`
	Load struct {
		Calls []call `json:"calls"`
	} `json:"load"`
}

// Convert produces YAML only after parsing it with the normal config parser and
// checking the body roundtrip. args is argv, never interpreted as a shell string.
func Convert(args []string) ([]byte, error) {
	if err := validateArgs(args); err != nil {
		return nil, err
	}
	var (
		values map[string]any
		err    error
	)
	switch {
	case len(args) > 0 && args[0] == "--":
		values, err = parseArgs(args[1:])
	case len(args) == 2 && args[0] == "--config":
		values, err = fileValues(args[1])
	case len(args) == 1 && strings.HasPrefix(args[0], "--config="):
		values, err = fileValues(strings.TrimPrefix(args[0], "--config="))
	default:
		return nil, settingError("config", "choose --config file.json or -- followed by ghz arguments")
	}
	if err != nil {
		return nil, err
	}
	m, err := makePlan(values)
	if err != nil {
		return nil, err
	}
	return encode(m)
}

func fileValues(path string) (map[string]any, error) {
	raw, err := readConfig(path)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw, true)
}

func getString(v map[string]any, key, fallback string) (string, error) {
	raw, exists := v[key]
	if !exists {
		return fallback, nil
	}
	s, ok := raw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", settingError(key, "requires a nonempty string")
	}
	return s, nil
}

func makePlan(v map[string]any) (plan, error) {
	var m plan
	var err error
	m.App.Target, err = parseTarget(v)
	if err != nil {
		return m, err
	}
	if problem := readTLS(&m.App, v); problem != nil {
		return m, problem
	}
	if problem := readSchema(&m.App, v); problem != nil {
		return m, problem
	}
	c, err := readCall(v)
	if err != nil {
		return m, err
	}
	m.Load.Calls = []call{c}
	return m, nil
}

func parseTarget(v map[string]any) (target, error) {
	host, err := getString(v, "host", "")
	if err != nil {
		return target{}, err
	}
	ip, port, err := net.SplitHostPort(host)
	if err != nil || !authority.Valid(host) {
		return target{}, settingError("host", "requires a host:port or bracketed IPv6:port")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n <= 0 || n > 65535 {
		return target{}, settingError("host", "invalid port")
	}
	return target{IP: ip, Port: n}, nil
}

func readTLS(a *app, v map[string]any) error {
	a.TLS = true
	if raw, exists := v["insecure"]; exists {
		b, ok := raw.(bool)
		if !ok {
			return settingError("insecure", "requires a boolean")
		}
		a.TLS = !b
	}

	for _, f := range []struct {
		key string
		dst *string
	}{
		{"cacert", &a.CA}, {"cert", &a.Cert}, {"key", &a.Key},
	} {
		s, err := getString(v, f.key, "")
		if err != nil {
			return err
		}
		if s == "" {
			continue
		}
		if !a.TLS {
			return settingError(f.key, "requires TLS")
		}
		*f.dst, err = localPath(strings.TrimSpace(s), f.key)
		if err != nil {
			return err
		}
	}
	if (a.Cert == "") != (a.Key == "") {
		return settingError("cert/key", "both must be supplied")
	}
	cname, err := getString(v, "cname", "")
	if err != nil {
		return err
	}
	auth, err := getString(v, "authority", "")
	if err != nil {
		return err
	}
	if cname != "" {
		if !a.TLS || !authority.Valid(cname) {
			return settingError("cname", "requires TLS and a supported server name")
		}
		a.ServerName, a.Authority = cname, cname
	}
	if auth != "" {
		if a.TLS || !authority.Valid(auth) {
			return settingError("authority", "requires plaintext and a supported authority")
		}
		a.Authority = auth
	}
	return nil
}

func readSchema(a *app, v map[string]any) error {
	p, err := getString(v, "proto", "")
	if err != nil {
		return err
	}
	p = strings.TrimSpace(p)
	ps, err := getString(v, "protoset", "")
	if err != nil {
		return err
	}
	ps = strings.TrimSpace(ps)
	if p != "" && filepath.Ext(p) != ".proto" {
		return settingError("proto", "requires a .proto file")
	}
	if p != "" && ps != "" {
		return settingError("proto/protoset", "choose one schema source")
	}
	imports, exists := v["import-paths"]
	if exists && p == "" {
		return settingError("import-paths", "requires proto")
	}
	if ps != "" {
		a.Protoset, err = localPath(ps, "protoset")
		return err
	}
	if p == "" {
		return nil
	}
	file, err := localPath(p, "proto")
	if err != nil {
		return err
	}
	cwd, err := localPath(".", "proto")
	if err != nil {
		return err
	}
	paths := []string{filepath.Dir(file)}
	if paths[0] != cwd {
		paths = append(paths, cwd)
	}
	if exists {
		seen := make(map[string]bool, len(paths))
		for _, path := range paths {
			seen[path] = true
		}
		items, ok := imports.([]any)
		if !ok {
			return settingError("import-paths", "requires an array of local strings")
		}
		if len(items) > maxNodes {
			return settingError("import-paths", "path count exceeds structural budget")
		}
		remaining := maxPathBudget
		for _, raw := range items {
			s, ok := raw.(string)
			if !ok {
				return settingError("import-paths", "requires local path strings")
			}
			if s != strings.TrimSpace(s) {
				return settingError("import-paths", "ambiguous whitespace around a path")
			}
			// Bound total absolute-path resolution work, including repeated paths,
			// before allocating the expanded path. Reserve the cwd even if absolute.
			if len(s) > remaining || len(cwd)+1 > remaining-len(s) {
				return settingError("import-paths", "expanded path budget exceeded")
			}
			remaining -= len(s) + len(cwd) + 1
			abs, err := localPath(s, "import-paths")
			if err != nil {
				return err
			}
			if !seen[abs] {
				seen[abs] = true
				paths = append(paths, abs)
			}
		}
	}
	a.Proto = &proto{Files: []string{file}, ImportPaths: paths}
	return nil
}

func readCall(v map[string]any) (call, error) {
	var c call
	method, err := getString(v, "call", "")
	if err != nil {
		return c, err
	}
	if !strings.Contains(method, "/") {
		if dot := strings.LastIndex(method, "."); dot >= 0 {
			method = method[:dot] + "/" + method[dot+1:]
		}
	}
	if !methodName.MatchString(method) {
		return c, settingError("call", "requires a fully qualified gRPC method")
	}
	c.Method = method
	rawRate, ok := v["rps"].(json.Number)
	if !ok {
		return c, settingError("rps", "requires a positive whole number")
	}
	rate, err := strconv.Atoi(string(rawRate))
	if err != nil || rate <= 0 || strconv.Itoa(rate) != string(rawRate) {
		return c, settingError("rps", "requires a positive whole number")
	}
	c.RPS = rate
	for _, entry := range []struct {
		key, fallback string
		dst           *string
	}{
		{"duration", "", &c.Duration}, {"timeout", "20s", &c.Timeout},
	} {
		s, err := getString(v, entry.key, entry.fallback)
		if err != nil {
			return c, err
		}
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 || (entry.key == "timeout" && d >= time.Hour) {
			return c, settingError(entry.key, "requires a positive duration representable by LeetTest")
		}
		*entry.dst = d.String()
	}
	for _, entry := range []struct{ key, value string }{
		{"load-schedule", "const"}, {"concurrency-schedule", "const"}, {"duration-stop", "wait"},
	} {
		if raw, ok := v[entry.key]; ok && raw != entry.value {
			return c, settingError(entry.key, "unsupported setting value")
		}
	}
	if raw, exists := v["data"]; exists {
		body, ok := raw.(map[string]any)
		if !ok || containsTemplate(body) {
			return c, settingError("data", "requires a static single JSON object without templates")
		}
		c.Data = &body
	}
	return c, nil
}

func containsTemplate(v any) bool {
	switch value := v.(type) {
	case string:
		return strings.Contains(value, "{{") || strings.Contains(value, "}}")
	case []any:
		return slices.ContainsFunc(value, containsTemplate)
	case map[string]any:
		for k, x := range value {
			if containsTemplate(k) || containsTemplate(x) {
				return true
			}
		}
	}
	return false
}

// encode validates the converted plan without opening a schema, certificate or
// payload file. Never return an underlying parser error that could quote inputs.
func encode(m plan) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			out = nil
			err = settingError("data", "cannot represent the plan as YAML")
		}
	}()
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, settingError("data", "cannot represent the plan as JSON")
	}
	if len(raw) > maxEncoded {
		return nil, settingError("config", "encoded plan exceeds size budget")
	}
	out, err = yaml.JSONToYAML(raw)
	if err != nil {
		return nil, settingError("data", "cannot represent the plan as YAML")
	}
	if len(out) > maxEncoded {
		return nil, settingError("config", "encoded YAML exceeds size budget")
	}
	got, err := config.Parse(out)
	if err != nil {
		return nil, validationError(err)
	}
	c := m.Load.Calls[0]
	if !planMatches(m, got) {
		return nil, settingError("config", "converted settings changed during validation")
	}
	if c.Data != nil {
		data, err := json.Marshal(got.Load.Calls[0].Data)
		if err != nil {
			return nil, settingError("data", "cannot represent the body without changing values")
		}
		decoded, err := decodeObject(data, false)
		if err != nil || !sameJSON(*c.Data, decoded) {
			return nil, settingError("data", "cannot represent the body without changing values")
		}
	}
	return out, nil
}

func validationError(err error) error {
	switch {
	case errors.Is(err, config.ErrInvalidMethod):
		return settingError("call", "method rejected by LeetTest")
	case errors.Is(err, config.ErrInvalidRPS), errors.Is(err, config.ErrFractionalRPS):
		return settingError("rps", "rate rejected by LeetTest")
	case errors.Is(err, config.ErrInvalidDuration):
		return settingError("duration", "duration rejected by LeetTest")
	case errors.Is(err, config.ErrInvalidTimeout), errors.Is(err, config.ErrTimeoutTooLong):
		return settingError("timeout", "timeout rejected by LeetTest")
	case errors.Is(err, config.ErrInvalidAuthority):
		return settingError("authority", "authority rejected by LeetTest")
	default:
		return settingError("data/config", "converted plan rejected by LeetTest")
	}
}

func planMatches(m plan, got *config.MasterConfig) bool {
	a, b := m.App, got.App
	if a.Target.IP != b.Target.IP || a.Target.Port != b.Target.Port || a.TLS != b.UseTLS ||
		a.CA != b.CA || a.Cert != b.Cert || a.Key != b.Key || a.ServerName != b.ServerName ||
		a.Authority != b.Authority {
		return false
	}
	if (a.Proto == nil) != (b.Proto == nil) || (a.Proto != nil &&
		(!slices.Equal(a.Proto.Files, b.Proto.Files) || !slices.Equal(a.Proto.ImportPaths, b.Proto.ImportPaths))) {
		return false
	}
	if (a.Protoset != "") != (b.RawProtoset != nil) || (b.RawProtoset != nil && *b.RawProtoset != a.Protoset) {
		return false
	}
	if len(got.Load.Calls) != 1 {
		return false
	}
	c, d := m.Load.Calls[0], got.Load.Calls[0]
	return c.Method == d.Method && c.RPS == int(d.RPS) && c.Duration == d.Duration.String() && c.Timeout == d.Timeout.String()
}

// Decimal canonicalization uses strings and bounded integer exponents, not
// arbitrary-precision powers of ten or floating-point equality. Exponent and
// trailing-zero notation may change; a numeric value may not.
func numberKey(n json.Number) (string, bool) {
	s := strings.ToLower(string(n))
	mantissa, exponent, hasExponent := strings.Cut(s, "e")
	exp := int64(0)
	if hasExponent {
		var err error
		exp, err = strconv.ParseInt(exponent, 10, 32)
		if err != nil {
			return "", false
		}
	}
	mantissa, negative := strings.CutPrefix(mantissa, "-")
	intPart, fraction, _ := strings.Cut(mantissa, ".")
	s = strings.TrimLeft(intPart+fraction, "0")
	if s == "" {
		return "0", true
	}
	trimmed := strings.TrimRight(s, "0")
	exp += int64(len(s) - len(trimmed) - len(fraction))
	if negative {
		trimmed = "-" + trimmed
	}
	return trimmed + "e" + strconv.FormatInt(exp, 10), true
}

func sameJSON(x, y any) bool {
	switch a := x.(type) {
	case json.Number:
		b, ok := y.(json.Number)
		if !ok {
			return false
		}
		ka, oka := numberKey(a)
		kb, okb := numberKey(b)
		return oka && okb && ka == kb
	case map[string]any:
		b, ok := y.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for k, v := range a {
			w, found := b[k]
			if !found || !sameJSON(v, w) {
				return false
			}
		}
		return true
	case []any:
		b, ok := y.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i, v := range a {
			if !sameJSON(v, b[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(x, y)
	}
}
