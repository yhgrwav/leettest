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

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract — two files merged print what merging the original
// snapshots gives, the lower-bound mark included, and a row only one file has
// is printed from that file.
func TestRun_MergesFilesAsTheOriginals(t *testing.T) {
	a, b := metrics.NewLatencies(), metrics.NewLatencies()
	for i := range 900 {
		a.Record(time.Duration(i%40+1) * time.Millisecond)
	}
	for range 30 {
		b.RecordCensored(500 * time.Millisecond)
	}
	for i := range 300 {
		b.Record(time.Duration(i%10+5) * time.Millisecond)
	}
	only := metrics.NewLatencies()
	only.Record(7 * time.Millisecond)

	dir := t.TempDir()
	write := func(name string, hs ...metrics.Histogram) string {
		data, err := metrics.MarshalHistograms(hs)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	fa := write("a.lthist", metrics.Histogram{Kind: metrics.KindMethod, Name: "m", Snapshot: a.Snapshot()})
	fb := write("b.lthist", metrics.Histogram{Kind: metrics.KindMethod, Name: "m", Snapshot: b.Snapshot()},
		metrics.Histogram{Kind: metrics.KindScenario, Name: "s", Snapshot: only.Snapshot()})

	var out bytes.Buffer
	if err := run(&out, []string{fa, fb}); err != nil {
		t.Fatal(err)
	}

	merged := metrics.Merge(a.Snapshot(), b.Snapshot())
	if !strings.HasPrefix(cell(merged, 0.99), ">") {
		t.Fatalf("p99 of the merge = %s: the fixture must put it among the censored", cell(merged, 0.99))
	}
	want := []string{"method", "m", "1230", cell(merged, 0.5), cell(merged, 0.9), cell(merged, 0.99), cell(merged, 0.999)}
	if got := fieldsOf(out.String(), "m"); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("row m = %v, want %v\n%s", got, want, out.String())
	}
	if got := fieldsOf(out.String(), "s"); len(got) < 3 || got[0] != "scenario" || got[2] != "1" {
		t.Errorf("row s = %v, want the scenario with its 1 observation", got)
	}

	if err := os.WriteFile(fa, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(&out, []string{fa, fb}); err == nil || !strings.Contains(err.Error(), fa) {
		t.Errorf("a damaged file: err = %v, want one naming %s", err, fa)
	}
}

func fieldsOf(out, name string) []string {
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) > 1 && f[1] == name {
			return f
		}
	}
	return nil
}

// Ground: the three distributions of a stream are distinct from each other
// and from unary measurements even when the RPC name is identical.
func TestRun_MergesStreamDistributionsSeparately(t *testing.T) {
	dir := t.TempDir()
	path := func(name string, count int) string {
		t.Helper()
		var hs []metrics.Histogram
		for i, kind := range []metrics.Kind{metrics.KindMethod, metrics.KindStreamFirstMessage, metrics.KindStreamDuration, metrics.KindStreamGap} {
			lat := metrics.NewUncensoredLatencies()
			for range count * (i + 1) {
				lat.Record(time.Duration(i+1) * time.Millisecond)
			}
			hs = append(hs, metrics.Histogram{Kind: kind, Name: "same", Snapshot: lat.Snapshot()})
		}
		raw, err := metrics.MarshalHistograms(hs)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var out bytes.Buffer
	if err := run(&out, []string{path("a", 1), path("b", 2)}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"method": "3", "stream_first_message": "6", "stream_duration": "9", "stream_gap": "12",
	}
	for line := range strings.Lines(out.String()) {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "same" {
			continue
		}
		if n, ok := want[f[0]]; !ok || f[2] != n {
			t.Errorf("unexpected row %q", line)
		}
		delete(want, f[0])
	}
	if len(want) != 0 {
		t.Errorf("missing rows: %v\n%s", want, out.String())
	}
}
