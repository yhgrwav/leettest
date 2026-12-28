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
	"container/heap"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
)

// ErrPoolValue is a value too long for a pool, which a part would put in.
var ErrPoolValue = errors.New("value too long for a pool")

// record is the values one reply gave, in the order of the pool's fields, and
// its place in the order they came. It is never changed once stored, so a part
// may read it while another puts.
type record struct {
	age  int
	vals []string
}

// records is a heap by age: the oldest is the first, any index is a record.
type records []record

func (r records) Len() int           { return len(r) }
func (r records) Less(i, j int) bool { return r[i].age < r[j].age }
func (r records) Swap(i, j int)      { r[i], r[j] = r[j], r[i] }
func (r *records) Push(x any) {
	if rec, ok := x.(record); ok {
		*r = append(*r, rec)
	}
}

func (r *records) Pop() any {
	old := *r
	last := old[len(old)-1]
	old[len(old)-1] = record{}
	*r = old[:len(old)-1]

	return last
}

// pool is the store a flow's parts pass records through. It keeps at most max
// records, so its memory has a bound; when it is full the oldest is replaced.
type pool struct {
	name    string
	fields  []string
	max     int
	consume bool

	mu   sync.Mutex
	recs records

	stats poolStats
}

type poolStats struct {
	put, taken, displaced, empty int
	peak                         int
}

func newPool(name string, fields []string, size int, consume bool) *pool {
	return &pool{name: name, fields: fields, max: size, consume: consume}
}

// add stores a record of the values, copied, if check lets them in.
func (p *pool) add(values []string, maxLen int) error {
	if err := p.check(values, maxLen); err != nil {
		return err
	}

	p.store(append([]string(nil), values...))

	return nil
}

// check refuses a value longer than maxLen: the error names the field and the
// length, never the value.
func (p *pool) check(values []string, maxLen int) error {
	for i, v := range values {
		if len(v) > maxLen {
			return fmt.Errorf("%w: %s.%s is %d bytes, the limit is %d", ErrPoolValue, p.name, p.fields[i], len(v), maxLen)
		}
	}

	return nil
}

// store keeps vals, which the caller gives away.
func (p *pool) store(vals []string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stats.put++
	p.keep(record{age: p.stats.put, vals: vals})
	p.stats.peak = max(p.stats.peak, len(p.recs))
}

// keep adds rec; when that is one too many the oldest goes, which may be rec
// itself if it was given back.
func (p *pool) keep(rec record) {
	heap.Push(&p.recs, rec)

	if len(p.recs) > p.max {
		heap.Pop(&p.recs)
		p.stats.displaced++
	}
}

// take gives n different records, chosen at random. With fewer than n stored it
// gives none and counts the miss: the caller skips the tick. A consuming pool
// gives each record out once.
func (p *pool) take(n int) ([]record, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.recs) < n {
		p.stats.empty++

		return nil, false
	}

	out := make([]record, 0, n)
	chosen := make([]int, 0, n)

	for len(out) < n {
		j := rand.IntN(len(p.recs)) //nolint:gosec // not a secret: which record to use
		if p.consume {
			// Gone from the pool, so the next choice is another one.
			if rec, ok := heap.Remove(&p.recs, j).(record); ok {
				out = append(out, rec)
			}

			continue
		}
		if slices.Contains(chosen, j) {
			continue
		}

		chosen = append(chosen, j)
		out = append(out, p.recs[j])
	}

	p.stats.taken += n

	return out, true
}

// giveBack returns records a tick took and did not use, so a skipped tick costs a
// consuming pool nothing; if it filled up meanwhile, its oldest make room.
func (p *pool) giveBack(recs []record) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stats.taken -= len(recs)

	if p.consume {
		for _, rec := range recs {
			p.keep(rec)
		}
	}
}

func (p *pool) snapshot() poolStats {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.stats
}
