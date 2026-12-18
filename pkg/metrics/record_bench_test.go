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
	"testing"
	"time"
)

// Ground: hot path — every answered call records its latency here, under the
// mutex. pitfalls.md quotes about 7ns for one writer and 10-11ns for eight on
// one core; these two benchmarks are the source of that number (the run is in
// docs/measurements.md). The parallel one puts eight writers on the mutex, so
// contention is in the number, not only the single-writer happy path.

func BenchmarkLatenciesRecord(b *testing.B) {
	l := NewLatencies()
	d := 1234567 * time.Nanosecond

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		l.Record(d)
	}
}

func BenchmarkLatenciesRecordParallel(b *testing.B) {
	l := NewLatencies()
	d := 1234567 * time.Nanosecond

	b.SetParallelism(8)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			l.Record(d)
		}
	})
}
