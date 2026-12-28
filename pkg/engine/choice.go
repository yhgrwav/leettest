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
	"math/rand/v2"
	"sort"
	"sync/atomic"
)

// choiceStream is the second word of the PCG state of a record picked per
// request. It differs from shuffleStream on purpose: a seed written in a report
// must never mean two different sequences.
const choiceStream = 0x63686f6963657374

// chooser is the table a dataset call draws its record from: each record
// stands on the interval [cuts[i-1], cuts[i]) of tickets 0..total-1, so a ticket
// belongs to a record by its lower bound included and its upper bound excluded.
// The table is built before the run; a draw costs one integer and one binary
// search, and no weight ever becomes copies of a body.
//
// Only the goroutine that moves the counter calls drawn; current, distinct and
// most are read by any.
type chooser struct {
	name    string
	cuts    []uint64
	total   uint64
	seed    uint64
	rng     *rand.Rand
	current atomic.Int32
	// times is how often each record was handed out; distinct how many records
	// were at all, and most the largest of times. They are counted, not derived
	// from the number of draws: a draw says nothing about coverage.
	times    []int
	distinct atomic.Int64
	most     atomic.Int64
}

func newChoiceCounter(choice *chooser, seed uint64) *RecordCounter {
	if choice == nil {
		return &RecordCounter{}
	}
	choice.seed = seed
	choice.rng = rand.New(rand.NewPCG(seed, choiceStream))
	choice.place()

	return &RecordCounter{choice: choice, picked: &choice.current}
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
	tickets := make([]uint64, n)
	for i, w := range weights {
		if total > MaxShuffleSeed-w {
			return nil
		}
		total += w
		tickets[i] = uint64(w) //nolint:gosec // checked above to be none negative
	}
	if total == 0 {
		return nil
	}

	return buildChoice("weighted", tickets)
}

// zipfExact bounds the common multiple of 1..n that makes every 1/i a whole
// number of tickets. It also is the scale past that: the sum of n weights stays
// far below 2^64.
const zipfExact = 1 << 52

// newZipfChooser is the table of ranks: rank 1 is the file's first record and
// record i carries the weight 1/i, so its share is (1/i)/Σ(1/j). While the
// least common multiple of 1..n fits, the weights are exact; past that each is
// rounded down by less than one ticket in 2^52/i, never to none.
func newZipfChooser(n int) *chooser {
	if n < 1 {
		return nil
	}

	scale := uint64(1)
	for i := uint64(2); i <= uint64(n); i++ {
		a, b := scale, i
		for b != 0 {
			a, b = b, a%b
		}
		if scale/a > zipfExact/i {
			scale = zipfExact

			break
		}
		scale = scale / a * i
	}

	weights := make([]uint64, n)
	for i := range weights {
		weights[i] = scale / uint64(i+1) //nolint:gosec // i counts from 0
	}

	return buildChoice("zipf", weights)
}

func buildChoice(name string, weights []uint64) *chooser {
	c := &chooser{name: name, cuts: make([]uint64, len(weights)), times: make([]int, len(weights))}

	for i, w := range weights {
		c.total += w
		c.cuts[i] = c.total
	}

	return c
}

// drawn counts the record that was just handed out and draws the next one.
func (c *chooser) drawn() {
	row := c.current.Load()
	c.times[row]++
	if c.times[row] == 1 {
		c.distinct.Add(1)
	}
	if times := int64(c.times[row]); times > c.most.Load() {
		c.most.Store(times)
	}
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
