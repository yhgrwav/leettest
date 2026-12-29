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

package grpcsender

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
)

// ErrDNSRefresh is a DNSRefresh that cannot work: Interval not above zero, or
// a target the sender does not resolve itself (one connection, a scheme, an IP
// literal). Connect fails with it.
var ErrDNSRefresh = errors.New("invalid dns refresh")

// DNSRefresh makes the sender look the target's name up again during the run
// and move its connections to the addresses the name stands for now. Only for
// two or more connections to a bare hostname:port.
type DNSRefresh struct {
	// Interval is the wait after each completed cycle, failures included,
	// above zero. The first lookup is Interval after Connect: the addresses
	// Connect resolved are the first pool. A lookup and the preparation of a
	// replacement are bounded by Interval too, so a slow resolver cannot make
	// cycles overlap or pile up.
	Interval time.Duration
}

// DNSRefreshStats counts what the refresh did since Connect.
type DNSRefreshStats struct {
	// Lookups are the finished cycles after the start; Changed the changes of
	// the address set, each counted by the first cycle that applied it clean;
	// Failures the cycles with a failed lookup or preparation. Replaced is how many slots were
	// moved to another address.
	Lookups, Changed, Failures, Replaced int
	// FailingAtEnd is true when the last attempt failed or left work undone.
	FailingAtEnd bool
	// LastError is the text of the last failure; it stays after a recovery.
	LastError string
}

// DNSRefresh reports what the refresh has done so far; false when the sender
// has none. Safe to call at any moment, also during Close: the counters have
// a lock of their own.
func (s *Sender) DNSRefresh() (DNSRefreshStats, bool) {
	return s.dnsCounters.snapshot(), s.opts.DNSRefresh != nil
}

// dnsCounters is DNSRefreshStats under a lock of its own, never Sender.mu:
// Close holds that one while it waits for the worker, and the report reads the
// counters meanwhile. stopped is set by Close; from then on nothing is counted
// or published, which keeps a lookup that returns late out of the report.
type dnsCounters struct {
	mu      sync.Mutex
	stopped bool
	stats   DNSRefreshStats
}

func (c *dnsCounters) snapshot() DNSRefreshStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.stats
}

// moved records a slot pointed at another address. At the swap, not at the end
// of the cycle: a long drain must not leave the report behind the pool.
func (c *dnsCounters) moved() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.stopped {
		c.stats.Replaced++
	}
}

// count records one finished cycle. A cycle that failed, or ended with work
// still outstanding, leaves FailingAtEnd true; a clean one clears it. The last
// error stays after a recovery.
func (c *dnsCounters) count(changed bool, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stopped {
		return
	}

	c.stats.Lookups++
	c.stats.FailingAtEnd = reason != ""

	if reason != "" {
		c.stats.Failures++
		c.stats.LastError = reason

		return
	}

	if changed {
		c.stats.Changed++
	}
}

// dnsRefresher is the goroutine that looks the name up again, and the state of
// the pool it moves.
type dnsRefresher struct {
	sender   *Sender
	interval time.Duration
	counters *dnsCounters
	cancel   context.CancelFunc
	done     chan struct{}

	// last is the last good answer, normalized and deduplicated; want the
	// assignment selectSlots chose from it, kept while the set is unchanged
	// so an oversubscribed choice does not reshuffle every cycle. unapplied
	// is a change of the set that no clean cycle has counted yet.
	last      []string
	want      []string
	unapplied bool
}

// newDNSRefresher validates Options.DNSRefresh. It resolves nothing: the
// addresses Connect resolved are the first pool.
func (s *Sender) newDNSRefresher() (*dnsRefresher, error) {
	cfg := s.opts.DNSRefresh
	if cfg == nil {
		return nil, nil
	}

	if cfg.Interval <= 0 {
		return nil, fmt.Errorf("%w: interval is %v, want above zero", ErrDNSRefresh, cfg.Interval)
	}

	if s.opts.Connections < 2 {
		return nil, fmt.Errorf("%w: a refresh needs two or more connections", ErrDNSRefresh)
	}

	if hasScheme(s.opts.Target) {
		return nil, fmt.Errorf("%w: the target has a scheme, which names its own resolver", ErrDNSRefresh)
	}

	host, _, err := net.SplitHostPort(s.opts.Target)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDNSRefresh, err)
	}

	if _, parseErr := netip.ParseAddr(host); parseErr == nil {
		return nil, fmt.Errorf("%w: the target is an IP literal, which never changes", ErrDNSRefresh)
	}

	return &dnsRefresher{
		sender:   s,
		interval: cfg.Interval,
		counters: &s.dnsCounters,
		done:     make(chan struct{}),
	}, nil
}

// begin starts the goroutine. It is a plain go statement of this package: the
// goroutine count a test makes by the "created by" line relies on it.
func (r *dnsRefresher) begin() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel

	// The pool Connect built is the first answer and the first assignment.
	s := r.sender
	r.last = normalizeAddrs(s.resolved)
	r.want = make([]string, len(s.links))

	for i, l := range s.links {
		r.want[i] = normalizeAddr(l.address)
	}

	go r.run(ctx)
}

// stop ends the refresh: nothing is counted or published after it, and it
// waits for the goroutine for at most refreshCloseWait. A lookup still stuck
// then is left to return on its own; it finds the refresh stopped and does
// nothing.
func (r *dnsRefresher) stop() {
	r.counters.mu.Lock()
	r.counters.stopped = true
	r.counters.mu.Unlock()

	r.cancel()

	wait := time.NewTimer(refreshCloseWait)
	defer wait.Stop()

	select {
	case <-r.done:
	case <-wait.C:
	}
}

// run waits the interval after each completed cycle, failures included: a
// timer reset after once returns, not a ticker, so a slow cycle cannot make
// the next one start late with a burst of catch-up ticks.
func (r *dnsRefresher) run(ctx context.Context) {
	defer close(r.done)

	timer := time.NewTimer(r.interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		if ctx.Err() != nil {
			return
		}

		r.once(ctx)

		timer.Reset(r.interval)
	}
}

// once is one cycle: look the name up, choose the assignment, replace the
// slots that differ, one at a time. The lookup and each preparation are bounded
// by the interval; a drain is bounded only by the calls' own deadlines.
func (r *dnsRefresher) once(ctx context.Context) {
	s := r.sender

	lookupCtx, cancel := context.WithTimeout(ctx, r.interval)
	addrs, err := s.resolve(lookupCtx, s.opts.Target)

	cancel()

	if err != nil {
		r.counters.count(false, err.Error())

		return
	}

	next := normalizeAddrs(addrs)
	if len(next) == 0 {
		r.counters.count(false, "resolve "+s.opts.Target+": no address")

		return
	}

	if !sameSet(r.last, next) {
		r.want = selectSlots(r.want, r.last, next)
		r.last = next
		r.unapplied = true
	}

	// Outstanding assignments are retried even when the answer is unchanged:
	// a preparation that failed may come up later.
	var pending []int

	s.mu.RLock()
	for i, l := range s.links {
		if normalizeAddr(l.address) != r.want[i] {
			pending = append(pending, i)
		}
	}
	s.mu.RUnlock()

	reason := ""

	for _, i := range pending {
		if ctx.Err() != nil {
			return
		}

		if err := r.replace(ctx, i, r.want[i]); err != nil {
			if reason == "" {
				reason = fmt.Sprintf("connection %d of %d to %s: %v", i+1, len(r.want), r.want[i], err)
			}
		}
	}

	r.counters.count(r.unapplied, reason)

	if reason == "" {
		r.unapplied = false
	}
}

// replace prepares a ready connection to addr, points slot i at it atomically,
// then drains and closes the old one before returning: the next replacement
// starts only after this slot's old connection is gone. A failure leaves the
// slot as it was.
func (r *dnsRefresher) replace(ctx context.Context, i int, addr string) error {
	s := r.sender

	s.mu.RLock()
	l := s.links[i]
	s.mu.RUnlock()

	// The dial options leave the new connection's gate in l.dialled.
	conn, err := grpc.NewClient("passthrough:///"+addr, s.dialOptions(l, s.creds, s.poolName(false))...)
	if err != nil {
		return err
	}

	gate := l.dialled
	// Every handshake before the swap is the refresh's own, counted as it
	// happens: no reconnect of the live connection can be taken for one.
	gate.staging.Store(true)

	// A connection that never served closes as planned.
	discard := func() {
		gate.retired.Store(true)
		_ = conn.Close()
	}

	prepare, cancel := context.WithTimeout(ctx, r.interval)
	defer cancel()

	if err := waitReady(prepare, conn); err != nil {
		discard()

		return err
	}

	// The swap: new calls take the replacement from here.
	s.mu.Lock()
	if s.closed || ctx.Err() != nil {
		s.mu.Unlock()
		discard()

		return ErrClosed
	}

	old, oldGate := l.client.Load(), l.gate
	oldStop, oldWatched := l.stopWatch, l.watched

	s.start(l, conn)
	gate.staging.Store(false)
	l.address = addr

	if i == 0 {
		s.conn = conn
	}

	s.resolved = distinctOf(s.links)
	r.counters.moved()
	s.mu.Unlock()

	oldStop()
	<-oldWatched

	drain(ctx, oldGate)
	// Our own planned close is no connection closing.
	oldGate.retired.Store(true)
	_ = old.Close()

	return nil
}

// drain waits until every call dispatched to the gate's connection has
// returned, then seals it. A cancelled wait returns at once: the run is over.
func drain(ctx context.Context, gate *callGate) {
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()

	for !gate.seal() {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// callGate counts the calls on one connection of a refreshing pool. It exists
// only with DNSRefresh: without it nothing is added to a call.
type callGate struct {
	// calls in flight; -1 once sealed, when no call may start on it.
	calls atomic.Int64
	// retired is set before the sender's own planned close.
	retired atomic.Bool
	// staging is true while the connection is a replacement not yet swapped
	// in: its handshakes are the refresh's, not reconnects.
	staging atomic.Bool
}

func (g *callGate) enter() bool {
	for {
		n := g.calls.Load()
		if n < 0 {
			return false
		}

		if g.calls.CompareAndSwap(n, n+1) {
			return true
		}
	}
}

func (g *callGate) seal() bool { return g.calls.CompareAndSwap(0, -1) }

// intercept counts the call on its connection. A call that picked the
// connection just before it was drained was never dispatched: it goes to the
// slot's replacement.
func (g *callGate) intercept(l *link) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		if !g.enter() {
			return l.client.Load().Invoke(ctx, method, req, reply, opts...)
		}
		defer g.calls.Add(-1)

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// normalizeAddr is addr with its IP in the canonical spelling; an address
// that is no IP and port stays as it is.
func normalizeAddr(addr string) string {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil {
		return addr
	}

	return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()).String()
}

// normalizeAddrs normalizes each address and drops duplicates: the comparison
// of answers is of sets, not of the order or the spelling the resolver gave.
func normalizeAddrs(addrs []string) []string {
	out := make([]string, 0, len(addrs))

	for _, a := range addrs {
		if norm := normalizeAddr(a); !slices.Contains(out, norm) {
			out = append(out, norm)
		}
	}

	return out
}

// sameSet reports whether two deduplicated address lists hold the same set.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}

	return true
}

// distinctOf is the distinct addresses the links hold now, in first-seen
// order: what Connections reports as resolved.
func distinctOf(links []*link) []string {
	out := make([]string, 0, len(links))

	for _, l := range links {
		if !slices.Contains(out, l.address) {
			out = append(out, l.address)
		}
	}

	return out
}

// selectSlots is the assignment for the changed answer addrs, given the
// current one and the previous answer. With more addresses than slots the
// newly discovered ones take a slot first, replacing duplicates and removed
// destinations, then the highest-indexed survivors. Of the other slots one per
// surviving destination keeps it, lowest index first; the free ones take the
// least represented address (uncovered first), the current one on ties, else
// the lowest.
func selectSlots(current, previous, addrs []string) []string {
	sorted := slices.Clone(addrs)
	slices.SortFunc(sorted, compareAddrs)

	out := slices.Clone(current)
	count := make(map[string]int, len(addrs))

	for _, a := range out {
		count[a]++
	}

	taken := make([]bool, len(out))

	if len(sorted) > len(out) {
		placed := 0

		for _, a := range sorted {
			if placed == len(out) || slices.Contains(previous, a) {
				continue
			}

			donor := -1

			for i := len(out) - 1; i >= 0; i-- {
				if taken[i] {
					continue
				}

				if !slices.Contains(addrs, out[i]) || count[out[i]] > 1 {
					donor = i

					break
				}

				if donor < 0 {
					donor = i
				}
			}

			count[out[donor]]--
			out[donor], taken[donor] = a, true
			count[a]++
			placed++
		}
	}

	kept := make(map[string]bool, len(addrs))

	for i, a := range out {
		if taken[i] {
			kept[a] = true
		}
	}

	var free []int

	for i, a := range out {
		switch {
		case taken[i]:
		case slices.Contains(addrs, a) && !kept[a]:
			kept[a] = true
		default:
			count[a]--
			free = append(free, i)
		}
	}

	for _, i := range free {
		best := sorted[0]

		for _, a := range sorted[1:] {
			if count[a] < count[best] || count[a] == count[best] && a == current[i] {
				best = a
			}
		}

		out[i] = best
		count[best]++
	}

	return out
}

// compareAddrs orders addresses numerically by IP, then by port.
func compareAddrs(a, b string) int {
	x, errX := netip.ParseAddrPort(a)
	y, errY := netip.ParseAddrPort(b)

	if errX != nil || errY != nil {
		return strings.Compare(a, b)
	}

	return x.Compare(y)
}
