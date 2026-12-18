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
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"

	hdrhistogram "github.com/HdrHistogram/hdrhistogram-go"
)

// The binary form of a Snapshot, version 1:
//
//	"LTSNAP" version(1 byte)
//	measured histogram, censored histogram
//	[censoredMin censoredMax]  only when the censored histogram is not empty
//	invalid count
//	CRC-32C (Castagnoli) of every byte before it, 4 bytes big-endian
//
// A histogram is its shape (lowest, highest, significant figures, number of
// buckets) and its non-empty buckets: their number, then per bucket the gap
// from the previous one (from -1 for the first, so the first gap is its index)
// and the count. Every number is a minimal unsigned varint. Measured and
// censored totals are not stored: they are the sums of the buckets.
//
// The form is canonical: a valid input reads back and saves to the same bytes.
// The checksum catches a value changed inside its valid range, which the
// structure alone cannot: a flipped bit in a threshold or a bucket count.
const (
	snapshotMagic   = "LTSNAP"
	snapshotVersion = 1
)

var errSnapshotData = errors.New("metrics: not a valid snapshot")

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

const checksumLen = 4

// MarshalBinary saves the snapshot: both histograms, the censoring thresholds
// and the invalid count, enough to read it back with UnmarshalBinary and merge
// it on another machine.
func (s *Snapshot) MarshalBinary() ([]byte, error) {
	if s.measuredRaw == nil || s.censoredRaw == nil {
		return nil, fmt.Errorf("%w: the snapshot has no histograms", errSnapshotData)
	}

	b := append([]byte(snapshotMagic), snapshotVersion)
	b = appendHistogram(b, s.measuredRaw)
	b = appendHistogram(b, s.censoredRaw)
	if s.censoredN > 0 {
		b = binary.AppendUvarint(b, uint64(s.censoredMin)) //nolint:gosec // thresholds are clamped into [0, highestTrackableNanos]
		b = binary.AppendUvarint(b, uint64(s.censoredMax)) //nolint:gosec // as above
	}
	b = binary.AppendUvarint(b, uint64(s.invalidN)) //nolint:gosec // a count, never negative
	b = binary.BigEndian.AppendUint32(b, crc32.Checksum(b, castagnoli))

	return b, nil
}

func appendHistogram(b []byte, h *hdrhistogram.Snapshot) []byte {
	b = binary.AppendUvarint(b, uint64(h.LowestTrackableValue))  //nolint:gosec // the package's constants, positive
	b = binary.AppendUvarint(b, uint64(h.HighestTrackableValue)) //nolint:gosec // as above
	b = binary.AppendUvarint(b, uint64(h.SignificantFigures))    //nolint:gosec // as above
	b = binary.AppendUvarint(b, uint64(len(h.Counts)))

	var nonEmpty uint64
	for _, c := range h.Counts {
		if c != 0 {
			nonEmpty++
		}
	}
	b = binary.AppendUvarint(b, nonEmpty)

	prev := -1
	for i, c := range h.Counts {
		if c == 0 {
			continue
		}
		b = binary.AppendUvarint(b, uint64(i-prev-1)) //nolint:gosec // i > prev
		b = binary.AppendUvarint(b, uint64(c))        //nolint:gosec // a bucket count, never negative
		prev = i
	}

	return b
}

// UnmarshalBinary reads what MarshalBinary saved. A version other than this
// build's, a histogram of another shape, a cut or overlong input, or counts
// that do not add up are errors; the snapshot is left unchanged then. It must
// not be called on a snapshot other goroutines are reading.
func (s *Snapshot) UnmarshalBinary(data []byte) error {
	if len(data) < len(snapshotMagic)+1 || string(data[:len(snapshotMagic)]) != snapshotMagic {
		return fmt.Errorf("%w: no snapshot header", errSnapshotData)
	}
	if v := data[len(snapshotMagic)]; v != snapshotVersion {
		return fmt.Errorf("%w: format version %d, this build reads version %d", errSnapshotData, v, snapshotVersion)
	}

	body := data[:max(len(data)-checksumLen, 0)]
	if len(body) <= len(snapshotMagic) || crc32.Checksum(body, castagnoli) != binary.BigEndian.Uint32(data[len(body):]) {
		return fmt.Errorf("%w: checksum mismatch: the data is cut or damaged", errSnapshotData)
	}

	r := reader{data: body[len(snapshotMagic)+1:]}
	measuredRaw, measuredN := r.histogram()
	censoredRaw, censoredN := r.histogram()
	censoredMin, censoredMax := int64(math.MaxInt64), int64(0)
	if censoredN > 0 {
		censoredMin, censoredMax = r.int(highestTrackableNanos), r.int(highestTrackableNanos)
		if r.err == nil && censoredMin > censoredMax {
			r.fail("censoring thresholds out of order")
		}
	}
	invalidN := r.int(math.MaxInt64)
	if r.err == nil && len(r.data) > 0 {
		r.fail("bytes after the end")
	}
	if r.err == nil && measuredN > math.MaxInt64-censoredN {
		r.fail("counts overflow")
	}
	if r.err != nil {
		return r.err
	}

	*s = Snapshot{
		measuredRaw: measuredRaw,
		censoredRaw: censoredRaw,
		measuredN:   measuredN,
		censoredN:   censoredN,
		censoredMin: censoredMin,
		censoredMax: censoredMax,
		invalidN:    invalidN,
	}

	return nil
}

// reader decodes minimal uvarints and keeps the first error; after it every
// read returns zero.
type reader struct {
	data []byte
	err  error
	// base is the error the failures wrap; nil means errSnapshotData.
	base error
}

func (r *reader) fail(what string) {
	if r.err == nil {
		base := r.base
		if base == nil {
			base = errSnapshotData
		}
		r.err = fmt.Errorf("%w: %s", base, what)
	}
}

func (r *reader) uint() uint64 {
	if r.err != nil {
		return 0
	}
	v, n := binary.Uvarint(r.data)
	if n <= 0 {
		r.fail("cut short")
		return 0
	}
	if n != len(binary.AppendUvarint(nil, v)) {
		r.fail("a number in a longer form than needed")
		return 0
	}
	r.data = r.data[n:]

	return v
}

// int reads a number in [0, limit].
func (r *reader) int(limit int64) int64 {
	v := r.uint()
	if v > uint64(limit) { //nolint:gosec // limit is positive
		r.fail("a number out of range")
		return 0
	}

	return int64(v) //nolint:gosec // checked above
}

// histogram reads one histogram, refusing any shape but the one this package
// records into: Merge adds bucket counts index by index.
func (r *reader) histogram() (h *hdrhistogram.Snapshot, total int64) {
	like := emptyExport()
	lowest, highest, figures := r.uint(), r.uint(), r.uint()
	length := r.uint()
	if r.err != nil {
		return nil, 0
	}
	if lowest != uint64(like.LowestTrackableValue) || highest != uint64(like.HighestTrackableValue) || //nolint:gosec // the package's constants, positive
		figures != uint64(like.SignificantFigures) || length != uint64(len(like.Counts)) { //nolint:gosec // as above
		r.fail(fmt.Sprintf("a histogram of another shape (%d..%d, %d figures, %d buckets)", lowest, highest, figures, length))
		return nil, 0
	}

	nonEmpty := r.uint()

	counts := make([]int64, length)
	next := uint64(0)
	for range nonEmpty {
		gap := r.uint()
		count := r.int(math.MaxInt64)
		if r.err != nil {
			return nil, 0
		}
		if gap >= length-next {
			r.fail("a bucket past the end")
			return nil, 0
		}
		if count == 0 {
			r.fail("an empty bucket listed")
			return nil, 0
		}
		if count > math.MaxInt64-total {
			r.fail("counts overflow")
			return nil, 0
		}
		i := next + gap
		counts[i] = count
		total += count
		next = i + 1
	}

	return withCounts(like, counts), total
}
