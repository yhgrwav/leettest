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
	"github.com/yhgrwav/leettest/pkg/metrics"
	"time"
)

type StreamLatency struct {
	Count                              int64
	Min, P50, P90, P95, P99, P999, Max metrics.Quantile
}
type StreamActivity struct {
	Max  int
	Mean *float64
}
type StreamCensored struct{ Count, MaxMessages, MaxDuration, Unfinished, TimedOut, CutOff int }
type StreamLimits struct {
	Timeout, MaxDuration, StallTimeout time.Duration
	MaxMessages                        uint64
}
type StreamCountDistribution struct {
	Count    int64
	Min, Max *uint64
	Mean     *float64
}
type StreamReport struct {
	FirstMessage, Duration, Gaps          StreamLatency
	MessagesReceived, BytesReceived       uint64
	MessagesPerStream                     StreamCountDistribution
	MessagesPerSecond                     *float64
	ActiveStreams                         StreamActivity
	UnexpectedBreaks, Stalled, Unfinished int
	Censored                              StreamCensored
	Limits                                StreamLimits
}
