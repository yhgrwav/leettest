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

import "time"

// StreamOptions bounds a server stream. Zero MaxMessages or StallTimeout disables that option.
type StreamOptions struct {
	MaxDuration  time.Duration
	MaxMessages  uint64
	StallTimeout time.Duration
}

// StreamEnd separates observed terminal statuses from calls the client stopped watching.
type StreamEnd string

const (
	StreamEOF         StreamEnd = "eof"
	StreamError       StreamEnd = "error"
	StreamMaxMessages StreamEnd = "max_messages"
	StreamMaxDuration StreamEnd = "max_duration"
	StreamUnfinished  StreamEnd = "unfinished"
	StreamAborted     StreamEnd = "aborted"
	StreamDeadline    StreamEnd = "deadline"
)

// StreamOutcome contains facts about a single stream. Zero FirstAt means no message arrived.
// Complete messages contribute their decompressed size; no message bodies are retained.
type StreamOutcome struct {
	OpenedAt, FirstAt        time.Time
	Messages, Bytes          uint64
	End                      StreamEnd
	Stalled, UnexpectedBreak bool
}

// StreamObserver receives streaming measurements without buffering a stream's messages or gaps.
// Callbacks can arrive concurrently for different RPCs; tick identifies their measurement phase.
type StreamObserver interface {
	StreamOpened(row string, tick, at time.Time)
	StreamGap(row string, tick time.Time, gap time.Duration)
	StreamClosed(row string, tick, at time.Time)
}

// StreamEventSource registers an observer before the run starts.
type StreamEventSource interface {
	SetStreamObserver(StreamObserver)
}

// ReportRow returns the row of this request, including the identity of a repeated standalone call.
func (r Request) ReportRow() string {
	if r.scenario != nil {
		return r.scenario.rowKey()
	}
	return r.Method
}

// StreamDrainer is notified when scheduling ends without a hard abort. A subsequent
// forced cancellation concerns a stream that did not finish in the drain window.
type StreamDrainer interface{ BeginStreamDrain() }
