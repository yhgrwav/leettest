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
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const slowestLimit = 10

// SlowCall is one completed client-observed RPC, not a latency percentile.
type SlowCall struct {
	SentAt    time.Time
	Latency   time.Duration
	Category  Category
	RequestID string
}

// SlowCallWire pairs a generated request ID and raw final-attempt observations.
// It never contains a body, status detail or any other metadata.
type SlowCallWire struct {
	RequestID      string
	SentAt, DoneAt time.Time
}

type slowCallCaptureKey struct{}

// SlowCallCapture receives one immutable, explicitly paired observation from
// the sender before Send returns. A second publication is ambiguous and
// invalidates it. The worker seals the capture on return from Send.
type SlowCallCapture struct {
	value atomic.Pointer[SlowCallWire]
}

var sealedSlowCall = &SlowCallWire{}

func withSlowCallCapture(ctx context.Context) (context.Context, *SlowCallCapture) {
	c := &SlowCallCapture{}
	return context.WithValue(ctx, slowCallCaptureKey{}, c), c
}

// SlowCallCaptureFromContext returns nil outside the optional worker path.
// A custom sender can provide equivalent genuinely observed wire evidence.
func SlowCallCaptureFromContext(ctx context.Context) *SlowCallCapture {
	c, _ := ctx.Value(slowCallCaptureKey{}).(*SlowCallCapture)
	return c
}

// Publish supplies exactly one final-attempt observation. Senders must do
// this only from real send and completion events, not fallback timestamps.
func (c *SlowCallCapture) Publish(w SlowCallWire) {
	if c == nil {
		return
	}
	if !validSlowCallID(w.RequestID) {
		c.value.Store(sealedSlowCall)
		return
	}
	// Prevent retaining an arbitrary large backing string from an embedder.
	w.RequestID = strings.Clone(w.RequestID)
	if c.value.CompareAndSwap(nil, &w) {
		return
	}
	if old := c.value.Load(); old != sealedSlowCall {
		c.value.CompareAndSwap(old, sealedSlowCall)
	}
}

func (c *SlowCallCapture) take() SlowCallWire {
	w := c.value.Swap(sealedSlowCall)
	if w == nil || w == sealedSlowCall {
		return SlowCallWire{}
	}
	return *w
}

func validSlowCallID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := range len(id) {
		b := id[i]
		if b >= '0' && b <= '9' || b >= 'a' && b <= 'f' {
			continue
		}
		return false
	}
	return true
}

// The ledger is separate from the counter state and allocated only for the
// planned rows when the option is on.
type slowestLedger struct {
	mu   sync.Mutex
	rows map[string]*slowestRow
}

type slowestRow struct {
	items [slowestLimit]SlowCall
	n     int
}

func slowestFor(calls []Call) *slowestLedger {
	l := &slowestLedger{rows: make(map[string]*slowestRow)}
	for i := range calls {
		c := &calls[i]
		for k := 0; k <= len(c.Next); k++ {
			l.rows[c.keyAt(k)] = &slowestRow{}
		}
	}
	return l
}

func observedSlowCall(r Result, w SlowCallWire, measured time.Time) (SlowCall, bool) {
	tick := r.IterationTick
	if tick.IsZero() {
		tick = r.ScheduledAt
	}
	if r.Iteration || r.NotSent || tick.Before(measured) || r.ScheduledAt.IsZero() || !validSlowCallID(w.RequestID) {
		return SlowCall{}, false
	}
	switch r.Category {
	case CategorySuccess, CategoryClientFault, CategoryServerFault, CategoryOverload, CategoryBadResponse:
	case CategoryTimeout:
		if !r.answeredEarly() {
			return SlowCall{}, false
		}
	default:
		return SlowCall{}, false
	}
	// Matching Result timestamps excludes any fallback or other attempt's
	// timing being paired with this observed result.
	if w.SentAt.IsZero() || w.DoneAt.IsZero() || !w.SentAt.Equal(r.SentAt) || !w.DoneAt.Equal(r.DoneAt) ||
		w.SentAt.Before(r.ScheduledAt) || w.DoneAt.Before(w.SentAt) {
		return SlowCall{}, false
	}
	latency := w.DoneAt.Sub(r.ScheduledAt)
	if latency < 0 || !r.ScheduledAt.Add(latency).Equal(w.DoneAt) {
		return SlowCall{}, false // time.Sub saturates on overflow
	}
	sent := w.SentAt.UTC()
	var buf [64]byte
	if _, err := sent.AppendText(buf[:0]); err != nil {
		return SlowCall{}, false
	}
	return SlowCall{SentAt: sent, Latency: latency, Category: r.Category, RequestID: w.RequestID}, true
}

func (l *slowestLedger) offer(r Result, w SlowCallWire, measured time.Time) {
	sample, ok := observedSlowCall(r, w, measured)
	if !ok {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if row := l.rows[r.Method]; row != nil {
		row.insert(sample)
	}
}

func slower(a, b SlowCall) bool {
	if a.Latency != b.Latency {
		return a.Latency > b.Latency
	}
	if !a.SentAt.Equal(b.SentAt) {
		return a.SentAt.Before(b.SentAt)
	}
	return a.RequestID < b.RequestID
}

func (r *slowestRow) insert(s SlowCall) {
	// A repeated observation cannot occupy more than one place. A conflicting
	// duplicate from a custom sender keeps only the one that ranks higher.
	for i := 0; i < r.n; i++ {
		if r.items[i].RequestID != s.RequestID {
			continue
		}
		if !slower(s, r.items[i]) {
			return
		}
		copy(r.items[i:r.n-1], r.items[i+1:r.n])
		r.n--
		r.items[r.n] = SlowCall{}
		break
	}
	at := 0
	for at < r.n && !slower(s, r.items[at]) {
		at++
	}
	if at == slowestLimit {
		return
	}
	if r.n < slowestLimit {
		r.n++
	}
	copy(r.items[at+1:r.n], r.items[at:r.n-1])
	s.RequestID = strings.Clone(s.RequestID)
	r.items[at] = s
}

func (l *slowestLedger) fill(methods []MethodReport) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range methods {
		if row := l.rows[methods[i].Method]; row != nil {
			samples := make([]SlowCall, row.n)
			copy(samples, row.items[:row.n])
			methods[i].SlowestCalls = samples
		}
	}
}

type sampledResult struct {
	Result
	Wire SlowCallWire
}

func (e *Engine) collectSampled(results <-chan sampledResult) {
	measured := e.startedAt.Add(e.opts.Warmup)
	for pair := range results {
		r := pair.Result
		if e.checks != nil {
			e.checks.reject(&r, measured)
		}
		e.stats.Record(r)
		e.slowest.offer(r, pair.Wire, measured)
	}
}
