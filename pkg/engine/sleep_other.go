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

//go:build !linux

package engine

import (
	"context"
	"time"
)

// preciseSleep: no microsecond sleep here; the schedule keeps the Go timer.
// macOS (kqueue takes a nanosecond timeout) is not measured.
const preciseSleep = false

// sleepPrecisely busy-waits to until. Production never calls it here:
// preciseSleep is false, so exactScheduleFor is false and waitUntil does not
// reach it; only a test of the wait does.
func sleepPrecisely(ctx context.Context, until time.Time) error {
	return spinUntil(ctx, until)
}
