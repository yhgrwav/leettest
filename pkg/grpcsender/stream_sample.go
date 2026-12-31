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
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type streamSample struct {
	engine.StreamOutcome
	deadline   time.Time
	row        string
	tick, last time.Time
	stall      time.Duration
	observer   engine.StreamObserver
}

func (s *streamSample) open(at time.Time) {
	s.OpenedAt = at
	if s.observer != nil {
		s.observer.StreamOpened(s.row, s.tick, at)
	}
}

func (s *streamSample) noteSilence(at time.Time) {
	previous := s.last
	if previous.IsZero() {
		previous = s.tick
	}
	if s.stall > 0 && at.Sub(previous) > s.stall {
		s.Stalled = true
	}
}

func (s *streamSample) message(at time.Time, bytes uint64) {
	s.noteSilence(at)
	if s.Messages == 0 {
		s.FirstAt = at
	} else if s.observer != nil {
		s.observer.StreamGap(s.row, s.tick, at.Sub(s.last))
	}
	s.Messages++
	s.Bytes += bytes
	s.last = at
}

func (s *streamSample) finish(at time.Time, end engine.StreamEnd) {
	s.End = end
	if !s.OpenedAt.IsZero() {
		s.noteSilence(at)
		if s.observer != nil {
			s.observer.StreamClosed(s.row, s.tick, at)
		}
	}
}
