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
	"testing"
	"testing/synctest"
)

// Ground: concurrency — a reader must not observe zero in flight while
// release still owes the receive that gives the slot back.
func TestPoolReleaseGivesSlotBackBeforeCounterDrops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := NewWorkerPool(nil, 1)
		r := &poolRun{slots: make(chan struct{}, 1)}
		pool.inFlight.Add(1)

		// Hold the slot token outside the channel to stop release at its
		// receive. This is a controlled interleaving, not a real launch.
		done := make(chan struct{})
		go func() {
			pool.release(r, Request{})
			close(done)
		}()

		synctest.Wait()

		if got := pool.inFlightCount(); got != 1 {
			t.Errorf("before the slot's receive: in flight = %d, want 1", got)
		}
		r.slots <- struct{}{}
		<-done

		if got := pool.inFlightCount(); got != 0 {
			t.Errorf("after release: in flight = %d, want 0", got)
		}
		if len(r.slots) != 0 {
			t.Error("release did not return the slot")
		}
	})
}
