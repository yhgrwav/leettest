// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cli

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// topLevelFields are the JSON names of a report type's fields.
func topLevelFields(typ reflect.Type) []string {
	var names []string
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// stabilityList is the list item of the page that starts with marker, its
// wrapped lines included: the field names in it, the marker's own span left out.
func stabilityList(t *testing.T, file, marker string) []string {
	t.Helper()

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	var item strings.Builder
	in := false
	for line := range strings.Lines(string(data)) {
		switch {
		case strings.HasPrefix(line, "- ") && strings.Contains(line, marker):
			in = true
		case in && !strings.HasPrefix(line, "  "):
			in = false
		}
		if in {
			item.WriteString(line)
		}
	}
	if item.Len() == 0 {
		t.Fatalf("%s has no list item with %s", file, marker)
	}
	var names []string
	for _, m := range codeSpan.FindAllStringSubmatch(item.String(), -1) {
		if !strings.Contains(m[1], ":") {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)

	return names
}

// The stability page promises the top-level JSON fields by name: the list must
// be the struct's, no field missing and none that is gone.
// Ground: contract — the 1.x promise names the fields a script may rely on.
func TestStability_ListsEveryTopLevelField(t *testing.T) {
	t.Parallel()

	reports := []struct {
		marker string
		typ    reflect.Type
	}{
		{"`mode: \"run\"`", reflect.TypeFor[JSONReport]()},
		{"`mode: \"breakpoint\"`", reflect.TypeFor[BreakpointReport]()},
	}
	for _, lang := range []string{"ru", "en", "de", "zh-CN"} {
		file := "../../docs/" + lang + "/stability.md"
		for _, r := range reports {
			want := topLevelFields(r.typ)
			got := stabilityList(t, file, r.marker)
			if !slices.Equal(got, want) {
				t.Errorf("%s, %s:\nmissing %v\nnot in the struct %v", file, r.marker,
					without(want, got), without(got, want))
			}
		}
	}
}

// without is what a has and b does not.
func without(a, b []string) []string {
	var out []string
	for _, s := range a {
		if !slices.Contains(b, s) {
			out = append(out, s)
		}
	}

	return out
}
