package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Ground: contract — docs/*/stability.md promises the top-level JSON fields of
// a run and of a search for all of 1.x; a field the code writes and the list
// leaves out is a field a script cannot rely on, and a listed field the code
// does not write is a broken promise.
func TestStabilityPage_ListsEveryTopLevelJSONField(t *testing.T) {
	cases := []struct {
		mode   string
		report any
	}{
		{"run", JSONReport{}},
		{"breakpoint", BreakpointReport{}},
	}
	for _, lang := range []string{"ru", "en", "de", "zh-CN"} {
		path := filepath.Join("..", "..", "docs", lang, "stability.md")
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			// Sorted: until a release the unreleased names stand on a
			// marked line of their own, out of the code's order.
			got := pageFields(t, string(page), c.mode)
			want := jsonFields(reflect.TypeOf(c.report))
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s, mode %q:\n page lists %v\n code writes %v", path, c.mode, got, want)
			}
		}
	}
}

var backticked = regexp.MustCompile("`([a-z0-9_]+)`")

// pageFields is the backticked names of the list item that starts with the
// mode's marker, continuation lines included, in page order.
func pageFields(t *testing.T, page, mode string) []string {
	t.Helper()
	marker := "`mode: \"" + mode + "\"`"
	lines := strings.Split(page, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "- ") || !strings.Contains(line, marker) {
			continue
		}
		item := line
		for _, next := range lines[i+1:] {
			if !strings.HasPrefix(next, "  ") {
				break
			}
			item += " " + next
		}
		var names []string
		for _, m := range backticked.FindAllStringSubmatch(item, -1) {
			names = append(names, m[1])
		}
		return names
	}
	t.Fatalf("no list item for mode %q", mode)
	return nil
}

func jsonFields(typ reflect.Type) []string {
	var names []string
	for i := range typ.NumField() {
		tag := typ.Field(i).Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}
