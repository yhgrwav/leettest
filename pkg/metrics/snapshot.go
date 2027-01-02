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

package metrics

import (
	"math"
	"math/bits"
	"slices"
	"sort"
	"sync"
	"time"

	hdrhistogram "github.com/HdrHistogram/hdrhistogram-go"
)

// Snapshot is a consistent copy of a distribution, sharing no state with the
// Latencies that keeps recording into it. Cumulative bars are built lazily,
// on the first Percentile call, so a Snapshot that only feeds Merge stays cheap.
type Snapshot struct {
	measuredRaw *hdrhistogram.Snapshot
	censoredRaw *hdrhistogram.Snapshot

	measuredN   int64
	censoredN   int64
	censoredMin int64
	censoredMax int64
	invalidN    int64

	measuredOnce sync.Once
	measuredCum  []cumBar

	combinedOnce sync.Once
	combinedCum  []cumBar
}

// Quantile is one percentile of the distribution.
type Quantile struct {
	Value time.Duration
	// Low is the lowest value of the bucket holding the percentile; zero means
	// unknown and Floor reads Value.
	Low time.Duration
	// Exact is false when the percentile landed among censored observations:
	// the true value is larger than Value by an unknown amount. Meaningful
	// only when Defined is true.
	Exact bool
	// Defined is false when the distribution has no observations at all;
	// check it before Value or Exact.
	Defined bool
}

// Floor is the value a limit is compared with: Low when the bucket's lower
// edge is known, else Value. Value is the bucket's top, up to 0.1 % above the
// lowest value a call of the bucket could have had; a limit is broken only by
// what is certainly above it.
func (q Quantile) Floor() time.Duration {
	if q.Low != 0 {
		return q.Low
	}

	return q.Value
}

// cumBar is one non-empty histogram bucket with the running count of all
// observations at or below it, used to answer rank queries by binary search
// instead of a fresh Distribution() walk per percentile.
type cumBar struct {
	upperNanos int64
	cumCount   int64
}

// Snapshot copies the counters under the lock and does every computation
// outside it: holding the lock through the arithmetic would stall recording
// on the hot path.
func (l *Latencies) Snapshot() *Snapshot {
	l.mu.Lock()
	measuredRaw := l.measured.Export()
	censoredRaw := emptyExport()
	if l.censored != nil {
		censoredRaw = l.censored.Export()
	}
	censoredMin, censoredMax := l.censoredMin, l.censoredMax
	l.mu.Unlock()

	return &Snapshot{
		measuredRaw: measuredRaw,
		censoredRaw: censoredRaw,
		measuredN:   hdrhistogram.Import(measuredRaw).TotalCount(),
		censoredN:   hdrhistogram.Import(censoredRaw).TotalCount(),
		censoredMin: censoredMin,
		censoredMax: censoredMax,
		invalidN:    l.invalid.Load(),
	}
}

// emptyExport stands in for the censored histogram an uncensored distribution
// does not have. Shared and never written: Merge and Import copy what they read.
var emptyExport = sync.OnceValue(func() *hdrhistogram.Snapshot { return newHistogram().Export() })

// Count reports every observation, measured and censored alike.
func (s *Snapshot) Count() int64 {
	return s.measuredN + s.censoredN
}

func (s *Snapshot) CensoredCount() int64 {
	return s.censoredN
}

// InvalidCount reports observations rejected for a negative duration: a
// caller bug, kept separate rather than folded into the distribution.
func (s *Snapshot) InvalidCount() int64 {
	return s.invalidN
}

// Percentile reports the p-th percentile, p given as a fraction in [0, 1] —
// not as 0..100. p outside that range panics: it is a programmer mistake, and
// silently clamping it would print the wrong percentile under the right label.
//
// Check Quantile.Defined first: it is false when the distribution has no
// observations. The result is exact only when no censored observation could
// have taken that rank; otherwise Value is a lower bound. See Quantile.Exact.
func (s *Snapshot) Percentile(p float64) Quantile {
	return percentile(s, p)
}

// CountAtOrAbove counts the observations, censored ones included, whose
// bucket reaches d: a value within d's bucket counts. With d a Percentile of
// the same distribution, that is the calls that make up its tail.
func (s *Snapshot) CountAtOrAbove(d time.Duration) int64 {
	cum := s.combinedCumBars()
	if len(cum) == 0 {
		return 0
	}
	below := sort.Search(len(cum), func(i int) bool { return cum[i].upperNanos >= int64(d) })
	if below == 0 {
		return cum[len(cum)-1].cumCount
	}

	return cum[len(cum)-1].cumCount - cum[below-1].cumCount
}

func (s *Snapshot) significantFigures() int            { return int(s.measuredRaw.SignificantFigures) }
func (s *Snapshot) counts() (measured, censored int64) { return s.measuredN, s.censoredN }
func (s *Snapshot) thresholds() (lo, hi int64)         { return s.censoredMin, s.censoredMax }
func (s *Snapshot) measuredAt(rank int64) int64        { return valueAtRank(s.measuredCumBars(), rank) }
func (s *Snapshot) combinedAt(rank int64) int64        { return valueAtRank(s.combinedCumBars(), rank) }

// Merge combines snapshots by adding their raw counters, not by calling the
// library's Merge: that walks and re-records every bar and is an order of
// magnitude more expensive.
func Merge(snapshots ...*Snapshot) *Snapshot {
	merged := &Snapshot{censoredMin: math.MaxInt64}
	// A merge of nothing has no histograms; it adds nothing to another merge.
	snapshots = slices.DeleteFunc(slices.Clone(snapshots), func(s *Snapshot) bool { return s.measuredRaw == nil })
	if len(snapshots) == 0 {
		return merged
	}

	measuredCounts := make([]int64, len(snapshots[0].measuredRaw.Counts))
	censoredCounts := make([]int64, len(snapshots[0].censoredRaw.Counts))
	for _, s := range snapshots {
		addCounts(measuredCounts, s.measuredRaw.Counts)
		addCounts(censoredCounts, s.censoredRaw.Counts)
		merged.measuredN += s.measuredN
		merged.censoredN += s.censoredN
		merged.invalidN += s.invalidN
		if s.censoredN > 0 {
			merged.censoredMin = min(merged.censoredMin, s.censoredMin)
			merged.censoredMax = max(merged.censoredMax, s.censoredMax)
		}
	}
	merged.measuredRaw = withCounts(snapshots[0].measuredRaw, measuredCounts)
	merged.censoredRaw = withCounts(snapshots[0].censoredRaw, censoredCounts)
	return merged
}

func (s *Snapshot) measuredCumBars() []cumBar {
	s.measuredOnce.Do(func() {
		s.measuredCum = cumulative(hdrhistogram.Import(s.measuredRaw))
	})
	return s.measuredCum
}

func (s *Snapshot) combinedCumBars() []cumBar {
	s.combinedOnce.Do(func() {
		s.combinedCum = cumulative(hdrhistogram.Import(withCounts(s.measuredRaw, sumOf(s.measuredRaw.Counts, s.censoredRaw.Counts))))
	})
	return s.combinedCum
}

func rankFor(p float64, n int64) int64 {
	product := p * float64(n)
	if nearest := math.Round(product); math.Abs(product-nearest) <= 1e-9*math.Max(1, math.Abs(nearest)) {
		product = nearest
	}

	rank := min(max(int64(math.Ceil(product)), 1), n)
	return rank
}

// MinCount is the smallest number of observations n for which the percentile
// p lies below the maximum, that is rankFor(p, n) < n; with fewer, p is the
// max.
func MinCount(p float64) int64 {
	n := int64(1)
	for rankFor(p, n) >= n {
		n++
	}

	return n
}

// MinAbove is the fewest of n observations that must lie above a threshold for
// the percentile p of all n to lie above it: the observations at or below it
// must not reach the rank of p (rankFor), so n - rank + 1 of them are above.
// With p = 0.99 and n = 100 that is 2: one above the threshold is the maximum's
// business, two are p99's.
func MinAbove(p float64, n int64) int64 {
	if n < 1 {
		return 1
	}

	return n - rankFor(p, n) + 1
}

// addCounts accumulates b into a in place; a and b share the same histogram
// shape and therefore the same length.
func addCounts(a, b []int64) {
	for i, v := range b {
		a[i] += v
	}
}

func sumOf(a, b []int64) []int64 {
	sum := make([]int64, len(a))
	addCounts(sum, a)
	addCounts(sum, b)
	return sum
}

// withCounts returns a snapshot sharing shape with like but carrying counts.
func withCounts(like *hdrhistogram.Snapshot, counts []int64) *hdrhistogram.Snapshot {
	return &hdrhistogram.Snapshot{
		LowestTrackableValue:  like.LowestTrackableValue,
		HighestTrackableValue: like.HighestTrackableValue,
		SignificantFigures:    like.SignificantFigures,
		Counts:                counts,
	}
}

func cumulative(h *hdrhistogram.Histogram) []cumBar {
	var cum []cumBar
	var running int64
	for _, b := range h.Distribution() {
		if b.Count == 0 {
			continue
		}
		running += b.Count
		cum = append(cum, cumBar{upperNanos: b.To, cumCount: running})
	}
	return cum
}

// bucketShift is the width of v's bucket as a power of two, for a histogram of
// the given significant figures and a lowest trackable value of 1. The
// library keeps 2^ceil(log2(2 * 10^figures)) sub-buckets (2048 for 3 figures,
// 256 for 2): below that a bucket is one value, above it 2^(bits(v)-magnitude).
func bucketShift(v int64, figures int) int {
	magnitude := bits.Len64(2*pow10(figures) - 1)

	return max(0, bits.Len64(uint64(v))-magnitude) //nolint:gosec // v is a recorded latency or a threshold: the histogram rejects negatives
}

func pow10(n int) uint64 {
	p := uint64(1)
	for range n {
		p *= 10
	}

	return p
}

// lowestEquivalent is the smallest value stored in v's bucket of a histogram
// with the given significant figures.
func lowestEquivalent(v int64, figures int) int64 {
	shift := bucketShift(v, figures)

	return v >> shift << shift
}

// ExactBucketFloor recovers the lower edge from an exact, serialized run
// histogram percentile. Exact percentiles report the upper bucket edge.
// Censored observations may use a threshold instead and must not use this.
func ExactBucketFloor(upper time.Duration) (time.Duration, bool) {
	n := int64(upper)
	// HDR allocates full power-of-two bucket ranges through its configured max.
	if n < 0 || n >= (int64(1)<<bits.Len64(uint64(highestTrackableNanos))) || highestEquivalent(n, significantFigures) != n {
		return 0, false
	}
	return time.Duration(lowestEquivalent(n, significantFigures)), true
}

// highestEquivalent is the largest value stored in v's bucket.
func highestEquivalent(v int64, figures int) int64 {
	return lowestEquivalent(v, figures) + 1<<bucketShift(v, figures) - 1
}

func valueAtRank(cum []cumBar, rank int64) int64 {
	idx := sort.Search(len(cum), func(i int) bool { return cum[i].cumCount >= rank })
	if idx == len(cum) {
		if len(cum) == 0 {
			return 0
		}
		idx = len(cum) - 1
	}
	return cum[idx].upperNanos
}
