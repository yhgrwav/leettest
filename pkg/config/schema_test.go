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
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/threshold"
)

// editorNode is the structural subset of the JSON Schema needed to compare
// it with config's raw YAML fields. It is not a JSON Schema validator.
type editorNode struct {
	Dialect     string                 `json:"$schema"`
	Ref         string                 `json:"$ref"`
	Defs        map[string]*editorNode `json:"$defs"`
	Type        json.RawMessage        `json:"type"`
	Description string                 `json:"description"`
	Properties  map[string]*editorNode `json:"properties"`
	Additional  json.RawMessage        `json:"additionalProperties"`
	Items       *editorNode            `json:"items"`
	Enum        []string               `json:"enum"`
	Minimum     *int64                 `json:"minimum"`
	Maximum     *int64                 `json:"maximum"`
	MaxItems    *int                   `json:"maxItems"`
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
	case typ.Kind() == reflect.Int || typ.Kind() == reflect.Int64:
		n.types(t, at, "integer")
	default:
		t.Errorf("%s: unhandled raw YAML type %s", at, typ)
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
	checkMax := func(def, key string, want int64) {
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
