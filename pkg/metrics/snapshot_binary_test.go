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
	"bytes"
	"encoding"
	"encoding/binary"
	"hash/crc32"
	"math"
	"strings"
	"testing"
	"time"
)

var (
	_ encoding.BinaryMarshaler   = (*Snapshot)(nil)
	_ encoding.BinaryUnmarshaler = (*Snapshot)(nil)
)

// percentilesUnderTest are the ones the report prints plus the edges.
var percentilesUnderTest = []float64{0, 0.001, 0.25, 0.5, 0.9, 0.95, 0.99, 0.999, 0.9999, 1}

// spread records n measured values over [from, from+span) and c censored at
// threshold, plus inv invalid ones.
func spread(l *Latencies, n int, from, span time.Duration, c int, threshold time.Duration, inv int) {
	for i := range n {
		l.Record(from + span*time.Duration(i)/time.Duration(max(n, 1)))
	}
	for range c {
		l.RecordCensored(threshold)
	}
	for range inv {
		l.Record(-time.Millisecond)
	}
}

func roundTrip(t *testing.T, s *Snapshot) *Snapshot {
	t.Helper()
	data, err := s.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	var got Snapshot
	if err := got.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	return &got
}

func sameDistribution(t *testing.T, name string, got, want *Snapshot) {
	t.Helper()
	if got.Count() != want.Count() || got.CensoredCount() != want.CensoredCount() || got.InvalidCount() != want.InvalidCount() {
		t.Errorf("%s: counts %d/%d/%d, want %d/%d/%d", name,
			got.Count(), got.CensoredCount(), got.InvalidCount(),
			want.Count(), want.CensoredCount(), want.InvalidCount())
	}
	for _, p := range percentilesUnderTest {
		if g, w := got.Percentile(p), want.Percentile(p); g != w {
			t.Errorf("%s: Percentile(%v) = %+v, want %+v", name, p, g, w)
		}
	}
	for _, d := range []time.Duration{0, time.Millisecond, 20 * time.Millisecond, 250 * time.Millisecond, time.Hour} {
		if g, w := got.CountAtOrAbove(d), want.CountAtOrAbove(d); g != w {
			t.Errorf("%s: CountAtOrAbove(%v) = %d, want %d", name, d, g, w)
		}
	}
}

func snapshotsUnderTest() map[string]*Snapshot {
	empty := NewLatencies()

	measuredOnly := NewUncensoredLatencies()
	spread(measuredOnly, 5000, time.Millisecond, 40*time.Millisecond, 0, 0, 0)

	// p99 among the censored: Exact must come back false.
	censoredTail := NewLatencies()
	spread(censoredTail, 980, 2*time.Millisecond, 10*time.Millisecond, 20, 300*time.Millisecond, 3)

	// Two thresholds, so the bounds are a range, and a value past the
	// histogram's top, which lands among the censored at the top.
	twoThresholds := NewLatencies()
	spread(twoThresholds, 300, 100*time.Microsecond, 5*time.Millisecond, 5, 50*time.Millisecond, 0)
	spread(twoThresholds, 0, 0, 0, 7, 2*time.Second, 1)
	twoThresholds.Record(2 * time.Hour)

	return map[string]*Snapshot{
		"empty":          empty.Snapshot(),
		"measured only":  measuredOnly.Snapshot(),
		"censored tail":  censoredTail.Snapshot(),
		"two thresholds": twoThresholds.Snapshot(),
	}
}

// Ground: contract — a saved snapshot reads back as the same distribution:
// every count, every percentile with its Low, Exact and Defined, and the tail
// counts.
func TestSnapshotBinary_RoundTripKeepsTheDistribution(t *testing.T) {
	for name, s := range snapshotsUnderTest() {
		sameDistribution(t, name, roundTrip(t, s), s)
	}
}

// Ground: contract — the reason the format exists: snapshots saved on two
// machines and merged give what merging the originals gives, Exact included.
func TestSnapshotBinary_MergeOfReadBackEqualsMergeOfOriginals(t *testing.T) {
	all := snapshotsUnderTest()
	a, b := all["censored tail"], all["two thresholds"]
	want := Merge(a, b)
	got := Merge(roundTrip(t, a), roundTrip(t, b))
	sameDistribution(t, "merged", got, want)
	if p := got.Percentile(0.99); !p.Defined || p.Exact {
		t.Errorf("merged p99 = %+v: 32 of 1313 censored must keep it a lower bound", p)
	}

	three := Merge(a, b, all["measured only"])
	sameDistribution(t, "merged three", Merge(roundTrip(t, a), roundTrip(t, b), roundTrip(t, all["measured only"])), three)

	// A merged snapshot saves and reads back too.
	sameDistribution(t, "merged, round trip", roundTrip(t, want), want)
}

// Ground: boundary — Merge's empty result (no snapshots) has a shape of its
// own; saving it is an error, not a panic or a snapshot that fails Merge later.
func TestSnapshotBinary_EmptyMergeIsRefused(t *testing.T) {
	if _, err := Merge().MarshalBinary(); err == nil {
		t.Error("MarshalBinary of Merge() = nil error, want an error")
	}
}

// Ground: contract — a format version this build does not know is an error
// that names the version, never a silent read.
func TestSnapshotBinary_UnknownVersionIsRefused(t *testing.T) {
	data, err := snapshotsUnderTest()["censored tail"].MarshalBinary()
	if err != nil || len(data) <= len(snapshotMagic) {
		t.Fatalf("MarshalBinary = %d bytes, %v", len(data), err)
	}
	for _, v := range []byte{0, 2, 255} {
		bad := append([]byte(nil), data...)
		bad[len(snapshotMagic)] = v
		var s Snapshot
		err := s.UnmarshalBinary(bad)
		if err == nil || !strings.Contains(err.Error(), "version") {
			t.Errorf("version %d: err = %v, want a version error", v, err)
		}
	}

	var s Snapshot
	if err := s.UnmarshalBinary([]byte("not a snapshot at all")); err == nil {
		t.Error("foreign bytes: nil error")
	}
}

// Ground: boundary — every truncation and a trailing byte are errors: a cut
// file must not read as a smaller distribution.
func TestSnapshotBinary_TruncatedOrTrailingIsRefused(t *testing.T) {
	data, err := snapshotsUnderTest()["two thresholds"].MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for n := range len(data) {
		var s Snapshot
		if err := s.UnmarshalBinary(data[:n]); err == nil {
			t.Fatalf("first %d of %d bytes: nil error", n, len(data))
		}
	}
	var s Snapshot
	if err := s.UnmarshalBinary(append(append([]byte(nil), data...), 0)); err == nil {
		t.Error("a trailing byte: nil error")
	}
}

// Ground: boundary — damage inside a valid range (a threshold, a bucket count)
// reads as another distribution unless caught: every single-bit flip of a
// saved snapshot is an error.
func TestSnapshotBinary_EveryBitFlipIsRefused(t *testing.T) {
	data, err := snapshotsUnderTest()["censored tail"].MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), data...)
	for i := range len(bad) * 8 {
		bad[i/8] ^= 1 << (i % 8)
		var s Snapshot
		if err := s.UnmarshalBinary(bad); err == nil {
			t.Fatalf("bit %d of byte %d flipped: nil error", i%8, i/8)
		}
		bad[i/8] ^= 1 << (i % 8)
	}
}

// header builds a version-1 input by hand, for inputs Marshal never makes,
// sealed with a valid checksum so the parser sees them.
func header(fields ...uint64) []byte {
	return seal(unsealed(fields...))
}

func unsealed(fields ...uint64) []byte {
	b := append([]byte(snapshotMagic), snapshotVersion)
	for _, f := range fields {
		b = binary.AppendUvarint(b, f)
	}
	return b
}

func seal(b []byte) []byte {
	return binary.BigEndian.AppendUint32(b, crc32.Checksum(b, castagnoli))
}

// histogramBytes is one histogram in the wire layout: shape, then the
// non-empty buckets as (gap, count) pairs.
func histogramBytes(lowest, highest, figures, length uint64, pairs ...uint64) []uint64 {
	return append([]uint64{lowest, highest, figures, length, uint64(len(pairs) / 2)}, pairs...)
}

// Ground: boundary — inputs Marshal never writes but a damaged or forged file
// can hold: each is an error, and none panics.
func TestSnapshotBinary_MalformedIsRefused(t *testing.T) {
	good := uint64(len(emptyExport().Counts))
	shape := func(pairs ...uint64) []uint64 {
		return histogramBytes(lowestTrackableNanos, uint64(highestTrackableNanos), significantFigures, good, pairs...)
	}
	cat := func(parts ...[]uint64) []uint64 {
		var all []uint64
		for _, p := range parts {
			all = append(all, p...)
		}
		return all
	}

	cases := map[string][]uint64{
		"other figures":         cat(histogramBytes(1, uint64(highestTrackableNanos), 2, good), shape(), []uint64{0}),
		"other top":             cat(histogramBytes(1, uint64(time.Minute), 3, good), shape(), []uint64{0}),
		"wrong length":          cat(histogramBytes(1, uint64(highestTrackableNanos), 3, good+1), shape(), []uint64{0}),
		"bucket past the end":   cat(shape(good, 1), shape(), []uint64{0}),
		"zero count":            cat(shape(3, 0), shape(), []uint64{0}),
		"count overflows":       cat(shape(0, math.MaxInt64, 0, 1), shape(), []uint64{0}),
		"count too large":       cat(shape(0, math.MaxUint64), shape(), []uint64{0}),
		"more pairs than room":  cat(histogramBytes(1, uint64(highestTrackableNanos), 3, good, 0, 1)[:4], []uint64{good + 1}, shape(), []uint64{0}),
		"censored, no bounds":   cat(shape(), shape(5, 1), []uint64{0}),
		"bounds reversed":       cat(shape(), shape(5, 1), []uint64{9, 3, 0}),
		"bound above the top":   cat(shape(), shape(5, 1), []uint64{3, uint64(highestTrackableNanos) + 1, 0}),
		"invalid count too big": cat(shape(), shape(), []uint64{math.MaxUint64}),
		"total overflows":       cat(shape(0, math.MaxInt64), shape(5, 1), []uint64{3, 3, 0}),
	}
	for name, fields := range cases {
		var s Snapshot
		if err := s.UnmarshalBinary(header(fields...)); err == nil {
			t.Errorf("%s: nil error", name)
		}
	}

	// The hand-built layout is the real one: the same fields, well formed, read.
	var s Snapshot
	if err := s.UnmarshalBinary(header(cat(shape(5, 2), shape(7, 1), []uint64{40, 40, 1})...)); err != nil {
		t.Fatalf("well-formed hand-built input: %v", err)
	}
	if s.Count() != 3 || s.CensoredCount() != 1 || s.InvalidCount() != 1 {
		t.Errorf("hand-built: counts %d/%d/%d, want 3/1/1", s.Count(), s.CensoredCount(), s.InvalidCount())
	}

	// The same input with its last number, the invalid count 1, written in two
	// bytes instead of one.
	wellFormed := unsealed(cat(shape(5, 2), shape(7, 1), []uint64{40, 40, 1})...)
	overlong := append([]byte(nil), wellFormed[:len(wellFormed)-1]...)
	overlong = seal(append(overlong, 0x81, 0x00))
	if err := new(Snapshot).UnmarshalBinary(overlong); err == nil {
		t.Error("overlong varint: nil error")
	}
}

// Ground: boundary — whatever the bytes, UnmarshalBinary returns: an error or
// a snapshot whose queries and Merge do not panic.
func FuzzSnapshotUnmarshalBinary(f *testing.F) {
	for _, s := range snapshotsUnderTest() {
		data, err := s.MarshalBinary()
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte{})
	f.Add(header(1))
	other := snapshotsUnderTest()["censored tail"]

	f.Fuzz(func(t *testing.T, data []byte) {
		var s Snapshot
		if err := s.UnmarshalBinary(data); err != nil {
			return
		}
		m := Merge(&s, other)
		for _, p := range percentilesUnderTest {
			_ = s.Percentile(p)
			_ = m.Percentile(p)
		}
		_ = s.CountAtOrAbove(time.Millisecond)
		again, err := s.MarshalBinary()
		if err != nil {
			t.Fatalf("a snapshot that read does not save: %v", err)
		}
		if !bytes.Equal(again, data) {
			t.Fatalf("read then saved differs: the format must be canonical")
		}
	})
}
