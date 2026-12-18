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
	"testing"
	"time"
)

// BenchmarkSend is the allocation budget of the hot path. Moving the codec from
// the connection to the call must not raise allocs/op.
// Ground: hot path — allocations per call on the send path.
func BenchmarkSend(b *testing.B) {
	sender := dialTarget(b, &target{})
	req := request(time.Now())
	req.Payload = []byte{0x0a, 0x06, 'w', 'a', 'l', 'l', 'e', 't'}

	b.ReportAllocs()

	for b.Loop() {
		if _, err := sender.Send(b.Context(), req); err != nil {
			b.Fatal(err)
		}
	}
}
