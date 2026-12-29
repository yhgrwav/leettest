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
	"net"
	"testing"
)

// Ground: boundary — grpc-go closes the raw connection under a transport that never got a byte
// (measured: the quiet-accept tests reach the wrapper as a read error), so the wrapper's own Close
// before the first byte cannot be driven end to end. A close of ours with nothing heard counts
// nowhere; with a byte heard, the same close counts as the other side's (no timeout is set). Mutation
// "the heard check is kept to the read-error path" turns the first case red.
func TestSettingsConn_ACloseBeforeAnyByteCountsNothing(t *testing.T) {
	for _, heard := range []bool{false, true} {
		name := "nothing heard"
		if heard {
			name = "a byte heard"
		}

		t.Run(name, func(t *testing.T) {
			client, server := net.Pipe()
			t.Cleanup(func() { _ = server.Close() })

			watch := &closeWatch{streams: &streamGauge{limit: func() uint32 { return 100 }}}
			conn := newSettingsConn(client, &connTracker{}, watch, 0, nil)

			if heard {
				go func() { _, _ = server.Write(frame(frameSettings, nil)) }()

				if _, err := conn.Read(make([]byte, 64)); err != nil {
					t.Fatalf("read: %v", err)
				}
			}

			if err := conn.Close(); err != nil {
				t.Fatalf("close: %v", err)
			}

			got := watch.read()

			if heard && got.IdlePeer != 1 {
				t.Errorf("closes %+v, want one counted: a byte came from the target", got)
			}

			if !heard && got != (CloseStats{}) {
				t.Errorf("closes %+v, want none: the target never spoke", got)
			}
		})
	}
}
