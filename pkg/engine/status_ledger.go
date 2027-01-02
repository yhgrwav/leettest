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
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// StatusOutcomes describes only explicitly configured, measured RPCs.
type StatusOutcomes struct {
	Unexpected int
	Expected   []ExpectedStatus
}

// ExpectedStatus describes actual target refusals for one configured code.
type ExpectedStatus struct {
	Code string
	RefusalLatency
}
type statusCode struct {
	name  string
	count int
	times *metrics.Latencies
}
type statusSecond struct {
	second            int64
	total, unexpected int
}
type statusRow struct {
	allowed    map[string]*statusCode
	unexpected int
	recent     [6]statusSecond
}
type statusLedger struct {
	mu    sync.Mutex
	start time.Time
	rows  map[string]*statusRow
}

func checkStatusOptions(opts Options) error {
	for i, list := range opts.ExpectedStatuses {
		if i < 0 || i >= len(opts.Calls) {
			return fmt.Errorf("expected_statuses: unknown call index %d", i)
		}
		c := &opts.Calls[i]
		// A plain expect call also has a Put callback, but marks its reply
		// check. A producer-only flow does not necessarily have a Gate.
		if c.Scenario != "" || len(c.Next) > 0 || c.Gate != nil || (c.Put != nil && !c.CheckedReplies[0]) {
			return fmt.Errorf("call %d: expected_statuses requires a plain unary call", i)
		}
		if err := CheckExpectedStatuses(list); err != nil {
			return fmt.Errorf("call %d: %w", i, err)
		}
		if c.CheckedReplies[0] && !slices.Contains(list, "OK") {
			return fmt.Errorf("call %d: expected_statuses with expect requires OK", i)
		}
	}
	return nil
}
func statusLedgerFor(opts Options) *statusLedger {
	if len(opts.ExpectedStatuses) == 0 {
		return nil
	}
	l := &statusLedger{rows: map[string]*statusRow{}}
	for i, names := range opts.ExpectedStatuses {
		r := &statusRow{allowed: map[string]*statusCode{}}
		for _, name := range names {
			r.allowed[ExpectedStatusCode(name)] = &statusCode{name: name}
		}
		l.rows[opts.Calls[i].rowKey()] = r
	}
	return l
}
func (l *statusLedger) observe(r *Result, start, measured time.Time) {
	if r.Iteration || r.NotSent || r.Category == CategoryAborted {
		return
	}
	row := l.rows[r.Method]
	if row == nil {
		return
	} // immutable after construction
	c := row.allowed[r.Code]
	match := false
	if c != nil && r.CodeFromTarget {
		switch r.Category {
		case CategorySuccess:
			match = r.Code == "OK"
		case CategoryClientFault, CategoryServerFault, CategoryOverload:
			match = r.Code != "OK"
		}
	}
	l.start = start
	if d := r.DoneAt.Sub(start); d >= 0 {
		sec := int64(d / time.Second)
		b := &row.recent[sec%int64(len(row.recent))]
		if b.second < sec {
			*b = statusSecond{second: sec}
		}
		if b.second == sec {
			b.total++
			if !match {
				b.unexpected++
			}
		}
	}
	if r.ScheduledAt.Before(measured) {
		return
	}
	if !match {
		row.unexpected++
		return
	}
	if r.Code == "OK" {
		return
	}
	c.count++
	if c.times == nil {
		c.times = metrics.NewUncensoredLatencies()
	}
	c.times.Record(r.Latency())
}

// RecentUnexpected reads completed outcomes of configured rows only. The bounded
// ring covers the stop guard's five preceding seconds plus the current second.
func (e *Engine) RecentUnexpected(dst []Recent, now time.Time, seconds int) []Recent {
	dst = dst[:0]
	l := e.statuses
	if l == nil || seconds <= 0 {
		return dst
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.recent(dst, now, seconds)
}

// RecentOutcomeWindows reads the transport and expectation projections under one lock,
// so a completed result cannot appear in only one half of a stop decision.
func (e *Engine) RecentOutcomeWindows(physical, unexpected []Recent, now time.Time, seconds int) (transportWindow, unexpectedWindow []Recent) {
	l := e.statuses
	if l == nil {
		return e.Recent(physical, now, seconds), unexpected[:0]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return e.Recent(physical, now, seconds), l.recent(unexpected[:0], now, seconds)
}
func (l *statusLedger) recent(dst []Recent, now time.Time, seconds int) []Recent {
	if seconds <= 0 || l.start.IsZero() || now.Before(l.start) {
		return dst
	}
	to := int64(now.Sub(l.start) / time.Second)
	from := to - int64(min(seconds, 5))
	for name, row := range l.rows {
		v := Recent{Method: name}
		for _, b := range row.recent {
			if b.second >= from && b.second < to {
				v.Total += b.total
				v.Failed += b.unexpected
			}
		}
		if v.Total > 0 {
			dst = append(dst, v)
		}
	}
	slices.SortFunc(dst, func(a, b Recent) int { return strings.Compare(a.Method, b.Method) })
	return dst
}

func (l *statusLedger) exportCounts(methods []ExportMethod) {
	for i := range methods {
		m := &methods[i]
		if row := l.rows[m.Name]; row != nil {
			for _, c := range row.allowed {
				if c.name == "OK" {
					continue
				}
				if m.ExpectedStatuses == nil {
					m.ExpectedStatuses = make(map[string]int64)
				}
				m.ExpectedStatuses[c.name] = int64(c.count)
			}
		}
	}
}

func (l *statusLedger) fill(methods []MethodReport) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range methods {
		m := &methods[i]
		r := l.rows[m.Method]
		if r == nil {
			continue
		}
		out := &StatusOutcomes{Unexpected: r.unexpected, Expected: []ExpectedStatus{}}
		for _, c := range r.allowed {
			if c.name == "OK" {
				continue
			}
			v := ExpectedStatus{Code: c.name}
			if c.times != nil {
				snap := c.times.Snapshot()
				v.RefusalLatency = refusalOf(snap)
				n := snap.Count()
				if n < metrics.MinCount(.50) {
					v.P50 = metrics.Quantile{}
				}
				if n < metrics.MinCount(.90) {
					v.P90 = metrics.Quantile{}
				}
				if n < metrics.MinCount(.95) {
					v.P95 = metrics.Quantile{}
				}
				if n < metrics.MinCount(.99) {
					v.P99 = metrics.Quantile{}
				}
			}
			v.Count = c.count
			out.Expected = append(out.Expected, v)
		}
		slices.SortFunc(out.Expected, func(a, b ExpectedStatus) int { return strings.Compare(a.Code, b.Code) })
		m.StatusOutcomes = out
	}
}
