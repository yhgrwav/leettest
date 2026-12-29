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
	"sync/atomic"
	"testing"
)

// replayConn serves the same bytes over and over, as a reader meets a stream of
// replies: its first frame is a SETTINGS, the rest repeats.
type replayConn struct {
	net.Conn

	data []byte
	pos  int
}

func (c *replayConn) Read(p []byte) (int, error) {
	if c.pos == len(c.data) {
		c.pos = 0
	}

	n := copy(p, c.data[c.pos:])
	c.pos += n

	return n, nil
}

// replies is the stream the benchmark reads: a SETTINGS, then many calls'
// replies, each HEADERS, DATA, trailing HEADERS, or one DATA of data bytes.
func replies(data int) []byte {
	const frameHeaders = 0x1

	out := frame(frameSettings, nil)

	for len(out) < 1<<20 {
		out = append(out, frame(frameHeaders, make([]byte, 40))...)
		out = append(out, frame(frameData, make([]byte, data))...)
		out = append(out, frame(frameHeaders, make([]byte, 20))...)
	}

	return out
}

// BenchmarkSettingsConnRead is what the wrapper adds to a read of the reply
// stream, 4 KiB at a time (grpc-go's reader asks for 32 KiB; smaller reads are
// the worse case per byte). "bare" is the same reads with no wrapper. No GOAWAY
// ever comes, so the wrapper keeps looking at every read.
func BenchmarkSettingsConnRead(b *testing.B) {
	for _, tc := range []struct {
		name string
		data int
	}{
		{"small replies", 20},
		{"1 KiB replies", 1 << 10},
		{"16 KiB replies", 16 << 10},
	} {
		src := replies(tc.data)
		buf := make([]byte, 4096)

		b.Run(tc.name+"/bare", func(b *testing.B) {
			conn := &replayConn{data: src}

			b.SetBytes(int64(len(buf)))
			b.ResetTimer()

			for range b.N {
				_, _ = conn.Read(buf)
			}
		})

		// "keepalive" is the wrapper with app.keepalive set: it also examines GOAWAY
		// payloads, so the scan never ends early on a graceful GOAWAY.
		for _, mode := range []struct {
			name string
			calm *atomic.Bool
		}{{"wrapped", nil}, {"wrapped keepalive", &atomic.Bool{}}} {
			b.Run(tc.name+"/"+mode.name, func(b *testing.B) {
				tracker := &connTracker{}
				conn := newSettingsConn(&replayConn{data: src}, tracker,
					&closeWatch{streams: &streamGauge{limit: tracker.limit}}, 0, mode.calm)

				b.SetBytes(int64(len(buf)))
				b.ResetTimer()

				for range b.N {
					_, _ = conn.Read(buf)
				}
			})
		}
	}
}
