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

package engine

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// ExpectRule names a configured reply check without carrying the value or pattern.
type ExpectRule struct {
	Path, Operator string
}

// ExpectMismatch is the set of checks one otherwise successful reply failed.
type ExpectMismatch []ExpectRule

func (ExpectMismatch) Error() string { return "reply did not meet expectations" }

// ExpectFailure counts measured replies failing one rule on one report row.
type ExpectFailure struct {
	Path, Operator string
	Count          int
}

type expectCounts map[ExpectRule]int

// A ledger exists only for a run with reply checks. Nothing about reply checks is added
// to the regular collector's per-result branch sequence or to its per-method state.
type expectLedger struct {
	mu   sync.Mutex
	rows map[string]expectCounts
}

func checksFor(calls []Call) *expectLedger {
	var rows map[string]expectCounts
	for i := range calls {
		c := &calls[i]
		for k, enabled := range c.CheckedReplies {
			if !enabled || k < 0 || k > len(c.Next) {
				continue
			}
			if rows == nil {
				rows = make(map[string]expectCounts)
			}
			rows[c.keyAt(k)] = nil
		}
	}
	if rows == nil {
		return nil
	}
	return &expectLedger{rows: rows}
}

func (e *Engine) collect(results <-chan Result) {
	if e.statuses != nil {
		measured := e.startedAt.Add(e.opts.Warmup)
		for r := range results {
			e.statuses.mu.Lock()
			e.statuses.observe(&r, e.startedAt, measured)
			if e.checks != nil {
				e.checks.reject(&r, measured)
			}
			e.stats.Record(r)
			e.statuses.mu.Unlock()
		}
		return
	}
	if e.checks == nil {
		for r := range results {
			e.stats.Record(r)
		}
		return
	}
	measured := e.startedAt.Add(e.opts.Warmup)
	for r := range results {
		e.checks.reject(&r, measured)
		e.stats.Record(r)
	}
}

func (l *expectLedger) reject(r *Result, measured time.Time) {
	if r.Category != CategoryBadResponse || r.Iteration || r.NotSent {
		return
	}
	missed, ok := errors.AsType[ExpectMismatch](r.Err)
	if !ok {
		return
	}
	tick := r.IterationTick
	if tick.IsZero() {
		tick = r.ScheduledAt
	}
	if tick.Before(measured) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	counts, enabled := l.rows[r.Method]
	if !enabled {
		return
	}
	// Locally rejecting an OK does not make it a failed gRPC status.
	r.Code = ""
	if counts == nil {
		counts = make(expectCounts, len(missed))
		l.rows[r.Method] = counts
	}
	for _, rule := range missed {
		counts[rule]++
	}
}

func (l *expectLedger) fill(methods []MethodReport) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range methods {
		if counts, ok := l.rows[methods[i].Method]; ok {
			methods[i].ExpectFailures = counts.sorted()
		}
	}
}

func (counts expectCounts) sorted() []ExpectFailure {
	failures := make([]ExpectFailure, 0, len(counts))
	for rule, n := range counts {
		failures = append(failures, ExpectFailure{Path: rule.Path, Operator: rule.Operator, Count: n})
	}
	slices.SortFunc(failures, func(a, b ExpectFailure) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Operator, b.Operator)
	})
	return failures
}
