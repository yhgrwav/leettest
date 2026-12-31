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

package grpcsender

import (
	"slices"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type observedStreamEvents struct {
	opened, closed []time.Time
	gaps           []time.Duration
}

func (o *observedStreamEvents) StreamOpened(_ string, _, at time.Time) {
	o.opened = append(o.opened, at)
}
func (o *observedStreamEvents) StreamClosed(_ string, _, at time.Time) {
	o.closed = append(o.closed, at)
}
func (o *observedStreamEvents) StreamGap(_ string, _ time.Time, gap time.Duration) {
	o.gaps = append(o.gaps, gap)
}

// Ground: contract - two empty protobuf messages are still two messages with one gap, not three.
func TestStreamObservationUsesOnlyAdjacentBodiesForGaps(t *testing.T) {
	tick := time.Unix(100, 0)
	ms := func(n int) time.Time { return tick.Add(time.Duration(n) * time.Millisecond) }
	observer := &observedStreamEvents{}
	sample := streamSample{row: "wallet/Watch", tick: tick, stall: 10 * time.Millisecond, observer: observer}
	sample.open(ms(2))
	sample.message(ms(6), 0)
	sample.message(ms(16), 0)
	sample.message(ms(21), 9)
	sample.finish(ms(23), engine.StreamEOF)
	if sample.Stalled || sample.Messages != 3 || sample.Bytes != 9 || !sample.FirstAt.Equal(ms(6)) || sample.End != engine.StreamEOF {
		t.Fatalf("stream: %+v", sample.StreamOutcome)
	}
	if !slices.Equal(observer.gaps, []time.Duration{10 * time.Millisecond, 5 * time.Millisecond}) ||
		!slices.Equal(observer.opened, []time.Time{ms(2)}) || !slices.Equal(observer.closed, []time.Time{ms(23)}) {
		t.Fatal(observer)
	}
}

// Ground: boundary - initial and trailing silence count as a stall, not as message gaps or errors.
func TestStreamObservationCountsSilenceOnlyAboveThreshold(t *testing.T) {
	tick := time.Unix(100, 0)
	for _, tt := range []struct {
		name        string
		first, last time.Duration
		stalled     bool
	}{
		{"no messages", 0, 11, true}, {"exact threshold", 0, 10, false},
		{"late first", 11, 12, true}, {"silent after message", 1, 12, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &observedStreamEvents{}
			s := streamSample{tick: tick, stall: 10 * time.Millisecond, observer: recorder}
			s.open(tick.Add(time.Millisecond))
			if tt.first != 0 {
				s.message(tick.Add(tt.first*time.Millisecond), 0)
			}
			s.finish(tick.Add(tt.last*time.Millisecond), engine.StreamUnfinished)
			if s.Stalled != tt.stalled || s.End != engine.StreamUnfinished || len(recorder.gaps) != 0 || s.FirstAt.IsZero() != (tt.first == 0) {
				t.Fatalf("sample: %+v gaps: %v", s.StreamOutcome, recorder.gaps)
			}
		})
	}
}
