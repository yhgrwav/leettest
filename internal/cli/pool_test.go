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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func filled(t *testing.T, size, records int, consume bool) *pool {
	t.Helper()

	p := newPool("wallets", []string{"id"}, size, consume)
	for i := range records {
		if err := p.add([]string{"w" + strconv.Itoa(i)}, 16); err != nil {
			t.Fatalf("add: %v", err)
		}
	}

	return p
}

// Ground: boundary — the memory of a pool is its size: past max_records a
// record is replaced, never added, and the count says how many were.
func TestPool_NeverHoldsMoreThanItsSizeAndCountsWhatItReplaced(t *testing.T) {
	p := filled(t, 5, 12, false)

	s := p.snapshot()
	if len(p.recs) != 5 {
		t.Errorf("the pool holds %d records, want 5", len(p.recs))
	}
	if s.put != 12 || s.displaced != 7 || s.peak != 5 {
		t.Errorf("stats = %+v, want put 12, displaced 7, peak 5", s)
	}

	// The newest are there: a replaced slot gives its place to a newer record.
	have := map[string]bool{}
	for _, rec := range p.recs {
		have[rec.vals[0]] = true
	}
	for _, want := range []string{"w11", "w10", "w9", "w8", "w7"} {
		if !have[want] {
			t.Errorf("record %s was replaced, want the 5 newest kept: %v", want, have)
		}
	}
}

// Ground: contract — a record taken from a pool that keeps its records is
// still there; one taken from a consuming pool is not, and two taken together
// are two different ones.
func TestPool_TakeReusesOrConsumes(t *testing.T) {
	reuse := filled(t, 10, 3, false)
	for range 50 {
		got, ok := reuse.take(2)
		if !ok || got[0].vals[0] == got[1].vals[0] {
			t.Fatalf("take(2) = %v %v, want two different records", got, ok)
		}
	}

	if s := reuse.snapshot(); len(reuse.recs) != 3 || s.taken != 100 {
		t.Errorf("records %d, taken %d, want 3 kept and 100 taken", len(reuse.recs), s.taken)
	}

	once := filled(t, 10, 6, true)
	seen := map[string]bool{}

	for range 3 {
		got, ok := once.take(2)
		if !ok {
			t.Fatal("a consuming pool of 6 ran out before 3 takes of 2")
		}

		for _, rec := range got {
			if seen[rec.vals[0]] {
				t.Fatalf("record %s was given twice from a consuming pool", rec.vals[0])
			}
			seen[rec.vals[0]] = true
		}
	}

	if len(seen) != 6 || len(once.recs) != 0 {
		t.Errorf("gave %d records, %d left, want all 6 given and none left", len(seen), len(once.recs))
	}

	if _, ok := once.take(1); ok {
		t.Error("an empty pool gave a record")
	}
}

// Ground: contract — an empty pool says so and counts it: the caller skips the
// tick, and the report says how many were skipped; two takes need two records.
func TestPool_MissesAreCounted(t *testing.T) {
	p := newPool("wallets", []string{"id"}, 10, false)

	if _, ok := p.take(1); ok {
		t.Fatal("an empty pool gave a record")
	}

	_ = p.add([]string{"a"}, 16)

	if _, ok := p.take(2); ok {
		t.Fatal("a pool of one record gave two different ones")
	}

	if got := p.snapshot().empty; got != 2 {
		t.Errorf("misses = %d, want 2", got)
	}
}

// Ground: boundary — a value over the limit is refused, whole: it is not cut
// and not stored, and the error names the pool and the field, not the value.
func TestPool_RefusesALongValueWithoutNamingIt(t *testing.T) {
	p := newPool("wallets", []string{"id"}, 10, false)
	secret := strings.Repeat("s", 17)

	err := p.add([]string{secret}, 16)

	if !errors.Is(err, ErrPoolValue) {
		t.Fatalf("error = %v, want ErrPoolValue", err)
	}
	if strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "wallets.id") {
		t.Errorf("error %q, want the pool and field and not the value", err)
	}
	if len(p.recs) != 0 {
		t.Error("a refused value was stored")
	}
}

// Ground: concurrency — parts put and take at once; the records stay whole and
// the count of what was put is exact.
func TestPool_PutAndTakeTogether(t *testing.T) {
	p := newPool("wallets", []string{"a", "b"}, 50, false)

	var wg sync.WaitGroup

	for g := range 4 {
		wg.Go(func() {
			for i := range 500 {
				v := strconv.Itoa(g*1000 + i)
				_ = p.add([]string{v, v}, 16)
			}
		})
		wg.Go(func() {
			for range 500 {
				if got, ok := p.take(2); ok && (got[0].vals[0] != got[0].vals[1] || got[1].vals[0] != got[1].vals[1]) {
					t.Errorf("a record came torn: %v", got)
				}
			}
		})
	}

	wg.Wait()

	if s := p.snapshot(); s.put != 2000 || len(p.recs) != 50 || slices.Contains([]int{s.displaced}, 0) {
		t.Errorf("stats %+v with %d records, want 2000 put, 50 held, some replaced", s, len(p.recs))
	}
}

// A tick that finds one of its pools short takes nothing from the others.
// Ground: contract — a skipped tick must not eat records of a consuming pool.
// Mutations: no giveBack; giveBack for the failing group's own index only.
func TestTakeAll_ASkippedTickKeepsTheRecordsOfTheOtherPools(t *testing.T) {
	full := filled(t, 10, 3, true)
	empty := filled(t, 10, 0, true)
	groups := []takeGroup{{pool: full, offsets: []int{0}}, {pool: empty, offsets: []int{1}}}
	vals := make([]string, 2)

	if takeAll(groups, vals) {
		t.Fatal("tick went on with an empty pool")
	}

	if s := full.snapshot(); len(full.recs) != 3 || s.taken != 0 {
		t.Fatalf("the full pool holds %d and gave out %d, want 3 and 0", len(full.recs), s.taken)
	}
}

// A full pool keeps the newest records also when records are taken out of it:
// a producer faster than its consumer must not leave old records lying there
// while new ones push each other out.
// Ground: contract — docs/en/reference.md, "a full pool replaces its oldest record".
func TestPool_AFullConsumingPoolReplacesTheOldest(t *testing.T) {
	const size, perTake, rounds = 100, 10, 100

	p := newPool("wallets", []string{"id"}, size, true)
	n := 0

	for range rounds {
		for range perTake {
			_ = p.add([]string{strconv.Itoa(n)}, 16)
			n++
		}

		p.take(1)
	}

	// 9 records more come in than go out, so none can outlive size puts.
	got, ok := p.take(size - 1)
	if !ok {
		t.Fatalf("the pool holds fewer than %d records", size-1)
	}

	for _, rec := range got {
		if at, _ := strconv.Atoi(rec.vals[0]); at < n-2*size {
			t.Errorf("record %d is still held after %d puts into a pool of %d: the oldest is replaced first", at, n, size)
		}
	}
}

// A reply that lacks a value for one pool puts nothing into the others: the
// call is a bad response, and a failed call puts nothing.
// Ground: contract — docs/en/reference.md, "a failed put-part call puts nothing".
func TestPutAll_ABadReplyPutsIntoNoPool(t *testing.T) {
	good, bad := newPool("a", []string{"id"}, 10, false), newPool("b", []string{"id"}, 10, false)
	puts := []putInto{
		{pool: good, width: 1, run: func(_ []byte, vals []string) error {
			vals[0] = "x"

			return nil
		}},
		{pool: bad, width: 1, run: func(_ []byte, vals []string) error {
			vals[0] = strings.Repeat("s", 300)

			return nil
		}},
	}

	if err := putAll(puts, nil); !errors.Is(err, ErrPoolValue) {
		t.Fatalf("error = %v, want ErrPoolValue", err)
	}

	if a, b := good.snapshot().put, bad.snapshot().put; a != 0 || b != 0 {
		t.Errorf("put %d and %d records, want none: the call failed", a, b)
	}
}

// A record given back to a pool that filled up meanwhile keeps its age: when it
// is the oldest, it is the one that goes, not a newer one.
// Ground: contract — docs/en/reference.md, "a full pool replaces its oldest record".
// Mutations: the oldest stored record dropped before the given one is in.
func TestPool_AnOldRecordGivenBackToAFullPoolIsTheOneThatGoes(t *testing.T) {
	p := newPool("wallets", []string{"id"}, 3, true)
	_ = p.add([]string{"1"}, 16)

	taken, ok := p.take(1)
	if !ok {
		t.Fatal("a pool of one record gave none")
	}

	for _, v := range []string{"2", "3", "4"} {
		_ = p.add([]string{v}, 16)
	}

	p.giveBack(taken)

	if len(p.recs) != 3 {
		t.Fatalf("the pool holds %d records, want 3", len(p.recs))
	}
	for _, rec := range p.recs {
		if rec.vals[0] == "1" {
			t.Errorf("the pool holds %v, want 2, 3 and 4: record 1 is the oldest", p.recs)
		}
	}
}
