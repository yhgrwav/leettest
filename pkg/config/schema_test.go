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
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/threshold"
)

// editorNode is the structural subset of the JSON Schema needed to compare
// it with config's raw YAML fields. It is not a JSON Schema validator.
type editorNode struct {
	Dialect       string                 `json:"$schema"`
	Ref           string                 `json:"$ref"`
	Defs          map[string]*editorNode `json:"$defs"`
	Type          json.RawMessage        `json:"type"`
	Description   string                 `json:"description"`
	Properties    map[string]*editorNode `json:"properties"`
	Additional    json.RawMessage        `json:"additionalProperties"`
	Items         *editorNode            `json:"items"`
	Enum          []string               `json:"enum"`
	Minimum       *int64                 `json:"minimum"`
	Maximum       *uint64                `json:"maximum"`
	MaxItems      *int                   `json:"maxItems"`
	Pattern       string                 `json:"pattern"`
	Const         json.RawMessage        `json:"const"`
	MinProperties *int                   `json:"minProperties"`
	PropertyNames *editorNode            `json:"propertyNames"`
	MinLength     *int                   `json:"minLength"`
	If            *editorNode            `json:"if"`
	Then          *editorNode            `json:"then"`
	Else          *editorNode            `json:"else"`
	Not           *editorNode            `json:"not"`
	AnyOf         []*editorNode          `json:"anyOf"`
	Examples      []any                  `json:"examples"`
	Required      []string               `json:"required"`
}

func readEditorSchema(t *testing.T) *editorNode {
	t.Helper()

	b, err := os.ReadFile("../../config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var root editorNode
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	if root.Dialect != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected editor schema dialect %q", root.Dialect)
	}
	return &root
}

func (n *editorNode) resolved(t *testing.T, root *editorNode, at string) *editorNode {
	t.Helper()

	if n == nil {
		t.Fatalf("%s: missing schema", at)
	}
	if n.Ref == "" {
		return n
	}
	name, ok := strings.CutPrefix(n.Ref, "#/$defs/")
	if !ok || root.Defs[name] == nil || root.Defs[name].Ref != "" {
		t.Fatalf("%s: unresolved or nonlocal schema reference %q", at, n.Ref)
	}
	return root.Defs[name]
}

func (n *editorNode) types(t *testing.T, at string, want ...string) {
	t.Helper()

	var got []string
	if len(n.Type) > 0 {
		var single string
		if err := json.Unmarshal(n.Type, &single); err == nil {
			got = []string{single}
		} else if err := json.Unmarshal(n.Type, &got); err != nil {
			t.Fatalf("%s: invalid schema type: %v", at, err)
		}
	}
	// A documented value can also be optional/null at this path.
	got = slices.DeleteFunc(got, func(kind string) bool { return kind == "null" })
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: schema types %v, want %v", at, got, want)
	}
}

func (n *editorNode) closed(t *testing.T, at string, keys []string) {
	t.Helper()

	n.types(t, at, "object")
	if string(n.Additional) != "false" {
		t.Errorf("%s: the config's closed object must reject unknown keys", at)
	}
	for _, key := range keys {
		if n.Properties[key] == nil {
			t.Errorf("%s: schema missing YAML key %q", at, key)
		}
	}
	for key, prop := range n.Properties {
		if !slices.Contains(keys, key) {
			t.Errorf("%s: schema names unknown YAML key %q", at, key)
		}
		if prop == nil || prop.Description == "" {
			t.Errorf("%s.%s: no editor hint", at, key)
		}
	}
}

func (n *editorNode) mapValue(t *testing.T, root *editorNode, at string) *editorNode {
	t.Helper()

	n.types(t, at, "object")
	var value editorNode
	if err := json.Unmarshal(n.Additional, &value); err != nil || len(n.Additional) == 0 || len(n.Properties) != 0 {
		t.Fatalf("%s: user-keyed map must have a value schema, not a closed property list", at)
	}
	return (&value).resolved(t, root, at+".*")
}

var (
	editorRateType        = reflect.TypeFor[Rate]()
	editorConnectionsType = reflect.TypeFor[ConnectionCount]()
	editorDurationType    = reflect.TypeFor[time.Duration]()
	editorPassType        = reflect.TypeFor[Pass]()
	editorSearchPassType  = reflect.TypeFor[BreakpointPass]()
)

// checkEditorShape follows the actual raw yaml tags including structs nested
// inside lists and maps. Named types whose YAML differs from Go's shape, and
// the hand-written pass keys, are explicit rather than silently skipped.
func checkEditorShape(t *testing.T, root, n *editorNode, typ reflect.Type, at string) {
	t.Helper()

	n = n.resolved(t, root, at)
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	switch {
	case typ == editorRateType || typ == editorConnectionsType || at == "app.target.port":
		n.types(t, at, "integer", "string")
	case typ == editorDurationType:
		n.types(t, at, "string")
	case typ == editorPassType:
		if at == "load.calls[].pass" {
			call := root.Defs["Call"]
			if call.If == nil || !slices.Equal(call.If.Required, []string{"stream"}) || call.Then == nil || call.Else == nil {
				t.Fatal("Call.pass must select the threshold schema by RPC kind")
			}
			n = call.Else.Properties["pass"].resolved(t, root, at)
			streamPass := call.Then.Properties["pass"].resolved(t, root, at)
			streamPass.closed(t, at, []string{"errors", "streaming"})
			streamPass.Properties["errors"].resolved(t, root, at+".errors").types(t, at+".errors", "string")
		}
		keys := []string{string(threshold.Errors)}
		for _, k := range latencyKeys {
			keys = append(keys, string(k))
		}
		n.closed(t, at, keys)
		for _, key := range keys {
			n.Properties[key].resolved(t, root, at+"."+key).types(t, at+"."+key, "string")
		}
	case typ == editorSearchPassType:
		n.closed(t, at, []string{"held_rps"})
		n.Properties["held_rps"].resolved(t, root, at+".held_rps").types(t, at+".held_rps", "integer")
	case at == "labels":
		n.mapValue(t, root, at).types(t, at+".*", "string")
	case at == "load.stop_on_errors" || at == "load.breakpoint.errors_limit":
		n.types(t, at, "string")
	case typ.Kind() == reflect.Struct:
		checkEditorFields(t, root, n, typ, at)
	case typ.Kind() == reflect.Slice:
		n.types(t, at, "array")
		checkEditorShape(t, root, n.Items, typ.Elem(), at+"[]")
	case typ.Kind() == reflect.Map:
		checkEditorShape(t, root, n.mapValue(t, root, at), typ.Elem(), at+".*")
	case typ.Kind() == reflect.Interface && strings.HasSuffix(at, ".expect.*"):
		checkEditorExpectRule(t, n, at)
	case typ.Kind() == reflect.Interface && strings.HasSuffix(at, ".data"):
		// Request bodies can be any JSON shape (including scalar well-known
		// types); their own property names cannot be known by this schema.
		n.types(t, at)
		if len(n.Properties) > 0 || len(n.Additional) > 0 {
			t.Errorf("%s: arbitrary payload has been restricted", at)
		}
	case typ.Kind() == reflect.String:
		n.types(t, at, "string")
	case typ.Kind() == reflect.Bool:
		n.types(t, at, "boolean")
	case typ.Kind() == reflect.Float64:
		n.types(t, at, "number")
	case typ.Kind() == reflect.Int || typ.Kind() == reflect.Int64 || typ.Kind() == reflect.Uint64:
		n.types(t, at, "integer")
	default:
		t.Errorf("%s: unhandled raw YAML type %s", at, typ)
	}
}

// checkEditorExpectRule is the grammar of one reply field check. A scalar
// may have any of the three JSON scalar kinds except null, or exactly one
// operator object. Field-specific types and Go regexp are runtime checks.
func checkEditorExpectRule(t *testing.T, n *editorNode, at string) {
	t.Helper()
	if len(n.AnyOf) != 3 {
		t.Fatalf("%s: want scalar, not_empty and regex alternatives", at)
	}
	n.AnyOf[0].types(t, at+" scalar", "string", "number", "boolean")
	for i, key := range []string{"not_empty", "regex"} {
		op := n.AnyOf[i+1]
		op.closed(t, at+"."+key, []string{key})
		if !slices.Equal(op.Required, []string{key}) {
			t.Errorf("%s: operator %s must be required", at, key)
		}
		prop := op.Properties[key]
		if prop == nil {
			continue
		}
		if key == "not_empty" {
			prop.types(t, at+"."+key, "boolean")
			if string(prop.Const) != "true" {
				t.Errorf("%s: not_empty must be true", at)
			}
		} else {
			prop.types(t, at+"."+key, "string")
		}
	}
}

// Ground: contract - presence of the expect key must not turn a misspelled,
// empty, or multi-operator check into an accepted editor configuration.
func TestEditorSchema_ExpectRequiresAFieldAndOneOperator(t *testing.T) {
	root := readEditorSchema(t)
	for _, def := range []string{"Call", "Step"} {
		at := def + ".expect"
		n := root.Defs[def].Properties["expect"].resolved(t, root, at)
		if n.MinProperties == nil || *n.MinProperties != 1 {
			t.Errorf("%s: an empty expect must be refused", at)
		}
		if n.PropertyNames == nil || n.PropertyNames.MinLength == nil || *n.PropertyNames.MinLength != 1 {
			t.Errorf("%s: an empty path must be refused", at)
		}
		checkEditorExpectRule(t, n.mapValue(t, root, at), at+".*")
	}
}

func checkEditorFields(t *testing.T, root, node *editorNode, typ reflect.Type, at string) {
	t.Helper()

	var keys []string
	for field := range typ.Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
		if key == "-" {
			continue
		}
		if key == "" {
			if field.IsExported() {
				t.Errorf("%s: exported config field %s needs an explicit yaml tag", at, field.Name)
			}
			continue
		}
		keys = append(keys, key)
		if property := node.Properties[key]; property != nil {
			path := key
			if at != "" {
				path = at + "." + key
			}
			checkEditorShape(t, root, property, field.Type, path)
		}
	}
	node.closed(t, at, keys)
}

// Ground: contract — all raw config keys must get editor hints; no generated
// Go field can accidentally become an advertised YAML key.
func TestEditorSchema_MatchesRawYAML(t *testing.T) {
	root := readEditorSchema(t)
	checkEditorShape(t, root, root, reflect.TypeFor[MasterConfig](), "")
}

// The editor must recognize the options and all thresholds in both shipped
// streaming examples. No target is contacted: Parse checks the runtime model.
func TestEditorSchema_StreamExamples(t *testing.T) {
	root := readEditorSchema(t)
	for _, file := range []string{"../../examples/server-stream.yaml", "../../examples/ru/server-stream.yaml"} {
		t.Run(file, func(t *testing.T) {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := Parse(b)
			if err != nil {
				t.Fatal(err)
			}
			c := &cfg.Load.Calls[0]
			if c.Stream == nil || c.RawPass == nil {
				t.Fatal("example lacks stream or pass")
			}
			call := root.Defs["Call"]
			block := call.Properties["stream"].resolved(t, root, "stream")
			if !slices.Equal(block.Required, []string{"max_duration"}) {
				t.Errorf("stream requires max_duration")
			}
			maxMessages := block.Properties["max_messages"]
			if maxMessages == nil || maxMessages.Minimum == nil || *maxMessages.Minimum != 1 || maxMessages.Maximum == nil || *maxMessages.Maximum != ^uint64(0) {
				t.Error("max_messages must fit a positive uint64")
			}
			if call.Then == nil {
				t.Fatal("missing stream pass schema")
			}
			pass := call.Then.Properties["pass"].resolved(t, root, "pass")
			rules := pass.Properties["streaming"].resolved(t, root, "pass.streaming")
			if pass.MinProperties == nil || *pass.MinProperties != 1 || rules.MinProperties == nil || *rules.MinProperties != 1 {
				t.Error("empty pass and pass.streaming must be refused")
			}
			limits, ok := (*c.RawPass)["streaming"].(map[string]any)
			if !ok || len(limits) == 0 {
				t.Fatal("example has no streaming limits")
			}
			keys := slices.Sorted(maps.Keys(limits))
			rules.closed(t, "pass.streaming", keys)
			for _, key := range keys {
				n := rules.Properties[key].resolved(t, root, key)
				switch key {
				case "messages_per_second_min":
					n.types(t, key, "number")
				case "stalled_max", "unexpected_breaks_max":
					n.types(t, key, "integer")
				default:
					n.types(t, key, "string")
					continue
				}
				if n.Minimum == nil || *n.Minimum != 0 {
					t.Errorf("%s must be nonnegative", key)
				}
			}
		})
	}
}

// Ground: boundary — the schema's key enums and numeric bounds that have Go
// constants must follow them, including the narrower order list on a step.
func TestEditorSchema_MatchesConfigLimits(t *testing.T) {
	root := readEditorSchema(t)
	checkEnum := func(def, key string, want ...string) {
		t.Helper()
		n := root.Defs[def].Properties[key].resolved(t, root, def+"."+key)
		slices.Sort(want)
		got := slices.Clone(n.Enum)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s.%s enum = %v, want %v", def, key, got, want)
		}
	}
	checkMax := func(def, key string, want uint64) {
		t.Helper()
		n := root.Defs[def].Properties[key].resolved(t, root, def+"."+key)
		if n.Maximum == nil || *n.Maximum != want {
			t.Errorf("%s.%s maximum = %v, want %d", def, key, n.Maximum, want)
		}
	}
	checkEnum("App", "mode", ModeLocal, ModeReal)
	checkEnum("Call", "dataset_order", DatasetOrderFile, DatasetOrderRandom, DatasetOrderWeighted, DatasetOrderZipf)
	checkEnum("Step", "dataset_order", DatasetOrderFile, DatasetOrderRandom)
	checkMax("Call", "dataset_seed", MaxDatasetSeed)
	checkMax("Step", "dataset_seed", MaxDatasetSeed)
	checkMax("Pool", "max_records", MaxPoolRecords)
	checkMax("App", "connections", maxConnections)
	n := root.Defs["Call"].Properties["stages"]
	if n.MaxItems == nil || *n.MaxItems != maxStages {
		t.Errorf("Call.stages maximum count must match %d", maxStages)
	}
}

// Ground: contract — an explicit idle timeout must not be suggested as the
// default when the core refuses it. Compare the editor's simple duration
// refusals and examples with Parse; compound-duration arithmetic still
// belongs to the runtime parser.
func TestEditorSchema_IdleTimeout(t *testing.T) {
	root := readEditorSchema(t)
	app := root.Defs["App"]
	property := app.Properties["idle_timeout"]
	node := property.resolved(t, root, "app.idle_timeout")
	if !strings.Contains(property.Description, MinIdleTimeout.String()) || !strings.Contains(property.Description, "omit") ||
		!strings.Contains(property.Description, "30m") {
		t.Errorf("idle_timeout hint must name its minimum and omission default, got %q", property.Description)
	}
	if slices.Contains(app.Required, "idle_timeout") {
		t.Error("idle_timeout must be optional")
	}
	if node == root.Defs["Duration"] {
		t.Error("idle_timeout must not inherit generic 0s/subsecond examples")
	}
	base := `app:
  target: {ip: localhost, port: 1}
  tls: false
load:
  calls:
    - method: sample.Service/Call
      rps: 10
      duration: 1s
`
	if cfg, err := Parse([]byte(base)); err != nil || cfg.App.RawIdleTimeout != nil || cfg.App.IdleTimeout != 0 {
		t.Fatalf("omitted idle_timeout did not keep default: %v", err)
	}

	pattern := regexp.MustCompile(node.Pattern)
	var refused []*regexp.Regexp
	if node.Not != nil {
		for _, branch := range node.Not.AnyOf {
			refused = append(refused, regexp.MustCompile(branch.Pattern))
		}
	}
	schemaAllows := func(text string) bool {
		return pattern.MatchString(text) && !slices.ContainsFunc(refused, func(r *regexp.Regexp) bool { return r.MatchString(text) })
	}
	coreAllows := func(text string) bool {
		t.Helper()
		written := strings.Replace(base, "  tls: false\n", "  tls: false\n  idle_timeout: "+strconv.Quote(text)+"\n", 1)
		_, err := Parse([]byte(written))
		if err != nil && !errors.Is(err, ErrInvalidIdleTimeout) {
			t.Fatalf("idle_timeout %q: unexpected core error: %v", text, err)
		}
		return err == nil
	}
	for _, text := range []string{"0", "0s", "0ms0us", "-1s", "999ms", ".5s", "999999us", "999999999ns",
		MinIdleTimeout.String(), "1000ms", "500ms500ms", "30m"} {
		if got, want := schemaAllows(text), coreAllows(text); got != want {
			t.Errorf("idle_timeout %q: schema accepts = %v, core accepts = %v", text, got, want)
		}
	}
	if len(node.Examples) == 0 {
		t.Error("idle_timeout needs an accepted duration example")
	}
	for _, example := range node.Examples {
		text, ok := example.(string)
		if !ok || !schemaAllows(text) || !coreAllows(text) {
			t.Errorf("idle_timeout suggests an unaccepted example: %v", example)
		}
	}
}

// Ground: contract — stages replace both keys as written, even when YAML
// would decode one to zero. A search's method-only call remains legal.
func TestEditorSchema_StagesExcludeWrittenRates(t *testing.T) {
	root := readEditorSchema(t)
	call := root.Defs["Call"]
	var exclusions []*editorNode
	if call.Not != nil {
		exclusions = call.Not.AnyOf
	}
	const (
		base = `app:
  target: {ip: localhost, port: 1}
  tls: false
load:
  calls:
    - method: sample.Service/Call
`
		profile = `      stages:
        - from: 0
          to: 10
          duration: 1s
`
	)
	for _, tc := range []struct {
		name, tail string
		keys       []string
	}{
		{"stages alone", profile, []string{"method", "stages"}},
		{"stages with rps", profile + "      rps: 10\n", []string{"method", "stages", "rps"}},
		{"stages with zero rps", profile + "      rps: 0\n", []string{"method", "stages", "rps"}},
		{"stages with duration", profile + "      duration: 1s\n", []string{"method", "stages", "duration"}},
		{"stages with zero duration", profile + "      duration: 0s\n", []string{"method", "stages", "duration"}},
		{"stages with empty rps", profile + "      rps:\n", []string{"method", "stages", "rps"}},
		{"ordinary call", "      rps: 10\n      duration: 1s\n", []string{"method", "rps", "duration"}},
		{"search call", "  breakpoint: {from: 100, to: 200, hold: 10s}\n", []string{"method"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(base + tc.tail))
			if err != nil && !errors.Is(err, ErrStages) {
				t.Fatalf("unexpected core error: %v", err)
			}
			// The Call schema expresses these exclusions as unconditional
			// required-key sets rather than value tests.
			excluded := slices.ContainsFunc(exclusions, func(rule *editorNode) bool {
				if len(rule.Required) == 0 || len(rule.Properties) != 0 {
					return false
				}
				for _, key := range rule.Required {
					if !slices.Contains(tc.keys, key) {
						return false
					}
				}
				return true
			})
			if excluded != (err != nil) {
				t.Errorf("schema excludes key combination = %v, core error = %v", excluded, err)
			}
		})
	}
}

// Ground: contract — schema references inside conditional subschemas are
// just as important as field references. A config editor needs no other file
// or remote schema dependency, and a mistyped local definition is not usable.
func TestEditorSchema_AllReferencesLocal(t *testing.T) {
	root := readEditorSchema(t)
	raw, err := os.ReadFile("../../config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if item, has := v["$ref"]; has {
				ref, isString := item.(string)
				name, local := strings.CutPrefix(ref, "#/$defs/")
				if !isString || !local || root.Defs[name] == nil {
					t.Errorf("schema has a nonlocal or unresolved reference: %v", item)
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(doc)
}
