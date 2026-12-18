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
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

const frameGoaway = 0x7

// goawayPayload is a GOAWAY's last stream id and NO_ERROR: RFC 9113 §6.8.
func goawayPayload() []byte { return make([]byte, 8) }

// chunkConn returns its chunks one per Read, then io.EOF.
type chunkConn struct {
	net.Conn

	chunks [][]byte
}

func (c *chunkConn) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}

	n := copy(p, c.chunks[0])
	c.chunks[0] = c.chunks[0][n:]

	if len(c.chunks[0]) == 0 {
		c.chunks = c.chunks[1:]
	}

	return n, nil
}

// cut splits b into reads of at most size bytes.
func cut(b []byte, size int) [][]byte {
	var out [][]byte

	for len(b) > 0 {
		n := min(size, len(b))
		out = append(out, b[:n])
		b = b[n:]
	}

	return out
}

// Ground: boundary — the reads that cut a frame depend on the network and TLS record sizes; an
// end-to-end test cannot make a read stop at a given byte. The GOAWAY is found whichever way the
// reads cut the header and the DATA body before it, and bytes inside a body that look like a GOAWAY
// header are not one. Mutations "the payload is not skipped" and "the header is not kept between
// reads" turn it red.
func TestGoawayScan_FindsTheFirstGoawayHoweverTheReadsCutIt(t *testing.T) {
	// A body whose bytes are a GOAWAY frame header followed by its payload.
	lookalike := append(frame(frameGoaway, goawayPayload()), make([]byte, 100)...)

	head := append(frame(frameSettings, nil), frame(0x1, make([]byte, 40))...)
	head = append(head, frame(frameData, make([]byte, 5000))...)
	head = append(head, frame(frameData, lookalike)...)

	tests := []struct {
		name   string
		stream []byte
		want   bool
	}{
		{"goaway after a long body", append(append([]byte{}, head...), frame(frameGoaway, goawayPayload())...), true},
		{"goaway is the first frame", frame(frameGoaway, goawayPayload()), true},
		{"no goaway, a lookalike inside a body", head, false},
		{"goaway header only, payload still to come", append(append([]byte{}, head...), frame(frameGoaway, goawayPayload())[:frameHeaderLen]...), true},
		{"goaway header cut short", append(append([]byte{}, head...), frame(frameGoaway, goawayPayload())[:frameHeaderLen-1]...), false},
	}

	for _, tt := range tests {
		for _, size := range []int{1, 2, 5, 9, 10, 100, 4096, 1 << 20} {
			t.Run(fmt.Sprintf("%s, reads of %d", tt.name, size), func(t *testing.T) {
				var s goawayScan

				got := false

				for _, chunk := range cut(tt.stream, size) {
					if s.feed(chunk) {
						got = true

						break
					}
				}

				if got != tt.want {
					t.Errorf("found = %v, want %v", got, tt.want)
				}
			})
		}
	}
}

// Ground: contract — what the wrapper does with the scan: a GOAWAY read with a stream open marks
// the transport drained, one read with none does not, and the first GOAWAY is the only one looked
// at (grpc-go sends a second after the ping ack, with the stream long gone). Mutations "the flag is
// set on every GOAWAY" and "the scan goes on after the first" turn it red.
func TestSettingsConn_AGoawayMarksTheTransportDrainedOnlyWithAStreamOpen(t *testing.T) {
	goaway := frame(frameGoaway, goawayPayload())
	data := frame(frameData, make([]byte, 3000))
	hello := frame(frameSettings, nil)

	tests := []struct {
		name string
		// streams is how many are open when the first GOAWAY is read, later
		// how many when the second is.
		first, second int64
		drained       bool
	}{
		{"a stream open at the first goaway", 1, 0, true},
		{"none open at the first goaway", 0, 0, false},
		{"none at the first, one at the second: only the first is looked at", 0, 1, false},
	}

	for _, tt := range tests {
		for _, size := range []int{7, 4096} {
			t.Run(fmt.Sprintf("%s, reads of %d", tt.name, size), func(t *testing.T) {
				gauge := &streamGauge{limit: func() uint32 { return 100 }}
				conn := newSettingsConn(&chunkConn{}, &connTracker{}, &closeWatch{streams: gauge}, 0)
				buf := make([]byte, size)

				readAll := func(stream []byte) {
					conn.Conn.(*chunkConn).chunks = cut(stream, size)

					for {
						if _, err := conn.Read(buf); err != nil {
							// The end of the chunks closes nothing here: no watch.stats are read.
							return
						}
					}
				}

				for range tt.first {
					gauge.opened(time.Now())
				}

				readAll(append(append(append([]byte{}, hello...), data...), goaway...))

				for range tt.first {
					gauge.closed(time.Now())
				}

				for range tt.second {
					gauge.opened(time.Now())
				}

				readAll(goaway)

				if got := conn.drained.Load(); got != tt.drained {
					t.Errorf("drained = %v, want %v", got, tt.drained)
				}

				if conn.scanning {
					t.Errorf("still scanning after a GOAWAY")
				}
			})
		}
	}
}
