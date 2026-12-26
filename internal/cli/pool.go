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
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
)

// ErrPoolValue is a value too long for a pool, which a part would put in.
var ErrPoolValue = errors.New("value too long for a pool")

// pool is the store a flow's parts pass records through: a record is the
// values one reply gave, in the order of the pool's fields. It keeps at most
// max records, so its memory has a bound; when it is full a stored record is
// replaced. A record is never changed once stored, so a part may read it while
// another puts.
type pool struct {
	name    string
	fields  []string
	max     int
	consume bool

	mu   sync.Mutex
	recs [][]string
	next int

	stats poolStats
}

type poolStats struct {
	put, taken, displaced, empty int
	peak                         int
}

func newPool(name string, fields []string, size int, consume bool) *pool {
	return &pool{name: name, fields: fields, max: size, consume: consume}
}

// add stores a record of the values, copied. A value longer than maxLen is an
// error that names the field and the length, never the value.
func (p *pool) add(values []string, maxLen int) error {
	for i, v := range values {
		if len(v) > maxLen {
			return fmt.Errorf("%w: %s.%s is %d bytes, the limit is %d", ErrPoolValue, p.name, p.fields[i], len(v), maxLen)
		}
	}

	rec := append([]string(nil), values...)

	p.mu.Lock()
	defer p.mu.Unlock()

	p.stats.put++

	if len(p.recs) < p.max {
		p.recs = append(p.recs, rec)
		p.stats.peak = max(p.stats.peak, len(p.recs))

		return nil
	}

	p.recs[p.next] = rec
	p.next = (p.next + 1) % p.max
	p.stats.displaced++

	return nil
}

// take gives n different records, chosen at random. With fewer than n stored it
// gives none and counts the miss: the caller skips the tick. A consuming pool
// gives each record out once.
func (p *pool) take(n int) ([][]string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.recs) < n {
		p.stats.empty++

		return nil, false
	}

	out := make([][]string, 0, n)
	chosen := make([]int, 0, n)

	for len(out) < n {
		j := rand.IntN(len(p.recs)) //nolint:gosec // not a secret: which record to use
		if slices.Contains(chosen, j) {
			continue
		}

		chosen = append(chosen, j)
		out = append(out, p.recs[j])
	}

	p.stats.taken += n

	if p.consume {
		// Removed from the largest index down, so each swap with the last record
		// moves one that is not chosen.
		slices.SortFunc(chosen, func(a, b int) int { return b - a })

		for _, j := range chosen {
			last := len(p.recs) - 1
			p.recs[j] = p.recs[last]
			p.recs = p.recs[:last]
		}

		p.next = 0
	}

	return out, true
}

// giveBack returns records a tick took and did not use, so a skipped tick costs a
// consuming pool nothing.
func (p *pool) giveBack(recs [][]string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stats.taken -= len(recs)

	if p.consume {
		p.recs = append(p.recs, recs...)
	}
}

func (p *pool) snapshot() poolStats {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.stats
}
