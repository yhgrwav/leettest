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
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// --- helpers --------------------------------------------------------------

// dnsSource is the Lookup of a refresh test: it counts its calls after the
// first (the connect's own) and answers by call number through script. The
// first answer is fixed at construction.
type dnsSource struct {
	first []string

	mu     sync.Mutex
	calls  int // lookups after the connect's own
	script func(call int) ([]string, error)
}

func (s *dnsSource) lookup(_ context.Context, _ string) ([]string, error) {
	s.mu.Lock()
	n := s.calls
	s.calls++
	s.mu.Unlock()

	if n == 0 {
		return slices.Clone(s.first), nil
	}

	return s.script(n)
}

func (s *dnsSource) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.calls - 1 // without the connect's own
}

func (s *dnsSource) every(d time.Duration) *DNSRefresh {
	return &DNSRefresh{Interval: d}
}

// dnsStatsOf is the sender's refresh counters; a sender that has none fails
// the test. Every snapshot is checked against the invariants they keep.
func dnsStatsOf(t *testing.T, sender *Sender) DNSRefreshStats {
	t.Helper()

	st, ok := sender.DNSRefresh()
	if !ok {
		t.Fatal("DNSRefresh reports no refresh on a sender that was given one")
	}

	if st.Changed+st.Failures > st.Lookups {
		t.Fatalf("stats %+v: changed + failures is more than lookups", st)
	}
	if st.FailingAtEnd && st.Failures == 0 {
		t.Fatalf("stats %+v: failing at the end with no failure", st)
	}
	if (st.LastError != "") != (st.Failures > 0) {
		t.Fatalf("stats %+v: last error and failures disagree", st)
	}

	return st
}

// --- off is absent ---------------------------------------------------------

// Ground: contract (criterion 1) — without DNSRefresh the sender starts no
// refresh goroutine and reports none; with it exactly one goroutine of the
// package is added beyond a plain pool's, and Close takes it away.
func TestDNSRefresh_OffAddsNothingToTheProcess(t *testing.T) {
	bs := pair(t, slowTarget{}, nil, nil)

	before := ownGoroutines()
	plain := mustConnect(t, 2, bs, Options{})
	plainBorn := bornSince(before)

	if n := creatorCount(plainBorn, "(*dnsRefresher)"); n != 0 {
		t.Errorf("a sender without DNSRefresh started %d dns goroutines", n)
	}
	if _, ok := plain.DNSRefresh(); ok {
		t.Error("a sender without DNSRefresh reports one")
	}

	src := &dnsSource{first: addrsOf(bs), script: func(int) ([]string, error) { return addrsOf(bs), nil }}
	before = ownGoroutines()
	refreshing := mustConnect(t, 2, bs, Options{Lookup: src.lookup, DNSRefresh: src.every(time.Hour)})
	refreshingBorn := bornSince(before)

	if extra := len(refreshingBorn) - len(plainBorn); extra != 1 || creatorCount(refreshingBorn, "(*dnsRefresher)") != 1 {
		t.Errorf("a refreshing sender started %d goroutines beyond a plain one's (%d dns goroutines), want 1 (1)",
			extra, creatorCount(refreshingBorn, "(*dnsRefresher)"))
	}
	if n := src.count(); n != 0 {
		t.Errorf("lookup called %d times before the first interval", n)
	}

	_ = plain.Close()
	_ = refreshing.Close()

	eventually(t, "the package's goroutines gone after Close", func() bool {
		return !anyAlive(plainBorn) && !anyAlive(refreshingBorn)
	})
}

// Ground: boundary (criterion 2) — a refresh on one connection, a scheme or an
// IP literal fails Connect before dialing, with ErrDNSRefresh.
func TestDNSRefresh_RefusedWhereTheSenderDoesNotResolve(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    int
		opts Options
	}{
		{"one connection", 1, Options{}},
		{"scheme", 2, Options{Target: "passthrough:///bufnet"}},
		{"ip literal", 2, Options{Target: "127.0.0.1:7001"}},
		{"ipv6 literal", 2, Options{Target: "[::1]:7001"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBackend(t, "127.0.0.1:7001", slowTarget{})
			tc.opts.DNSRefresh = &DNSRefresh{Interval: time.Second}

			_, err := connectTo(t, tc.n, []*backend{b}, tc.opts)
			if !errors.Is(err, ErrDNSRefresh) {
				t.Fatalf("connect: %v, want ErrDNSRefresh", err)
			}
		})
	}
}

// Ground: boundary — an interval not above zero fails Connect with ErrDNSRefresh.
func TestDNSRefresh_ANonPositiveIntervalIsRefused(t *testing.T) {
	bs := pair(t, slowTarget{}, nil, nil)

	for _, d := range []time.Duration{0, -time.Second} {
		_, err := connectTo(t, 2, bs, Options{DNSRefresh: &DNSRefresh{Interval: d}})
		if !errors.Is(err, ErrDNSRefresh) {
			t.Fatalf("interval %s: %v, want ErrDNSRefresh", d, err)
		}
	}
}

// --- the pool follows the name ---------------------------------------------

// Ground: contract (criteria 4, 6) — the reference walk: two slots start on A
// alone, B is added (A/B), A is removed (B/B). Each step replaces one slot;
// round-robin keeps taking the slots in turn; the report rows stay two, one
// per logical slot, with the address each holds now.
func TestDNSRefresh_ThePoolWalksAAB(t *testing.T) {
	a := newBackend(t, "10.0.0.1:443", slowTarget{})
	b := newBackend(t, "10.0.0.2:443", slowTarget{})

	src := &dnsSource{first: []string{a.addr}, script: func(n int) ([]string, error) {
		if n == 1 {
			return []string{a.addr, b.addr}, nil
		}

		return []string{b.addr}, nil
	}}
	sender := mustConnect(t, 2, []*backend{a, b}, Options{Lookup: src.lookup, DNSRefresh: src.every(100 * time.Millisecond)})

	if got := sender.Links(); !slices.Equal(got, []string{a.addr, a.addr}) {
		t.Fatalf("links at start %v, want A/A", got)
	}

	eventually(t, "the pool at A/B", func() bool {
		return slices.Equal(sender.Links(), []string{a.addr, b.addr})
	})
	eventually(t, "the pool at B/B", func() bool {
		return slices.Equal(sender.Links(), []string{b.addr, b.addr})
	})

	// Round-robin survives: four calls are two per slot, all on B now.
	before := b.calls.Load()
	for range 4 {
		sendOne(t, sender)
	}
	if got := b.calls.Load() - before; got != 4 {
		t.Errorf("%d calls reached B, want 4", got)
	}

	conns, ok := sender.Connections()
	if !ok || conns.Open != 2 || len(conns.Each) != 2 {
		t.Fatalf("connections %+v (known %v), want two rows, one per slot", conns, ok)
	}
	for i, e := range conns.Each {
		if e.Address != b.addr {
			t.Errorf("row %d address %q, want %q: the row is the slot's now", i, e.Address, b.addr)
		}
	}

	st := dnsStatsOf(t, sender)
	if st.Replaced < 2 || st.Failures != 0 {
		t.Errorf("stats %+v, want at least 2 replaced, no failures", st)
	}

	// The old connections were drained and closed, not left open.
	if n := a.allClosed(t); n < 2 {
		t.Errorf("%d connections to A closed, want both original ones", n)
	}
}

// Ground: contract (criterion 4) — a reordered or duplicated answer is the
// same set: no replacement, no reconnect, Changed stays 0. Mutation "compare
// slices not sets" turns it red.
func TestDNSRefresh_ReorderedAndDuplicateAnswersChangeNothing(t *testing.T) {
	bs := pair(t, slowTarget{}, nil, nil)

	src := &dnsSource{first: addrsOf(bs), script: func(n int) ([]string, error) {
		if n%2 == 1 {
			return []string{bs[1].addr, bs[0].addr}, nil // reordered
		}

		return []string{bs[0].addr, bs[1].addr, bs[0].addr}, nil // duplicated
	}}
	sender := mustConnect(t, 2, bs, Options{Lookup: src.lookup, DNSRefresh: src.every(50 * time.Millisecond)})

	eventually(t, "several lookups done", func() bool { return dnsStatsOf(t, sender).Lookups >= 4 })

	st := dnsStatsOf(t, sender)
	if st.Changed != 0 || st.Replaced != 0 || st.Failures != 0 {
		t.Errorf("stats %+v, want nothing changed or replaced", st)
	}
	if got := sender.Links(); !slices.Equal(got, addrsOf(bs)) {
		t.Errorf("links %v, want them untouched", got)
	}
	for _, b := range bs {
		if n := len(b.lis.accepted()); n != 1 {
			t.Errorf("%d connections to %s, want the original one only", n, b.addr)
		}
	}
}

// Ground: contract (criterion 7) — a failed or empty lookup keeps the last
// pool, counts the failure and keeps the last error; a later good answer of
// the same set ends FailingAtEnd without replacing anything.
func TestDNSRefresh_AFailedLookupKeepsTheLastPool(t *testing.T) {
	const cause = "resolver unreachable"

	bs := pair(t, slowTarget{}, nil, nil)
	src := &dnsSource{first: addrsOf(bs), script: func(n int) ([]string, error) {
		switch {
		case n <= 2:
			return nil, errors.New(cause)
		case n == 3:
			return nil, nil // empty answer
		default:
			return addrsOf(bs), nil
		}
	}}
	sender := mustConnect(t, 2, bs, Options{Lookup: src.lookup, DNSRefresh: src.every(10 * time.Millisecond)})

	eventually(t, "three failed lookups", func() bool { return dnsStatsOf(t, sender).Failures >= 3 })

	if got := sender.Links(); !slices.Equal(got, addrsOf(bs)) {
		t.Errorf("links %v after failures, want the last pool kept", got)
	}
	st := dnsStatsOf(t, sender)
	if !st.FailingAtEnd || st.LastError == "" || st.Replaced != 0 {
		t.Errorf("stats %+v, want failing at the end with a last error and nothing replaced", st)
	}

	eventually(t, "the recovery counted", func() bool { return !dnsStatsOf(t, sender).FailingAtEnd })

	st = dnsStatsOf(t, sender)
	if st.Failures != 3 || st.Changed != 0 || st.Replaced != 0 || st.LastError == "" {
		t.Errorf("stats %+v after recovery, want 3 failures kept, nothing changed, the last error kept", st)
	}
}

// Ground: contract (criterion 6) — a call already dispatched finishes on its
// original connection under its original deadline while the slot is being
// replaced; only new calls go to the replacement. The held call's reply comes
// from A even though the slot points at B by then.
func TestDNSRefresh_AnInFlightCallFinishesOnItsOriginalConnection(t *testing.T) {
	hold := &holdingTarget{entered: make(chan struct{}, 1), release: make(chan struct{})}
	a := newBackend(t, "10.0.0.1:443", hold)
	b := newBackend(t, "10.0.0.2:443", slowTarget{})

	src := &dnsSource{first: []string{a.addr}, script: func(int) ([]string, error) {
		return []string{a.addr, b.addr}, nil
	}}
	sender := mustConnect(t, 2, []*backend{a, b}, Options{Lookup: src.lookup, DNSRefresh: src.every(20 * time.Millisecond)})

	var held sync.WaitGroup
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(hold.release) }) }
	t.Cleanup(func() {
		release()
		held.Wait()
	})

	// Two calls, one per slot, both held on A. The worker replaces slot 1
	// first (it has no survivor to keep), swaps it to B, then waits for its
	// held call to return before closing the old connection. Slot 0's call
	// stays in flight on its original connection throughout.
	hold.entered = make(chan struct{}, 2)
	held.Go(func() { _, _ = sender.Send(context.Background(), request(time.Now())) })
	held.Go(func() { _, _ = sender.Send(context.Background(), request(time.Now())) })
	for range 2 {
		select {
		case <-hold.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("the held calls never reached A")
		}
	}

	// Slot 1 is swapped to B while both calls are still in flight on A.
	eventually(t, "the pool at A/B", func() bool {
		return slices.Equal(sender.Links(), []string{a.addr, b.addr})
	})

	// Held for several intervals: a drain is bounded by the calls, not by the
	// refresh interval. Neither original connection to A is closed meanwhile.
	time.Sleep(150 * time.Millisecond)
	for _, c := range a.lis.accepted()[:2] {
		select {
		case <-c.closed:
			t.Fatal("a connection to A closed while a call was in flight on it")
		default:
		}
	}

	release()
	held.Wait()

	// Both held calls finished on their original connections to A.
	if got := a.calls.Load(); got != 2 {
		t.Errorf("%d calls answered by A, want the two held ones", got)
	}

	// The drain completes; new calls reach B through the replacement. Two
	// calls cover both slots whatever the round-robin position is.
	eventually(t, "the replacement drained", func() bool {
		return dnsStatsOf(t, sender).Replaced >= 1
	})
	sendOne(t, sender)
	sendOne(t, sender)
	if b.calls.Load() == 0 {
		t.Error("no call reached B after the replacement")
	}
	checkNoOpenStreams(t, sender)
}

// lateDialer reaches the backends known when it was built, plus one added
// later under its lock: an address that refused at first can come alive.
type lateDialer struct {
	mu   sync.Mutex
	bs   []*backend
	live *backend
}

func (d *lateDialer) option() grpc.DialOption {
	return grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
		d.mu.Lock()
		bs := append(slices.Clone(d.bs), d.live)
		d.mu.Unlock()

		for _, b := range bs {
			if b != nil && b.addr == addr {
				return b.lis.DialContext(ctx)
			}
		}

		return nil, fmt.Errorf("nothing at %s: refused by the test", addr)
	})
}

func (d *lateDialer) add(b *backend) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.live = b
}

// Ground: contract (criterion 7) — a replacement that cannot come up keeps its
// slot, the others proceed, and the outstanding assignment is retried on a
// later refresh even when the answer is unchanged. No RPC sample is made by
// the preparation itself.
func TestDNSRefresh_AFailedReplacementIsRetriedOnALaterRefresh(t *testing.T) {
	a := newBackend(t, "10.0.0.1:443", slowTarget{})
	const dead = "10.0.0.9:443"

	src := &dnsSource{first: []string{a.addr}, script: func(int) ([]string, error) {
		return []string{a.addr, dead}, nil
	}}

	dialer := &lateDialer{bs: []*backend{a}}
	sender := New(Options{
		Target:      name,
		Connections: 2,
		Lookup:      src.lookup,
		DNSRefresh:  src.every(20 * time.Millisecond),
		DialOptions: []grpc.DialOption{dialer.option()},
	})
	t.Cleanup(func() {
		checkNoOpenStreams(t, sender)
		_ = sender.Close()
	})
	if err := sender.Connect(bounded(t)); err != nil {
		t.Fatalf("connect: %v", err)
	}

	eventually(t, "the failed preparation counted", func() bool {
		st := dnsStatsOf(t, sender)

		return st.Failures >= 1 && st.FailingAtEnd
	})

	if got := sender.Links(); !slices.Equal(got, []string{a.addr, a.addr}) {
		t.Errorf("links %v, want the failed slot kept on A", got)
	}

	// The dead address comes alive; the same answer is now preparable.
	dialer.add(newBackend(t, dead, slowTarget{}))

	eventually(t, "the outstanding assignment retried and done", func() bool {
		return slices.Equal(sender.Links(), []string{a.addr, dead})
	})

	st := dnsStatsOf(t, sender)
	if st.Replaced < 1 {
		t.Errorf("stats %+v, want the retry counted as a replacement", st)
	}
}

// Ground: contract (criterion 8) — Close cancels the worker, a lookup still
// running publishes nothing after it, and every owned connection is closed.
func TestDNSRefresh_CloseCancelsAndPublishesNothingLate(t *testing.T) {
	bs := pair(t, slowTarget{}, nil, nil)

	hold := newGate(t)
	inLookup := make(chan struct{})
	src := &dnsSource{first: addrsOf(bs), script: func(int) ([]string, error) {
		close(inLookup)
		hold.wait()

		return []string{bs[1].addr}, nil
	}}
	sender := mustConnect(t, 2, bs, Options{Lookup: src.lookup, DNSRefresh: src.every(10 * time.Millisecond)})

	select {
	case <-inLookup:
	case <-time.After(5 * time.Second):
		t.Fatal("the refresh lookup was never called")
	}

	before := dnsStatsOf(t, sender)
	_ = sender.Close()
	hold.open()

	// Give the late lookup time to try to publish; nothing may change.
	time.Sleep(50 * time.Millisecond)

	st, ok := sender.DNSRefresh()
	if !ok || st != before {
		t.Errorf("stats %+v after Close (was %+v), want nothing published late", st, before)
	}
	for _, b := range bs {
		b.allClosed(t)
	}
}

// Ground: contract (criteria 4, 5) — the assignment for a changed answer.
func TestDNSRefresh_SelectSlots(t *testing.T) {
	const a, b, c, d, e = "10.0.0.1:1", "10.0.0.2:1", "10.0.0.3:1", "10.0.0.10:1", "[fd00::1]:1"

	for _, tc := range []struct {
		name                          string
		current, previous, next, want []string
	}{
		{"newcomer takes a duplicate", []string{a, a}, []string{a}, []string{a, b}, []string{a, b}},
		{"removed destination", []string{a, b}, []string{a, b}, []string{b}, []string{b, b}},
		{"survivor keeps its slot", []string{b, a}, []string{a, b}, []string{a, b, c}, []string{b, c}},
		{"numeric, not textual, order", []string{a, a}, []string{a}, []string{d, c, a}, []string{d, c}},
		{"newcomer before the highest survivor", []string{a, b}, []string{a, b}, []string{a, b, c}, []string{a, c}},
		{"duplicate first, then the highest survivor", []string{a, a, b}, []string{a, b}, []string{a, b, c, d}, []string{a, c, d}},
		{"old discarded address is no newcomer", []string{a, b}, []string{a, b, c}, []string{a, b, c, d}, []string{a, d}},
		{"removed slot refilled without newcomers", []string{a, b}, []string{a, b, c, d}, []string{b, c, d}, []string{c, b}},
		{"free slots spread over uncovered addresses", []string{a, a, a, a}, []string{a}, []string{a, b, c}, []string{a, b, c, a}},
		{"ipv6", []string{a, a}, []string{a}, []string{a, e}, []string{a, e}},
	} {
		if got := selectSlots(tc.current, tc.previous, tc.next); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Ground: contract (criteria 6, 7) — calls running through a replacement all
// succeed, and the planned swap is neither a reconnect nor a counted close.
func TestDNSRefresh_AReplacementUnderLoadFailsNoCallAndCountsNoClose(t *testing.T) {
	a := newBackend(t, "10.0.0.1:443", slowTarget{delay: time.Millisecond})
	b := newBackend(t, "10.0.0.2:443", slowTarget{delay: time.Millisecond})

	var moved atomic.Bool
	src := &dnsSource{first: []string{a.addr}, script: func(int) ([]string, error) {
		if moved.Load() {
			return []string{b.addr}, nil
		}

		return []string{a.addr}, nil
	}}
	sender := mustConnect(t, 2, []*backend{a, b}, Options{Lookup: src.lookup, DNSRefresh: src.every(10 * time.Millisecond)})

	var load sync.WaitGroup
	var done atomic.Bool
	var failed atomic.Int64
	for range 8 {
		load.Go(func() {
			for !done.Load() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				out, err := sender.Send(ctx, request(time.Now().Add(5*time.Second)))
				cancel()
				if err != nil || out.Code != "OK" {
					failed.Add(1)
				}
			}
		})
	}
	t.Cleanup(func() {
		done.Store(true)
		load.Wait()
	})

	moved.Store(true)
	eventually(t, "both slots moved under load", func() bool { return dnsStatsOf(t, sender).Replaced == 2 })
	done.Store(true)
	load.Wait()

	if n := failed.Load(); n != 0 {
		t.Errorf("%d calls failed across the replacement", n)
	}
	conns, ok := sender.Connections()
	if !ok || conns.Reconnects != 0 || !conns.Refreshed {
		t.Errorf("connections %+v, want no reconnect and Refreshed", conns)
	}
	if got := sender.Closes(); got != (CloseStats{}) {
		t.Errorf("closes %+v, want the planned ones not counted", got)
	}
}

// Ground: report numbers must not lie (criterion 7) — while a replacement is
// being prepared, a reconnect of the slot's live connection is still a
// reconnect: only the replacement's own handshakes are the refresh's. The
// first version took the difference of the slot's handshake count around the
// preparation, so the live connection's reconnect in between was lost.
func TestDNSRefresh_LiveReconnectDuringPreparationIsStillCounted(t *testing.T) {
	tracker := &connTracker{}
	handshake := func(gate *callGate) {
		client, server := net.Pipe()
		t.Cleanup(func() { _ = client.Close(); _ = server.Close() })

		creds := trackingCreds{TransportCredentials: insecure.NewCredentials(), tracker: tracker, gate: gate, watch: &closeWatch{streams: &streamGauge{}}}
		if _, _, err := creds.ClientHandshake(context.Background(), "x", client); err != nil {
			t.Fatal(err)
		}
	}

	live := &callGate{}
	handshake(live) // the slot's first connection: the baseline

	staging := &callGate{}
	staging.staging.Store(true)
	handshake(staging) // the replacement dialling
	handshake(live)    // the live connection reconnects meanwhile

	staging.staging.Store(false) // the swap

	v := tracker.view()
	if got := v.handshakes - 1 - v.planned; got != 1 {
		t.Errorf("reconnects %d, want 1: the live connection's own", got)
	}
}
