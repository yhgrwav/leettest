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
	"math"
	"math/rand/v2"
	"sort"
	"sync/atomic"
)

// choiceStream is the second word of the PCG state of a record picked per
// request. It differs from shuffleStream on purpose: a seed written in a report
// must never mean two different sequences.
const choiceStream = 0x63686f6963657374

// chooser is the table a dataset call draws its record from: n records, each
// standing on the interval [cuts[i-1], cuts[i]) of tickets 0..total-1, so a
// ticket belongs to a record by its lower bound included and its upper bound
// excluded. The table is built before the run; a draw costs one integer and one
// binary search, and no weight ever becomes copies of a body.
//
// Only the goroutine that moves the counter calls step; current is read by any.
type chooser struct {
	name    string
	n       int
	cuts    []uint64
	total   uint64
	seed    uint64
	rng     *rand.Rand
	current atomic.Int32
}

func newChoiceCounter(choice *chooser, seed uint64) *RecordCounter {
	if choice == nil {
		return &RecordCounter{}
	}
	choice.seed = seed
	choice.rng = rand.New(rand.NewPCG(seed, choiceStream))
	choice.place()

	return &RecordCounter{choice: choice}
}

// drawnRow is the record the next request takes when each one picks for itself,
// and whether this counter does that at all. Reading S moves nothing.
func (c *RecordCounter) drawnRow() (int, bool) {
	if c.choice == nil {
		return 0, false
	}

	return int(c.choice.current.Load()), true
}

// newWeightedChooser is the table of explicit weights: record i gets weight[i]
// tickets. Weights of 0 leave a record unreachable. pkg/config has checked the
// list: one entry per record, none negative, the sum between 1 and 2^53-1.
func newWeightedChooser(n int, weights []int64) *chooser {
	if n < 1 || len(weights) != n {
		return nil
	}
	for _, w := range weights {
		if w < 0 || w > MaxShuffleSeed {
			return nil
		}
	}

	var total int64
	for _, w := range weights {
		if total > MaxShuffleSeed-w {
			return nil
		}
		total += w
	}
	if total == 0 {
		return nil
	}

	return buildChoice("weighted", n, weights, uint64(total)) //nolint:gosec // total is at most MaxShuffleSeed
}

// newZipfChooser is the table of ranks: rank 1 is the file's first record and
// record i carries the weight 1/i, so its share is (1/i)/Σ(1/j). The cut of a
// record is rounded up, which keeps every record at least one ticket: a single
// record always wins, whatever the rounding.
func newZipfChooser(n int) *chooser {
	if n < 1 {
		return nil
	}

	weights := make([]int64, n)
	var sum float64
	for i := range weights {
		sum += 1 / float64(i+1)
	}
	var scaled int64
	for i := range weights {
		w := int64(math.Ceil(float64(n) * (1 / float64(i+1)) / sum))
		weights[i] = w
		scaled += w
	}

	return buildChoice("zipf", n, weights, uint64(scaled)) //nolint:gosec // n weights of at most n each
}

func buildChoice(name string, n int, weights []int64, total uint64) *chooser {
	c := &chooser{name: name, n: n, cuts: make([]uint64, n), total: total}

	var acc uint64
	for i, w := range weights {
		acc += uint64(w)
		c.cuts[i] = acc
	}

	return c
}

// step draws the record of the next request.
func (c *chooser) step() {
	c.place()
}

func (c *chooser) place() {
	c.current.Store(int32(c.pick(c.rng.Uint64N(c.total)))) //nolint:gosec // a record index is below n, a file of records that fit in memory
}

// pick is the record of ticket t: the first cut above it, so a ticket on a
// record's lower bound is that record and one on its upper bound is the next.
func (c *chooser) pick(t uint64) int {
	return sort.Search(len(c.cuts), func(k int) bool { return c.cuts[k] > t })
}
