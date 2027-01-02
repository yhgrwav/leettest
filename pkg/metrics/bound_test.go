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
	"testing"
	"time"

	hdrhistogram "github.com/HdrHistogram/hdrhistogram-go"
)

// bothPercentiles reads p99 from a Snapshot and from a Buffer of the same
// distribution: the live view and the report must agree.
func bothPercentiles(t *testing.T, l *Latencies) (snap, buf Quantile) {
	t.Helper()

	b := NewBuffer()
	l.CopyInto(b)

	return l.Snapshot().Percentile(0.99), b.Percentile(0.99)
}

func record(l *Latencies, n int, d time.Duration) {
	for range n {
		l.Record(d)
	}
}

func recordCensored(l *Latencies, n int, threshold time.Duration) {
	for range n {
		l.RecordCensored(threshold)
	}
}

// Ground: contract — when every censored observation has the same threshold
// c and fewer than r measured ones can be below c, the r-th value is at least
// c: the bound is c itself, not the edge of c's bucket. A timeout of 1995ms
// read at its bucket's top claims more than is known.
func TestBoundIsTheThresholdWhenAllCensoredShareIt(t *testing.T) {
	for _, threshold := range []time.Duration{1995 * time.Millisecond, 999_600 * time.Microsecond, 5 * time.Second} {
		l := NewLatencies()
		record(l, 90, 10*time.Millisecond)
		recordCensored(l, 10, threshold)

		snap, buf := bothPercentiles(t, l)
		for name, q := range map[string]Quantile{"snapshot": snap, "buffer": buf} {
			if q.Exact || q.Value != threshold {
				t.Errorf("%s: timeout %v: p99 = %+v, want the bound %v itself", name, threshold, q, threshold)
			}
		}
	}
}

// Ground: contract — with thresholds of 5s and 3.2s (an abort cut some calls
// short) no single threshold is the bound. A censored call's true value is at
// least its own threshold, so the k-th smallest true value is at least the
// k-th smallest recorded value: p99, the 9th of the ten censored, is past the
// bottom of the 5s bucket (not 5s itself: the thresholds differ), and p95,
// landing on the 3.2s ones, claims no more than 3.2s.
func TestBoundWithMixedThresholdsIsTheBottomOfTheRanksBucket(t *testing.T) {
	l := NewLatencies()
	record(l, 90, 10*time.Millisecond)
	recordCensored(l, 5, 5*time.Second)
	recordCensored(l, 5, 3200*time.Millisecond)

	b := NewBuffer()
	l.CopyInto(b)
	snap := l.Snapshot()
	bottom := bucketBottom(5 * time.Second)

	for name, q := range map[string]Quantile{"snapshot": snap.Percentile(0.99), "buffer": b.Percentile(0.99)} {
		if q.Exact || q.Value != bottom {
			t.Errorf("%s: p99 = %+v, want the bottom of the 5s bucket, %v", name, q, bottom)
		}
	}
	for name, q := range map[string]Quantile{"snapshot": snap.Percentile(0.95), "buffer": b.Percentile(0.95)} {
		if q.Exact || q.Value > 3200*time.Millisecond {
			t.Errorf("%s: p95 = %+v, want a bound of at most 3.2s", name, q)
		}
	}
}

// bucketBottom is the lowest value the histograms store in d's bucket.
func bucketBottom(d time.Duration) time.Duration {
	h := hdrhistogram.New(lowestTrackableNanos, highestTrackableNanos, significantFigures)
	_ = h.RecordValue(int64(d))

	return time.Duration(h.Min())
}

// Ground: boundary — a measured call in the same bucket as the threshold may
// be below it, so it counts against the rank: here it makes 99 calls that may
// be below 5s, not fewer than the rank, and the bound falls back to the
// bottom of the bucket rather than claiming 5s.
func TestBoundCountsAMeasuredCallInTheThresholdsBucketAsBelowIt(t *testing.T) {
	l := NewLatencies()
	record(l, 98, 10*time.Millisecond)
	record(l, 1, 5002*time.Millisecond)
	recordCensored(l, 1, 5*time.Second)

	bottom := bucketBottom(5 * time.Second)

	snap, buf := bothPercentiles(t, l)
	for name, q := range map[string]Quantile{"snapshot": snap, "buffer": buf} {
		if q.Exact || q.Value != bottom {
			t.Errorf("%s: p99 = %+v, want the bottom of the 5s bucket, %v", name, q, bottom)
		}
	}
}

// Ground: contract — merging keeps the thresholds exact: two parts censored at
// the same c merge to a bound of c; parts censored at 5s and 3.2s no longer
// share one, and the bound is the bottom of the rank's bucket. Both the
// report's Merge and the live view's MergeInto.
func TestMergeKeepsTheSmallestAndLargestThreshold(t *testing.T) {
	part := func(threshold time.Duration) *Latencies {
		l := NewLatencies()
		record(l, 45, 10*time.Millisecond)
		recordCensored(l, 5, threshold)

		return l
	}
	merged := func(a, b *Latencies) (snap, buf Quantile) {
		ba, bb, dst := NewBuffer(), NewBuffer(), NewBuffer()
		a.CopyInto(ba)
		b.CopyInto(bb)
		MergeInto(dst, ba, bb)

		return Merge(a.Snapshot(), b.Snapshot()).Percentile(0.99), dst.Percentile(0.99)
	}

	snap, buf := merged(part(1995*time.Millisecond), part(1995*time.Millisecond))
	for name, q := range map[string]Quantile{"snapshot": snap, "buffer": buf} {
		if q.Value != 1995*time.Millisecond {
			t.Errorf("%s: same threshold merged: p99 = %+v, want 1.995s", name, q)
		}
	}

	// Thresholds of 5s and 3.2s merged: no longer one threshold, so the
	// bound is the bottom of the rank's bucket, 5s's here, not 5s itself.
	snap, buf = merged(part(5*time.Second), part(3200*time.Millisecond))
	for name, q := range map[string]Quantile{"snapshot": snap, "buffer": buf} {
		if q.Value != bucketBottom(5*time.Second) {
			t.Errorf("%s: 5s and 3.2s merged: p99 = %+v, want the bottom of the 5s bucket", name, q)
		}
	}
}

// Ground: boundary — the docs promise a percentile at most 0.1% above the
// true value and a pass bound at most 0.1% below it (reference.md «Пределы»,
// report.md «Поля JSON»). Three significant figures make a bucket at most
// 1/1024 of its bottom wide, and 1/1024 < 0.1%; the worst case is a value
// exactly on a bucket's bottom. Checked on every bucket of the run histogram,
// bottom and top, on both read paths. A coarser histogram (fewer figures) or a
// percentile that reads another edge turns this red.
func TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent(t *testing.T) {
	// The flat width-one range is exact; a few of its values, then both edges
	// of every doubling bucket up to the hour. The bottom is the worst case:
	// the reported top of its sub-bucket is a full sub-bucket width above it.
	// The last bucket's top is past the hour, so the largest value the
	// histogram keeps stands in for it.
	values := []time.Duration{0, 1, 2, 1023, 2047}
	for idx := 2 * subBucketHalfCount; lowestValueAt(idx) <= highestTrackableNanos; idx += subBucketHalfCount {
		bottom := lowestValueAt(idx)
		top := min(bottom+subBucketHalfCount*subBucketWidthAt(idx)-1, highestTrackableNanos)
		values = append(values, time.Duration(bottom), time.Duration(top))
	}

	// The worst error seen, logged for the record the docs cite; the checks
	// below stay in integers.
	var worstOver, worstUnder float64

	for _, v := range values {
		l := NewLatencies()
		l.Record(v)

		snap, buf := bothPercentiles(t, l)
		for name, q := range map[string]Quantile{"snapshot": snap, "buffer": buf} {
			if !q.Defined || !q.Exact {
				t.Fatalf("%s: one measured value %v: p99 = %+v, want an exact defined percentile", name, v, q)
			}
			if q.Value < v {
				t.Errorf("%s: one value %v: p99 = %v, below the value itself", name, v, q.Value)
			}
			if over := q.Value - v; 1024*over > v {
				t.Errorf("%s: one value %v: p99 = %v, %v above it — more than 1/1024 (0.1%%)", name, v, q.Value, over)
			}
			if under := q.Value - q.Low; 1024*under > q.Value {
				t.Errorf("%s: one value %v: p99 = %v, pass bound %v — more than 1/1024 (0.1%%) below it", name, v, q.Value, q.Low)
			}
			if v > 0 {
				worstOver = max(worstOver, 100*float64(q.Value-v)/float64(v))
			}
			if q.Value > 0 {
				worstUnder = max(worstUnder, 100*float64(q.Value-q.Low)/float64(q.Value))
			}
		}
	}

	t.Logf("%d bucket edges, both read paths: the value is at worst %.4f%% above the true one, the pass bound %.4f%% below the value; the docs promise 0.1%%", len(values), worstOver, worstUnder)
}

// Ground: contract — the bucket edges computed here are the library's own: a
// histogram holding one value reports its bucket's bottom as Min and its top
// as Max. Checked from 1ns to the hour at every figure count a histogram here
// uses (the run's and the window's), so a change of the histogram's shape is
// caught here rather than as a wrong bound.
func TestBucketEdgesMatchTheHistograms(t *testing.T) {
	for _, figures := range []int{significantFigures, windowSignificantFigures} {
		for v := int64(1); v <= highestTrackableNanos; v = v*103/100 + 1 {
			h := hdrhistogram.New(lowestTrackableNanos, highestTrackableNanos, figures)
			_ = h.RecordValue(v)
			if lowestEquivalent(v, figures) != h.Min() || highestEquivalent(v, figures) != h.Max() {
				t.Fatalf("%d figures, %d: edges [%d, %d], histogram [%d, %d]", figures, v,
					lowestEquivalent(v, figures), highestEquivalent(v, figures), h.Min(), h.Max())
			}
		}
	}
}

// Ground: contract — a serialized exact percentile recovers the actual
// histogram's lower edge, including the final allocated bucket, and an
// interior value or impossible bucket cannot masquerade as an exact one.
func TestExactBucketFloorMatchesHistogram(t *testing.T) {
	h := hdrhistogram.New(lowestTrackableNanos, highestTrackableNanos, significantFigures)
	const finalBucket = int64(1<<42) - 1
	for _, v := range []int64{0, 1, 1234567, highestTrackableNanos, finalBucket} {
		h.Reset()
		if err := h.RecordValue(v); err != nil {
			t.Fatal(err)
		}
		floor, ok := ExactBucketFloor(time.Duration(h.Max()))
		if !ok || floor != time.Duration(h.Min()) {
			t.Fatalf("value %d: bucket [%d,%d], recovered %v %v", v, h.Min(), h.Max(), floor, ok)
		}
		if h.Max() > h.Min() {
			if _, interior := ExactBucketFloor(time.Duration(h.Max() - 1)); interior {
				t.Fatal("interior of a bucket accepted")
			}
		}
	}
	for _, v := range []time.Duration{-1, time.Duration(1<<43) - 1} {
		if _, ok := ExactBucketFloor(v); ok {
			t.Fatalf("accepted impossible endpoint %v", v)
		}
	}
}

// Ground: contract — a saved quantile lacks Low; its bucket's physical
// lower bound must equal the histogram's exact quantile floor.
func TestExactBucketFloorMatchesQuantileFloor(t *testing.T) {
	for _, value := range []time.Duration{0, 1, 2047, 2048, 2050, 1 * time.Millisecond, 10*time.Second + 900*time.Nanosecond, time.Hour} {
		l := NewLatencies()
		l.Record(value)
		q := l.Snapshot().Percentile(.99)
		floor, ok := ExactBucketFloor(q.Value)
		if !q.Defined || !q.Exact || !ok || floor != q.Floor() || floor > value {
			t.Fatalf("value %v: quantile %+v floor %v", value, q, floor)
		}
	}
}
