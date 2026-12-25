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
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

func buildOrder(t *testing.T, tpl *engine.Template, seq uint64) map[string]string {
	t.Helper()

	msg := decodeOrder(t, tpl.Build(seq))
	out := map[string]string{}

	for _, name := range []string{"id", "note", "ref"} {
		out[name] = fieldOf(msg, name).String()
	}

	return out
}

// Ground: contract — {{int:MIN:MAX}} is a number from MIN to MAX, both ends
// included, in a string and as the whole value of a number field.
func TestTemplateInt_StaysInsideTheRangeAndReachesBothEnds(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"count": "{{int:-2:2}}", "id": "{{uuid}}"})
	seen := map[int64]bool{}

	for seq := uint64(1); seq <= 500; seq++ {
		n := fieldOf(decodeOrder(t, tpl.Build(seq)), "count").Int()
		if n < -2 || n > 2 {
			t.Fatalf("count = %d, want from -2 to 2", n)
		}
		seen[n] = true
	}

	if len(seen) != 5 {
		t.Errorf("500 requests gave %d different numbers, want all 5 of -2..2", len(seen))
	}
}

func TestTemplateInt_InAStringAndASingleValueRange(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"note": "n-{{int:10:99}}-{{int:7:7}}", "id": "{{uuid}}"})
	re := regexp.MustCompile(`^n-[1-9]\d-7$`)

	for seq := uint64(1); seq <= 100; seq++ {
		if got := buildOrder(t, tpl, seq)["note"]; !re.MatchString(got) {
			t.Fatalf("note = %q, want n-<10..99>-7", got)
		}
	}
}

func TestTemplateInt_TheWholeInt64RangeDoesNotOverflow(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{
		"big": "{{int:-9223372036854775808:9223372036854775807}}", "note": "{{int:-9223372036854775808:9223372036854775807}}",
	})

	for seq := uint64(1); seq <= 200; seq++ {
		msg := decodeOrder(t, tpl.Build(seq))
		if _, err := strconv.ParseInt(fieldOf(msg, "note").String(), 10, 64); err != nil {
			t.Fatalf("note is not an int64: %v", err)
		}
	}
}

// Ground: contract — a number field takes an int only if the whole range fits it,
// checked at start from the descriptor, not at the first request.
func TestTemplateInt_RangeMustFitTheField(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		text  string
		fits  bool
	}{
		{"int32 inside", "count", "{{int:-2147483648:2147483647}}", true},
		{"int32 above", "count", "{{int:1:2147483648}}", false},
		{"int32 below", "count", "{{int:-2147483649:1}}", false},
		{"uint32 inside", "u32", "{{int:0:4294967295}}", true},
		{"uint32 negative", "u32", "{{int:-1:5}}", false},
		{"uint32 above", "u32", "{{int:0:4294967296}}", false},
		{"uint64 non-negative", "u64", "{{int:0:9223372036854775807}}", true},
		{"uint64 negative", "u64", "{{int:-1:5}}", false},
		{"int64 whole", "big", "{{int:-9223372036854775808:9223372036854775807}}", true},
		{"with text around", "count", "a{{int:1:2}}", false},
		{"in bytes", "payload", "{{int:1:2}}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := attachOrder(t, orderCall(templatesOn(), map[string]any{tc.field: tc.text, "id": "{{uuid}}"}))

			if tc.fits && err != nil {
				t.Fatalf("error = %v, want none", err)
			}
			if !tc.fits && !errors.Is(err, ErrTemplateField) {
				t.Fatalf("error = %v, want ErrTemplateField", err)
			}
		})
	}
}

// Ground: contract — {{str:N}} is N characters of a-z, A-Z, 0-9, new for every
// placeholder and every request.
func TestTemplateStr_LengthAlphabetAndNewEveryTime(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"id": "{{str:16}}", "note": "{{str:16}}", "ref": "x{{str:1}}{{str:1024}}"})
	alphabet := regexp.MustCompile(`^[a-zA-Z0-9]+$`)
	seenID := map[string]bool{}

	for seq := uint64(1); seq <= 50; seq++ {
		got := buildOrder(t, tpl, seq)

		if len(got["id"]) != 16 || !alphabet.MatchString(got["id"]) {
			t.Fatalf("id = %q, want 16 characters of a-zA-Z0-9", got["id"])
		}
		if got["id"] == got["note"] {
			t.Fatalf("two {{str:16}} in one body are equal: %q", got["id"])
		}
		if len(got["ref"]) != 1+1+1024 {
			t.Fatalf("ref has %d characters, want 1026", len(got["ref"]))
		}
		seenID[got["id"]] = true
	}

	if len(seenID) != 50 {
		t.Errorf("50 requests gave %d different ids", len(seenID))
	}
}

func TestTemplateStr_InANumberFieldIsAnError(t *testing.T) {
	_, err := attachOrder(t, orderCall(templatesOn(), map[string]any{"count": "{{str:4}}", "id": "{{uuid}}"}))
	if !errors.Is(err, ErrTemplateField) {
		t.Fatalf("error = %v, want ErrTemplateField", err)
	}
}

// Ground: contract — {{now}} is the UTC time in RFC 3339 to the second;
// {{now:unix}} and {{now:unixms}} are numbers, whole in a 64-bit field.
func TestTemplateNow_ThreeFormsOfTheTimeOfTheRequest(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"note": "{{now}}", "big": "{{now:unix}}", "s64": "{{now:unixms}}", "ref": "t={{now:unixms}}"})
	before := time.Now()
	msg := decodeOrder(t, tpl.Build(1))
	after := time.Now()

	at, err := time.Parse(time.RFC3339, fieldOf(msg, "note").String())
	if err != nil {
		t.Fatalf("note is not RFC 3339: %v", err)
	}
	if at.Location() != time.UTC || at.Before(before.Add(-time.Second)) || at.After(after) {
		t.Errorf("{{now}} = %v, want UTC between %v and %v", at, before, after)
	}

	if got := fieldOf(msg, "big").Int(); got < before.Unix() || got > after.Unix() {
		t.Errorf("{{now:unix}} = %d, want within %d..%d", got, before.Unix(), after.Unix())
	}

	if got := fieldOf(msg, "s64").Int(); got < before.UnixMilli() || got > after.UnixMilli() {
		t.Errorf("{{now:unixms}} = %d, want within %d..%d", got, before.UnixMilli(), after.UnixMilli())
	}

	ms, err := strconv.ParseInt(strings.TrimPrefix(fieldOf(msg, "ref").String(), "t="), 10, 64)
	if err != nil || ms < before.UnixMilli() || ms > after.UnixMilli() {
		t.Errorf("ref = %q, want t=<unix ms of now>", fieldOf(msg, "ref").String())
	}
}

func TestTemplateNow_NumbersNeedA64BitField(t *testing.T) {
	for _, tc := range []struct{ field, text string }{
		{"count", "{{now:unix}}"}, {"u32", "{{now:unixms}}"}, {"count", "{{now}}"}, {"big", "{{now}}"},
	} {
		_, err := attachOrder(t, orderCall(templatesOn(), map[string]any{tc.field: tc.text, "id": "{{uuid}}"}))
		if !errors.Is(err, ErrTemplateField) {
			t.Errorf("%s: %s: error = %v, want ErrTemplateField", tc.field, tc.text, err)
		}
	}
}

// Ground: contract — {{seq+N}} is seq plus N, so generators started with
// different N never meet: the same seq of two of them gives different numbers.
func TestTemplateSeqOffset_AddsTheOffsetInStringsAndNumbers(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"note": "o-{{seq+1000}}-{{seq}}", "big": "{{seq+1000000}}", "id": "{{uuid}}"})
	msg := decodeOrder(t, tpl.Build(5))

	if got := fieldOf(msg, "note").String(); got != "o-1005-5" {
		t.Errorf("note = %q, want o-1005-5", got)
	}
	if got := fieldOf(msg, "big").Int(); got != 1000005 {
		t.Errorf("big = %d, want 1000005", got)
	}
}

func TestTemplateSeqOffset_BiggestOffsetStaysAnInt64(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{"big": "{{seq+4611686018427387904}}"})

	if got := fieldOf(decodeOrder(t, tpl.Build(3)), "big").Int(); got != 4611686018427387907 {
		t.Errorf("big = %d, want 4611686018427387907", got)
	}
}

// Ground: boundary — a 32-bit field holds seq+offset, so the offset takes from
// the room the plan has; no room at all is an error before the start.
func TestTemplateSeqOffset_NarrowsTheLimitOfASmallField(t *testing.T) {
	if got := attachedOrder(t, map[string]any{"count": "{{seq+1000}}"}).Max; got != math.MaxInt32-1000 {
		t.Errorf("Max = %d, want %d", got, math.MaxInt32-1000)
	}
	if got := attachedOrder(t, map[string]any{"u32": "{{seq+1000}}"}).Max; got != math.MaxUint32-1000 {
		t.Errorf("Max = %d, want %d", got, uint64(math.MaxUint32-1000))
	}
	if got := attachedOrder(t, map[string]any{"count": "{{seq+1000}}", "big": "{{seq+5}}"}).Max; got != math.MaxInt32-1000 {
		t.Errorf("Max with a 64-bit field beside = %d, want %d", got, math.MaxInt32-1000)
	}

	_, err := attachOrder(t, orderCall(templatesOn(), map[string]any{"count": "{{seq+2147483647}}", "id": "{{uuid}}"}))
	if !errors.Is(err, ErrTemplateField) {
		t.Fatalf("an offset as large as the field: error = %v, want ErrTemplateField", err)
	}
}

func TestTemplatePlaceholders_ListTheNewNames(t *testing.T) {
	tpl := attachedOrder(t, map[string]any{
		"id": "{{str:4}}", "note": "{{int:1:2}}", "ref": "{{now:unix}}", "big": "{{seq+1}}",
	})

	want := []string{"int", "now", "seq", "str"}
	if strings.Join(tpl.Placeholders, " ") != strings.Join(want, " ") {
		t.Errorf("Placeholders = %v, want %v", tpl.Placeholders, want)
	}
}
