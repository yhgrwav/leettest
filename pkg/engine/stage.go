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
	"math/bits"
	"sort"
	"time"
)

// Stage is one stretch of a call's plan. A stage with StartRPS == TargetRPS
// holds that rate; otherwise the rate moves linearly from StartRPS to
// TargetRPS over Duration.
type Stage struct {
	StartRPS  int
	TargetRPS int
	Duration  time.Duration
}

// offset is the moment of tick i from the stage start; false once it is not
// before Duration. It is the only place the pace is computed: the dispatcher,
// the scheduler and the schedule's count all ask it.
//
// A constant stage is the integer formula i·1s/rps. A ramp a to b over D puts
// tick i at the least t with a·t + (b-a)·t²/(2D) >= i (the calls sent by t
// are the area under the rate), written as t = 2i / (a + sqrt(a² +
// 2i(b-a)/D)) so that a small a does not cancel; the count of ticks is
// ceil(D·(a+b)/2), decided in whole numbers, not by where the
// float lands.
func (s Stage) offset(i int) (time.Duration, bool) {
	if s.StartRPS == s.TargetRPS {
		if s.TargetRPS < 1 {
			return 0, false
		}
		if int64(i) > math.MaxInt64/int64(time.Second) {
			return s.largeConstantOffset(uint64(i)) //nolint:gosec // the slow path requires a positive index
		}
		at := time.Duration(i) * time.Second / time.Duration(s.TargetRPS)

		return at, at < s.Duration
	}

	return s.rampOffset(i)
}

func (s Stage) largeConstantOffset(i uint64) (time.Duration, bool) {
	rate := uint64(s.TargetRPS) //nolint:gosec // the caller checked the rate is positive
	hi, lo := bits.Mul64(i, uint64(time.Second))
	if hi >= rate {
		return 0, false
	}
	at, _ := bits.Div64(hi, lo, rate)
	if s.Duration <= 0 || at >= uint64(s.Duration) { //nolint:gosec // the duration is positive here
		return 0, false
	}

	return time.Duration(at), true //nolint:gosec // at is below the positive stage duration
}

// Ticks is how many requests the stage places: the count offset walks, told
// by arithmetic, so a stage of hours costs no more than one of a second. A
// constant stage places ceil(D·rps / 1s) (tick i is before D iff i·1s < D·rps),
// a ramp ceil(D·(a+b) / 2s), both in 128 bits. A count past
// uint64 is math.MaxUint64.
func (s Stage) Ticks() uint64 {
	if s.Duration <= 0 || s.StartRPS < 0 || s.TargetRPS < 0 {
		return 0
	}

	if s.StartRPS == s.TargetRPS {
		return ceilDiv128(uint64(s.Duration), uint64(s.TargetRPS), uint64(time.Second))
	}

	return ceilDiv128(uint64(s.Duration), uint64(s.StartRPS)+uint64(s.TargetRPS), 2*uint64(time.Second))
}

// ticksAfter counts a validated stage's ticks at or after cutoff, using the
// same rounded offsets as the scheduler. A binary search instead of walking
// the ticks keeps validation and reporting independent of total request count.
func (s Stage) ticksAfter(cutoff time.Duration) int {
	count := int(min(s.Ticks(), uint64(math.MaxInt))) //nolint:gosec // the count is capped at MaxInt
	if cutoff <= 0 {
		return count
	}
	if cutoff >= s.Duration {
		return 0
	}

	before := sort.Search(count, func(i int) bool {
		at, ok := s.offset(i)
		return !ok || at >= cutoff
	})

	return count - before
}

// ceilDiv128 is ceil(x·y / d) for d > 0, saturating at math.MaxUint64.
func ceilDiv128(x, y, d uint64) uint64 {
	hi, lo := bits.Mul64(x, y)

	lo, carry := bits.Add64(lo, d-1, 0)
	hi, _ = bits.Add64(hi, 0, carry)
	if hi >= d {
		return math.MaxUint64
	}

	q, _ := bits.Div64(hi, lo, d)

	return q
}

func (s Stage) rampOffset(i int) (time.Duration, bool) {
	if i < 0 || s.Duration <= 0 || s.StartRPS < 0 || s.TargetRPS < 0 {
		return 0, false
	}
	// The tick exists iff i·2·10⁹ < D(ns)·(a+b). Keep both products
	// for the descending ramp's discriminant.
	leftHi, leftLo := bits.Mul64(uint64(i), 2*uint64(time.Second))
	rightHi, rightLo := bits.Mul64(uint64(s.Duration), uint64(s.StartRPS)+uint64(s.TargetRPS))
	if leftHi > rightHi || (leftHi == rightHi && leftLo >= rightLo) {
		return 0, false
	}
	if i == 0 {
		return 0, true
	}

	a, b := float64(s.StartRPS), float64(s.TargetRPS)
	n := float64(i)
	var disc float64
	if s.StartRPS > s.TargetRPS {
		// Rewrite a² - 2i(a-b)/D(s) as b² + (a-b)·remaining/D(ns).
		// Subtract the products before converting to float so a near-zero
		// remainder is preserved even when the products round to the same float.
		lo, borrow := bits.Sub64(rightLo, leftLo, 0)
		hi, _ := bits.Sub64(rightHi, leftHi, borrow)
		remaining := float64(hi)*0x1p64 + float64(lo)
		disc = b*b + float64(s.StartRPS-s.TargetRPS)*remaining/float64(s.Duration)
	} else {
		disc = a*a + 2*n*(b-a)/s.Duration.Seconds()
	}
	if disc < 0 {
		return 0, false
	}
	at := math.Round(2 * n / (a + math.Sqrt(disc)) * float64(time.Second))
	if at >= 0x1p63 {
		return s.Duration - 1, true
	}

	// The count above says this tick is before the end; a float that lands on
	// the end does not move it out of the stage.
	return min(time.Duration(at), s.Duration-1), true
}

// rateBounds is the planned rate x into the stage, as the whole numbers just
// under and just over it. Whole-number arithmetic: a float gives 28.000000000000004
// for an exact 28 and the report would say 29.
func (s Stage) rateBounds(x time.Duration) (floor, ceil int) {
	a, b := s.StartRPS, s.TargetRPS
	if a == b || s.Duration <= 0 {
		return a, a
	}
	// The one caller, ratesOver, passes x from 0 to s.Duration, and the
	// Duration is above 0 (checked above), so q is at most gain and r is below
	// the Duration. Every release build is 64-bit, where an int holds both.
	gain := uint64(max(a, b) - min(a, b))          //nolint:gosec // the larger rate minus the smaller one is not negative
	hi, lo := bits.Mul64(gain, uint64(x))          //nolint:gosec // x is from 0 to s.Duration
	q, r := bits.Div64(hi, lo, uint64(s.Duration)) //nolint:gosec // s.Duration > 0 is checked above
	moved := int(q)                                //nolint:gosec // q is at most gain, which came from an int
	if b > a {
		return a + moved, a + moved + min(int(r), 1) //nolint:gosec // r is below s.Duration, which fits an int on 64-bit
	}

	return a - moved - min(int(r), 1), a - moved //nolint:gosec // r is below s.Duration, which fits an int on 64-bit
}
