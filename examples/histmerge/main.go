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

// Command histmerge reads histogram files that leettest wrote with
// -histograms-file and prints, per method and scenario, the percentiles of all
// of them merged: one run spread over several machines, read as one.
//
//	go run github.com/yhgrwav/leettest/examples/histmerge@latest a.lthist b.lthist
//
// A percentile marked ">" is a lower bound: it lies among calls cut short by a
// timeout, as in the report. A row missing from a file is merged from the
// files that have it.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

func main() {
	if err := run(os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "histmerge:", err)
		os.Exit(1)
	}
}

type key struct {
	kind metrics.Kind
	name string
}

func run(w io.Writer, paths []string) error {
	if len(paths) == 0 {
		return errors.New("usage: histmerge FILE [FILE...]")
	}

	var order []key
	parts := map[key][]*metrics.Snapshot{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hs, err := metrics.UnmarshalHistograms(data)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, h := range hs {
			k := key{h.Kind, h.Name}
			if _, seen := parts[k]; !seen {
				order = append(order, k)
			}
			parts[k] = append(parts[k], h.Snapshot)
		}
	}

	kindWidth := 9
	for _, k := range order {
		kindWidth = max(kindWidth, len(k.kind))
	}
	fmt.Fprintf(w, "%d files\n%-*s %-40s %8s %10s %10s %10s %10s\n", len(paths), kindWidth, "kind", "name", "count", "p50", "p90", "p99", "p99.9")
	for _, k := range order {
		m := metrics.Merge(parts[k]...)
		cells := make([]string, 0, 4)
		for _, p := range []float64{0.50, 0.90, 0.99, 0.999} {
			cells = append(cells, cell(m, p))
		}
		fmt.Fprintf(w, "%-*s %-40s %8d %10s %10s %10s %10s\n", kindWidth, k.kind, k.name, m.Count(), cells[0], cells[1], cells[2], cells[3])
	}

	return nil
}

// cell prints a percentile as the report does: "-" with no observations, and
// for p99 and p99.9 below the count that defines them (100 and 1000); ">"
// before a lower bound.
func cell(s *metrics.Snapshot, p float64) string {
	if p >= 0.99 && s.Count() < metrics.MinCount(p) {
		return "-"
	}
	q := s.Percentile(p)
	if !q.Defined {
		return "-"
	}
	v := q.Value.Round(time.Microsecond).String()
	if !q.Exact {
		v = ">" + v
	}

	return v
}
