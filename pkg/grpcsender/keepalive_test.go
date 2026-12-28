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
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/test/bufconn"
)

const codeCalm = uint32(http2.ErrCodeEnhanceYourCalm)

// calmGoaway is a whole GOAWAY frame: last stream id 0, the given error code
// and debug data. The code is taken from x/net, not from
// conn.go, so a wrong production constant cannot agree with the test.
func calmGoaway(code uint32, debug string) []byte {
	payload := make([]byte, 8+len(debug))
	binary.BigEndian.PutUint32(payload[4:8], code)
	copy(payload[8:], debug)

	return frame(frameGoaway, payload)
}

// feedScan feeds the stream to a scan with evidence capture on, in reads of
// size, and reports whether the first GOAWAY was found and whether it carried
// both ENHANCE_YOUR_CALM and the exact debug bytes.
func feedScan(stream []byte, size int) (found, rejected bool) {
	s := goawayScan{evidence: true}

	for _, chunk := range cut(stream, size) {
		if s.feed(chunk) {
			found = true
		}
	}

	return found, s.rejected
}

// Ground: boundary (spec AC6, AC7) — the warning needs BOTH the code and the
// exact debug bytes of one GOAWAY, however the reads cut the frame; a
// header alone cannot establish the reason. A different code, different debug
// data, a truncated payload, or a lookalike inside a DATA body is not the signal; a calm
// GOAWAY after a graceful one is. Mutations "code ignored", "debug
// compared as prefix", "only the first GOAWAY looked at" each turn rows red.
func TestGoawayScan_TheCalmEvidenceMatrix(t *testing.T) {
	hello := frame(frameSettings, nil)
	graceful := frame(frameGoaway, goawayPayload())

	tests := []struct {
		name     string
		stream   []byte
		found    bool
		rejected bool
	}{
		{"calm with the exact debug", calmGoaway(codeCalm, calmDebug), true, true},
		{"calm after settings and data", append(append([]byte{}, hello...), calmGoaway(codeCalm, calmDebug)...), true, true},
		{"NO_ERROR with the calm debug", calmGoaway(0, calmDebug), true, false},
		{"calm with no debug data", calmGoaway(codeCalm, ""), true, false},
		{"calm with different debug", calmGoaway(codeCalm, "too_many_pings_but_more"), true, false},
		{"calm with a prefix of the debug", calmGoaway(codeCalm, "too_many_ping"), true, false},
		{"calm with case changed", calmGoaway(codeCalm, "Too_Many_Pings"), true, false},
		{"SETTINGS_TIMEOUT with the calm debug", calmGoaway(uint32(http2.ErrCodeSettingsTimeout), calmDebug), true, false},
		{"another code with the calm debug", calmGoaway(1, calmDebug), true, false},
		{"ordinary drain", graceful, true, false},
		{"graceful first, calm second", append(append([]byte{}, graceful...), calmGoaway(codeCalm, calmDebug)...), true, true},
		{"calm twice", append(calmGoaway(codeCalm, calmDebug), calmGoaway(codeCalm, calmDebug)...), true, true},
		{"header only, payload never comes", calmGoaway(codeCalm, calmDebug)[:frameHeaderLen], true, false},
		{"payload cut mid-debug", calmGoaway(codeCalm, calmDebug)[:frameHeaderLen+8+5], true, false},
		{"lookalike inside a DATA body", frame(frameData, calmGoaway(codeCalm, calmDebug)), false, false},
		{"no goaway at all", append(append([]byte{}, hello...), frame(frameData, make([]byte, 300))...), false, false},
	}

	for _, tt := range tests {
		for _, size := range []int{1, 2, 5, 9, 13, 100, 4096, 1 << 20} {
			t.Run(fmt.Sprintf("%s, reads of %d", tt.name, size), func(t *testing.T) {
				found, rejected := feedScan(tt.stream, size)

				if found != tt.found || rejected != tt.rejected {
					t.Errorf("found = %v, rejected = %v; want %v, %v", found, rejected, tt.found, tt.rejected)
				}
			})
		}
	}
}

// Ground: hot path (spec AC1, evidence section) — with no keepalive configured
// the scan keeps its existing shape: the payload is skipped by length, nothing
// of it is examined, and a calm-looking GOAWAY raises no evidence. Mutation
// "capture regardless of the flag" turns it red.
func TestGoawayScan_DisabledCapturesNothing(t *testing.T) {
	var s goawayScan

	stream := calmGoaway(codeCalm, calmDebug)
	if !slices.ContainsFunc(cut(stream, 7), s.feed) {
		t.Fatal("the GOAWAY header was not found: the existing scan broke")
	}

	if s.rejected {
		t.Error("rejected = true with evidence off, want false")
	}
}

// Ground: boundary (spec evidence section) — the debug data is matched as it
// streams, bounded: a GOAWAY that claims a huge payload neither buffers it nor
// matches past the bound, and the scan still finishes without reading the body
// byte by byte into memory. The evidence flag stays false for an oversized
// debug even when it starts with the exact bytes.
func TestGoawayScan_OversizedDebugIsBounded(t *testing.T) {
	huge := make([]byte, 1<<20)
	copy(huge, calmDebug)
	payload := make([]byte, 8+len(huge))
	binary.BigEndian.PutUint32(payload[4:8], codeCalm)
	copy(payload[8:], huge)

	found, rejected := feedScan(frame(frameGoaway, payload), 4096)
	if !found {
		t.Fatal("the GOAWAY header was not found")
	}
	if rejected {
		t.Error("rejected = true for debug data over the bound, want false")
	}
}

// Ground: contract (spec AC6) — the wrapper carries the evidence to the
// sender's accessor only when keepalive is configured; with it off the same
// bytes leave the flag false, and the drained classification is untouched
// either way.
func TestSettingsConn_CalmRejectedOnlyWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%v", enabled), func(t *testing.T) {
			gauge := &streamGauge{limit: func() uint32 { return 100 }}

			var flag *atomic.Bool
			if enabled {
				flag = &atomic.Bool{}
			}
			conn := newSettingsConn(&chunkConn{}, &connTracker{}, &closeWatch{streams: gauge}, 0, flag)
			buf := make([]byte, 4096)

			stream := append(frame(frameSettings, nil), calmGoaway(codeCalm, calmDebug)...)
			conn.Conn.(*chunkConn).chunks = cut(stream, 13)

			for {
				if _, err := conn.Read(buf); err != nil {
					break
				}
			}

			got := flag != nil && flag.Load()
			if got != enabled {
				t.Errorf("calmRejected = %v, want %v", got, enabled)
			}
		})
	}
}

// pingWatchConn counts the HTTP/2 PING frames written through it: headers of
// type 0x6 as they pass whole in a Write, which is how grpc-go's transport
// writes them (one frame per Write of the control buffer).
type pingWatchConn struct {
	net.Conn

	mu    sync.Mutex
	pings int
}

func (c *pingWatchConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	for rest := p; len(rest) >= frameHeaderLen; {
		length := int(rest[0])<<16 | int(rest[1])<<8 | int(rest[2])
		if rest[3] == 0x6 {
			c.pings++
		}
		if frameHeaderLen+length > len(rest) {
			break
		}
		rest = rest[frameHeaderLen+length:]
	}
	c.mu.Unlock()

	return c.Conn.Write(p)
}

func (c *pingWatchConn) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.pings
}

// keepaliveDialer dials the backend and wraps the connection so its PING
// frames are counted.
func keepaliveDialer(b *backend, watch *pingWatchConn) grpc.DialOption {
	return grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
		conn, err := b.lis.DialContext(ctx)
		if err != nil {
			return nil, err
		}
		watch.Conn = conn

		return watch, nil
	})
}

// pingTime is the interval the ping tests configure: grpc-go raises anything
// shorter to its own floor of 10s (internal.KeepaliveMinPingTime), so a test
// asking for 1s would wait for a ping that cannot come before 10s. The config
// layer refuses times below that floor too; here it is the library's clamp
// that sets the pace.
const pingTime = 10 * time.Second

// pingWait bounds every wait for a ping or a refusal: two intervals plus room
// for the reconnect and the server's own ping-ack timer.
const pingWait = 2*pingTime + closesWait

// waitPings waits until the watched connection wrote at least one PING, or
// fails after pingWait.
func waitPings(t *testing.T, w *pingWatchConn) {
	t.Helper()

	deadline := time.Now().Add(pingWait)
	for w.count() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("no PING within %v with keepalive time %v and idle pings permitted", pingWait, pingTime)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Ground: contract (spec AC4, AC5) — Options.Keepalive reaches the load
// channel: with a 1s interval and idle pings permitted the transport pings a
// quiet connection; with the block omitted it sends none, and with permission
// false (the default) a connection with no call on it is not pinged either.
// Mutations "params passed always", "permit forced true" turn rows red.
func TestSender_KeepalivePingsOnlyWhenConfigured(t *testing.T) {
	for _, tc := range []struct {
		name string
		kp   *keepalive.ClientParameters
		ping bool
	}{
		{"omitted", nil, false},
		{"permit false, idle connection", &keepalive.ClientParameters{Time: pingTime, Timeout: 20 * time.Second}, false},
		{"configured with idle pings", &keepalive.ClientParameters{Time: pingTime, Timeout: 20 * time.Second, PermitWithoutStream: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBackend(t, "solo", slowTarget{})
			watch := &pingWatchConn{}

			opts := soloOptions(0)
			opts.Keepalive = tc.kp
			opts.DialOptions = append(opts.DialOptions, keepaliveDialer(b, watch))

			s := New(opts)
			t.Cleanup(func() { _ = s.Close() })

			if err := s.Connect(bounded(t)); err != nil {
				t.Fatalf("connect: %v", err)
			}

			if tc.ping {
				waitPings(t, watch)

				return
			}

			// Past one full interval: a ping that was going to go out would
			// have by now. No PING may go out.
			time.Sleep(pingTime + closesWait)
			if got := watch.count(); got != 0 {
				t.Errorf("%d PING frames with keepalive %s, want none", got, tc.name)
			}
		})
	}
}

// Ground: contract (spec AC7) — pings do not count as calls: with keepalive
// pinging an idle connection, the backend saw only the calls sent, the
// sender's stream gauge is back to zero, and the close classification of an
// ordinary drain is unchanged. Mutation "count pings as streams" turns it red.
func TestSender_PingsDoNotCountAsCalls(t *testing.T) {
	b := newBackend(t, "solo", slowTarget{})
	watch := &pingWatchConn{}

	opts := soloOptions(0)
	opts.Keepalive = &keepalive.ClientParameters{Time: pingTime, Timeout: 20 * time.Second, PermitWithoutStream: true}
	opts.DialOptions = append(opts.DialOptions, keepaliveDialer(b, watch))

	s := New(opts)
	t.Cleanup(func() { _ = s.Close() })

	if err := s.Connect(bounded(t)); err != nil {
		t.Fatalf("connect: %v", err)
	}

	sendOK(t, s)
	sendOK(t, s)

	waitPings(t, watch)
	// Let another interval pass while no call is open.
	time.Sleep(pingTime)

	if got := b.calls.Load(); got != 2 {
		t.Errorf("backend saw %d calls, want 2: pings are not calls", got)
	}
	if got := s.OpenStreams(); got != 0 {
		t.Errorf("OpenStreams = %d with no call open, want 0: a ping is not a stream", got)
	}
	if got := s.Closes(); counted(got) != 0 {
		t.Errorf("closes %+v on a healthy pinged connection, want none", got)
	}
}

// The rejection tests push the refusal from a raw HTTP/2 fake target rather
// than from a real server's ping enforcement: a real server needs minutes of
// pings in a controlled window, and the bytes it sends are these.

// goawayTarget is a bufconn listener speaking just enough HTTP/2 for grpc. It
// answers every call with grpc-status OK, and on the first connection only
// sends one GOAWAY right after the first answer: a GOAWAY ahead of any call
// takes the channel out of READY before Connect can see it.
type goawayTarget struct {
	lis      *bufconn.Listener
	goaway   func(fr *http2.Framer) error
	accepted atomic.Int64
}

func newGoawayTarget(t *testing.T, goaway func(fr *http2.Framer) error) *goawayTarget {
	t.Helper()

	gt := &goawayTarget{lis: bufconn.Listen(1024 * 1024), goaway: goaway}
	serveExited := make(chan struct{})
	t.Cleanup(func() {
		_ = gt.lis.Close()
		select {
		case <-serveExited:
		case <-time.After(closesWait):
			t.Error("goaway target serve loop did not exit")
		}
	})
	go func() {
		defer close(serveExited)
		for {
			conn, err := gt.lis.Accept()
			if err != nil {
				return
			}
			go gt.handle(conn, gt.accepted.Add(1) == 1)
		}
	}()

	return gt
}

func (gt *goawayTarget) handle(conn net.Conn, refuse bool) {
	defer func() { _ = conn.Close() }()

	preface := make([]byte, len(http2.ClientPreface))
	if _, err := io.ReadFull(conn, preface); err != nil {
		return
	}
	fr := http2.NewFramer(conn, conn)
	if err := fr.WriteSettings(); err != nil {
		return
	}
	for {
		f, err := fr.ReadFrame()
		if err != nil {
			return
		}
		switch f := f.(type) {
		case *http2.SettingsFrame:
			if f.IsAck() {
				continue
			}
			if err := fr.WriteSettingsAck(); err != nil {
				return
			}
		case *http2.PingFrame:
			if !f.IsAck() {
				if err := fr.WritePing(true, f.Data); err != nil {
					return
				}
			}
		case *http2.HeadersFrame:
			answerOK(fr, f.StreamID, 0)

			if refuse {
				refuse = false
				if err := gt.goaway(fr); err != nil {
					return
				}
			}
		}
	}
}

// goawaySender connects a sender to the fake; opts carry everything else.
func goawaySender(t *testing.T, gt *goawayTarget, opts Options) *Sender {
	t.Helper()

	opts.Target = "passthrough:///goawaynet"
	opts.DialOptions = append(slices.Clone(opts.DialOptions),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return gt.lis.DialContext(ctx)
		}),
	)

	s := New(opts)
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Connect(bounded(t)); err != nil {
		t.Fatalf("connect: %v", err)
	}

	return s
}

// waitRejected waits for KeepaliveRejected to rise.
func waitRejected(t *testing.T, s *Sender) {
	t.Helper()

	deadline := time.Now().Add(closesWait)
	for !s.KeepaliveRejected() {
		if time.Now().After(deadline) {
			t.Fatalf("KeepaliveRejected = false %v after GOAWAY(%s/%q)", closesWait,
				http2.ErrCodeEnhanceYourCalm, calmDebug)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// sendOnReplacement waits for the channel to leave the refused connection and
// then sends a call, which must be served by a new one.
func sendOnReplacement(t *testing.T, s *Sender, gt *goawayTarget) {
	t.Helper()

	deadline := time.Now().Add(closesWait)
	for gt.accepted.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("target saw %d connections %v after the GOAWAY, want 2", gt.accepted.Load(), closesWait)
		}
		sendOK(t, s)
		time.Sleep(10 * time.Millisecond)
	}
	sendOK(t, s)
}

// Ground: contract (spec AC6) — end to end: with keepalive configured, a
// GOAWAY carrying BOTH ENHANCE_YOUR_CALM and the exact too_many_pings debug
// raises KeepaliveRejected; the flag survives the reconnect the refusal
// forces; and the sender stays usable. Mutations "the flag lives on the
// transport only" or "a new transport clears the evidence" turn it red.
func TestSender_CalmGoawayRaisesTheRejection(t *testing.T) {
	gt := newGoawayTarget(t, func(fr *http2.Framer) error {
		return fr.WriteGoAway(math.MaxInt32, http2.ErrCodeEnhanceYourCalm, []byte(calmDebug))
	})
	s := goawaySender(t, gt, Options{
		Connections: 1,
		Keepalive:   &keepalive.ClientParameters{Time: pingTime, Timeout: 5 * time.Second},
	})

	sendOK(t, s)
	waitRejected(t, s)
	sendOnReplacement(t, s, gt)

	if !s.KeepaliveRejected() {
		t.Fatal("KeepaliveRejected reset across the reconnect")
	}
}

// Ground: guard (spec AC7) — an ordinary drain is never the signal: a GOAWAY
// without the calm code, even carrying the calm debug bytes verbatim, leaves
// KeepaliveRejected false. Mutation "the debug alone raises" turns it red.
func TestSender_GracefulDrainNeverRaises(t *testing.T) {
	gt := newGoawayTarget(t, func(fr *http2.Framer) error {
		return fr.WriteGoAway(math.MaxInt32, http2.ErrCodeNo, []byte(calmDebug))
	})
	s := goawaySender(t, gt, Options{
		Connections: 1,
		Keepalive:   &keepalive.ClientParameters{Time: pingTime, Timeout: 5 * time.Second},
	})

	sendOK(t, s)
	sendOnReplacement(t, s, gt)

	if s.KeepaliveRejected() {
		t.Fatal("KeepaliveRejected = true after a NO_ERROR GOAWAY, want false")
	}
}

// Ground: boundary (spec AC1) — with keepalive omitted the very same refusal
// raises nothing. Mutation "scan always on" turns it red.
func TestSender_NoKeepaliveNoRejection(t *testing.T) {
	gt := newGoawayTarget(t, func(fr *http2.Framer) error {
		return fr.WriteGoAway(math.MaxInt32, http2.ErrCodeEnhanceYourCalm, []byte(calmDebug))
	})
	s := goawaySender(t, gt, Options{Connections: 1})

	sendOK(t, s)
	sendOnReplacement(t, s, gt)

	if s.KeepaliveRejected() {
		t.Fatal("KeepaliveRejected = true with keepalive omitted")
	}
}
