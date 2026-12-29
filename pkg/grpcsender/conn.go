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
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/yhgrwav/leettest/pkg/engine"
)

const (
	frameHeaderLen = 9
	// maxSettingsLen bounds what the reader buffers: RFC 9113 §4.2 lets no
	// frame exceed 16384 bytes before the peer raises the limit, and nobody
	// has raised it before the first frame.
	maxSettingsLen = 16384

	typeSettings       = 0x4
	typeGoaway         = 0x7
	settingMaxStreams  = 0x3
	settingEntryLength = 6
)

// calmDebug is the exact debug data grpc-go's server writes with GOAWAY
// ENHANCE_YOUR_CALM when it refuses the client's ping policy (v1.86.0
// internal/transport/http2_server.go). The bytes are matched as they stream;
// nothing of the peer's debug data is kept or printed.
const calmDebug = "too_many_pings"

// enhanceYourCalm is HTTP/2 error code 0xb, ENHANCE_YOUR_CALM (RFC 9113 §7).
const enhanceYourCalm = 0xb

// calmPayloadLen is the whole payload of that GOAWAY: the last stream id, the
// error code and calmDebug. A frame of any other length is not the signal.
const calmPayloadLen = 8 + len(calmDebug)

// goawayScan finds the first GOAWAY in the bytes the target sent, however the
// reads cut them: it keeps the frame header it is part way through and skips
// each payload by its length, so a body is never read byte by byte.
//
// With evidence set (keepalive configured) it walks on until a GOAWAY carries
// both ENHANCE_YOUR_CALM and exactly calmDebug: the refusal may follow a
// graceful GOAWAY on the same transport. Only a payload of calmPayloadLen is
// examined, as it streams, and none of its bytes are kept.
type goawayScan struct {
	header [frameHeaderLen]byte
	have   int
	// skip is how much of the current frame's payload is still to come.
	skip int
	// evidence turns on the examination of GOAWAY payloads.
	evidence bool
	// found is set by the first GOAWAY header, rejected by a whole GOAWAY that
	// refused the ping policy.
	found, rejected bool
	// capture is set while the payload being skipped is examined; pay, code
	// and matched are how far it got.
	capture      bool
	pay, matched int
	code         uint32
}

// feed takes the next bytes and reports whether the first GOAWAY header was
// seen in them. It reports true once; it is not called after done.
func (s *goawayScan) feed(p []byte) bool {
	first := false

	for len(p) > 0 {
		if s.skip > 0 {
			n := min(s.skip, len(p))
			if s.capture {
				s.calmPayload(p[:n])
			}
			s.skip -= n
			p = p[n:]

			continue
		}

		// A header that lies whole in this read is looked at where it is: the
		// copy costs more than the rest of the walk of a small reply.
		header := p
		if s.have > 0 || len(p) < frameHeaderLen {
			n := copy(s.header[s.have:], p)
			s.have += n
			p = p[n:]

			if s.have < frameHeaderLen {
				return first
			}

			s.have = 0
			header = s.header[:]
		} else {
			p = p[frameHeaderLen:]
		}

		if header[3] != typeGoaway {
			s.skip = int(header[0])<<16 | int(header[1])<<8 | int(header[2])

			continue
		}

		first = first || !s.found
		s.found = true

		if !s.evidence {
			return first
		}

		s.skip = int(header[0])<<16 | int(header[1])<<8 | int(header[2])
		s.capture = s.skip == calmPayloadLen
		s.pay, s.matched, s.code = 0, 0, 0
	}

	return first
}

// calmPayload examines the next bytes of a GOAWAY of calmPayloadLen: bytes
// 0..3 are the last stream id, 4..7 the error code, the rest the debug data.
func (s *goawayScan) calmPayload(p []byte) {
	for _, b := range p {
		switch {
		case s.pay < 4:
		case s.pay < 8:
			s.code = s.code<<8 | uint32(b)
		case b == calmDebug[s.pay-8]:
			s.matched++
		}
		s.pay++
	}

	if s.pay == calmPayloadLen {
		s.capture = false
		s.rejected = s.code == enhanceYourCalm && s.matched == len(calmDebug)
	}
}

// done reports that the scan has nothing left to look for.
func (s *goawayScan) done() bool {
	if s.evidence {
		return s.rejected
	}

	return s.found
}

// settingsReader picks the stream limit out of the target's first HTTP/2
// frame, which RFC 9113 §3.4 requires to be SETTINGS.
type settingsReader struct {
	buf []byte
	// limit and announced are the result, valid once feed reports done.
	limit     uint32
	announced bool
}

// feed takes the next bytes the target sent, however the reads cut them, and
// reports whether the first frame is complete. Bytes past it are ignored.
func (r *settingsReader) feed(p []byte) (done bool) {
	r.buf = append(r.buf, p...)
	if len(r.buf) < frameHeaderLen {
		return false
	}

	length := int(r.buf[0])<<16 | int(r.buf[1])<<8 | int(r.buf[2])
	if r.buf[3] != typeSettings || length > maxSettingsLen {
		r.buf = nil

		return true
	}
	if len(r.buf) < frameHeaderLen+length {
		return false
	}

	payload := r.buf[frameHeaderLen : frameHeaderLen+length]
	for i := 0; i+settingEntryLength <= len(payload); i += settingEntryLength {
		if binary.BigEndian.Uint16(payload[i:]) == settingMaxStreams {
			r.limit, r.announced = binary.BigEndian.Uint32(payload[i+2:]), true
		}
	}
	r.buf = nil

	return true
}

// handshake is what one connection's first SETTINGS said.
type handshake struct {
	limit     uint32
	announced bool
}

// connTracker counts the handshakes the sender went through and what each
// announced.
type connTracker struct {
	mu         sync.Mutex
	handshakes int
	// heard counts handshakes whose first SETTINGS has been read.
	heard   int
	first   handshake
	last    handshake
	changes int
	// planned are the handshakes of a DNS refresh, which are no reconnects.
	planned int
}

func (c *connTracker) connected() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.handshakes++
}

// handshookSilently reports a handshake that passed with no SETTINGS read
// after it.
func (c *connTracker) handshookSilently() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.handshakes > 0 && c.heard == 0
}

// connectedPlanned is a handshake of a replacement connection that is not yet
// in use: counted where it happens, so a reconnect of the slot's live
// connection in the same moment is never mistaken for it.
func (c *connTracker) connectedPlanned() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.handshakes++
	c.planned++
}

func (c *connTracker) announced(h handshake) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.heard == 0 {
		c.first = h
	} else if h != c.last {
		c.changes++
	}
	c.last = h
	c.heard++
}

// trackerView is a copy of what a connTracker has counted.
type trackerView struct {
	handshakes, heard int
	planned           int
	first, last       handshake
	changes           int
}

func (c *connTracker) view() trackerView {
	c.mu.Lock()
	defer c.mu.Unlock()

	return trackerView{planned: c.planned, handshakes: c.handshakes, heard: c.heard, first: c.first, last: c.last, changes: c.changes}
}

func (c *connTracker) report() (engine.Connections, bool) {
	v := c.view()
	if v.heard == 0 {
		return engine.Connections{}, false
	}

	// grpc-go's default pick_first balancer keeps one connection per target.
	return engine.Connections{
		Open:              1,
		Reconnects:        v.handshakes - 1 - v.planned,
		LimitAnnounced:    v.last.announced,
		FirstLimit:        v.first.limit,
		LastLimit:         v.last.limit,
		LimitChanges:      v.changes,
		InFlightLimit:     int(v.last.limit),
		InFlightAnnounced: v.last.announced,
	}, true
}

// mergeLinks is what the connections of one sender say together: the counts
// added, and each connection's own limits in Each. The scalar limit fields stay
// zero: one connection's limit is not the run's, and an average is no one's.
// The in-flight bound is the sum of the limits, known only when every
// connection announced one. False when no handshake was read on any of them.
func mergeLinks(links []*link, resolved []string) (engine.Connections, bool) {
	c := engine.Connections{
		Open:              len(links),
		Resolved:          resolved,
		Each:              make([]engine.LinkReport, len(links)),
		InFlightAnnounced: true,
	}

	known := false

	for i, l := range links {
		v := l.tracker.view()
		known = known || v.heard > 0

		announced := v.heard > 0 && v.last.announced
		c.Each[i] = engine.LinkReport{
			Address:        l.address,
			LimitAnnounced: announced,
			FirstLimit:     v.first.limit,
			LastLimit:      v.last.limit,
			LimitChanges:   v.changes,
		}

		if v.handshakes > 0 {
			c.Reconnects += max(v.handshakes-1-v.planned, 0)
		}

		c.LimitChanges += v.changes

		if announced {
			c.InFlightLimit += int(v.last.limit)
		} else {
			c.InFlightAnnounced = false
		}
	}

	if !known {
		return engine.Connections{}, false
	}

	if !c.InFlightAnnounced {
		c.InFlightLimit = 0
	}

	c.LimitAnnounced = c.InFlightAnnounced

	return c, true
}

// link is one connection of the sender and what is tracked about it.
type link struct {
	// address is what the connection dials; set when there are several.
	address string
	// client is set before the link is used; a DNS refresh swaps it for a
	// ready replacement under Sender.mu, so Send reads it atomically.
	client atomic.Pointer[grpc.ClientConn]
	// dialled is the gate of the connection dialled last, gate of the one in
	// use; both nil without a DNS refresh.
	dialled, gate *callGate
	tracker       *connTracker
	ready         readyWindow
	// streams tells a wait for a stream from a delay on our side.
	streams *streamGauge
	// closes counts the closes of the connection's transports.
	closes *closeWatch
	// calmRejected is set when a transport of this connection read GOAWAY
	// ENHANCE_YOUR_CALM "too_many_pings": the peer refused our ping policy.
	// Shared by every transport of the connection, so a reconnect does not
	// lose it. Only written with keepalive configured.
	calmRejected *atomic.Bool
	// stopWatch ends the connection watcher; watched closes when it has.
	stopWatch context.CancelFunc
	watched   chan struct{}
}

func newLink(address string) *link {
	tracker := &connTracker{}
	streams := &streamGauge{limit: tracker.limit}

	return &link{
		address: address, tracker: tracker, streams: streams,
		closes: &closeWatch{streams: streams}, calmRejected: &atomic.Bool{},
	}
}

// settingsConn reads the target's first frame as it passes, and looks for its
// first GOAWAY until one comes. Only the transport's reader goroutine reads;
// the close may come from another.
type settingsConn struct {
	net.Conn

	reader  settingsReader
	done    bool
	tracker *connTracker
	// scan looks for the first GOAWAY, and with keepalive configured for the
	// ping-policy refusal; scanning is false once the scan is done.
	scan     goawayScan
	scanning bool
	// calmRejected is the connection's flag, set when this transport read the
	// ping-policy refusal; nil with keepalive omitted.
	calmRejected *atomic.Bool
	// watch and idle say what a close of this transport is counted as; counted
	// is set by whichever of the read error and our Close comes first.
	watch   *closeWatch
	idle    time.Duration
	counted atomic.Bool
	// gate is the connection's in a refreshing pool: a retired one's close is
	// planned and not counted.
	gate *callGate
	// heard is set once a byte came from the target: before it the connection
	// was never up, whatever closed it. drained is set when the first GOAWAY was
	// read with a stream open: the target told a connection with a call on it to
	// drain, and its close is with that call whichever ends first.
	heard   atomic.Bool
	drained atomic.Bool
}

// newSettingsConn wraps a transport. calmRejected non-nil turns on the bounded
// examination of GOAWAY payloads (keepalive configured); nil keeps the
// scan exactly as it was.
func newSettingsConn(conn net.Conn, tracker *connTracker, watch *closeWatch, idle time.Duration, calmRejected *atomic.Bool) *settingsConn {
	c := &settingsConn{
		Conn: conn, tracker: tracker, watch: watch, idle: idle, scanning: true,
		calmRejected: calmRejected,
	}
	c.scan.evidence = calmRejected != nil

	return c
}

func (c *settingsConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)

	if n > 0 {
		if !c.heard.Load() {
			c.heard.Store(true)
		}

		if !c.done && c.reader.feed(p[:n]) {
			c.done = true
			c.tracker.announced(handshake{limit: c.reader.limit, announced: c.reader.announced})
		}

		if c.scanning {
			if c.scan.feed(p[:n]) {
				if open, _ := c.watch.streams.idleState(); open > 0 {
					c.drained.Store(true)
				}
			}

			if c.scan.done() {
				c.scanning = false

				if c.calmRejected != nil && c.scan.rejected {
					c.calmRejected.Store(true)
				}
			}
		}
	}

	if err != nil {
		c.closed(false)
	}

	return n, err
}

// Close counts the close before it happens: a transport's streams end only
// after it, so the gauge still says what the connection was doing.
func (c *settingsConn) Close() error {
	c.closed(true)

	return c.Conn.Close()
}

// closed counts the transport's end, once: the first of a read error (the other
// side or the network ended it) and our own Close. A Close that follows a read
// error, or a read error that follows a Close, is the same connection.
func (c *settingsConn) closed(byClose bool) {
	if !c.counted.CompareAndSwap(false, true) {
		return
	}

	// Closed before the target said a byte: a refusal, a proxy in front of a dead
	// backend, our own connect timeout. Never idle; the run shows it as failed
	// calls.
	if !c.heard.Load() || c.gate != nil && c.gate.retired.Load() {
		return
	}

	c.watch.record(byClose, c.idle, c.drained.Load())
}

// closeWatch counts the closes of the transports of one connection, by what the
// connection was doing when each ended. It is per connection, not per
// transport: when a GOAWAY drains one transport under load a newer one of the
// same connection may already carry calls, and the close is counted as with a
// call on it. Under load there is no idleness to explain, so that is allowed.
type closeWatch struct {
	streams *streamGauge
	// ending is set before the run's own Close, which is no connection closing.
	ending atomic.Bool

	mu    sync.Mutex
	stats CloseStats
}

// record counts one close: with a call on it, or after the target's GOAWAY that
// found one on it (drained), busy; ours when we closed it with no call on it and
// it had been idle for the idle timeout, which is the only reason our own timer
// closes an idle connection; the other side's, with how long it had been idle,
// for any other close with no call on it.
func (w *closeWatch) record(byClose bool, idle time.Duration, drained bool) {
	if w.ending.Load() {
		return
	}

	open, since := w.streams.idleState()
	idleFor := max(time.Since(since), 0)

	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case open > 0 || drained:
		w.stats.Busy++
	case byClose && idle > 0 && idleFor >= idle:
		w.stats.IdleOurs++
	default:
		w.stats.IdlePeer++
		if w.stats.IdlePeer == 1 || idleFor < w.stats.PeerIdleMin {
			w.stats.PeerIdleMin = idleFor
		}
	}
}

func (w *closeWatch) read() CloseStats {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.stats
}

// trackingCreds wraps the transport credentials so every connection passes
// through settingsConn once it is secured: under TLS the frames are only
// readable after the handshake.
type trackingCreds struct {
	credentials.TransportCredentials

	tracker *connTracker
	// serverName replaces the authority the handshake checks the certificate
	// against and sends as SNI. grpc-go derives both from the authority alone
	// (v1.84.0 credentials/tls.go:121), while :authority is set apart from
	// the handshake, so it stays the target's address.
	serverName string
	// watch counts the closes of the transports; idle is Options.IdleTimeout,
	// what tells our own timer's close from a reply to the target's GOAWAY.
	watch *closeWatch
	idle  time.Duration
	// gate is set only in a refreshing pool.
	gate *callGate
	// calmRejected is the connection's ping-policy refusal flag; nil with
	// keepalive omitted, so no transport examines a GOAWAY's payload.
	calmRejected *atomic.Bool
}

func (c trackingCreds) ClientHandshake(ctx context.Context, authority string, raw net.Conn) (
	net.Conn, credentials.AuthInfo, error,
) {
	if c.serverName != "" {
		authority = c.serverName
	}

	conn, info, err := c.TransportCredentials.ClientHandshake(ctx, authority, raw)
	if err != nil {
		return conn, info, err
	}

	if c.gate != nil && c.gate.staging.Load() {
		c.tracker.connectedPlanned()
	} else {
		c.tracker.connected()
	}

	tracked := newSettingsConn(conn, c.tracker, c.watch, c.idle, c.calmRejected)
	tracked.gate = c.gate

	return tracked, info, nil
}

func (c trackingCreds) Clone() credentials.TransportCredentials {
	return trackingCreds{
		TransportCredentials: c.TransportCredentials.Clone(), tracker: c.tracker, serverName: c.serverName,
		watch: c.watch, idle: c.idle, gate: c.gate, calmRejected: c.calmRejected,
	}
}

// readyWindow remembers when the connection last became ready and last
// stopped being ready.
type readyWindow struct {
	mu      sync.Mutex
	enterAt time.Time
	leftAt  time.Time
}

func (w *readyWindow) entered(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.enterAt = at
}

func (w *readyWindow) left(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.leftAt = at
}

// throughout reports whether the connection was ready for the whole of a call
// begun at begun, as seen now: the last entry into READY no later than begun
// and no exit since. Anything else, a watcher running late included, is not
// proof.
func (w *readyWindow) throughout(begun time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return !w.enterAt.IsZero() && !w.enterAt.After(begun) && w.leftAt.Before(w.enterAt)
}

// Connections reports the connections the run went over. False when no
// handshake passed through the sender's own credentials, as with credentials
// of the caller's in DialOptions. See engine.ConnectionReporter.
func (s *Sender) Connections() (engine.Connections, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Under the lock: a DNS refresh changes the addresses and resolved.
	if links := s.links; len(links) > 1 {
		c, ok := mergeLinks(links, s.resolved)
		c.Refreshed = s.opts.DNSRefresh != nil

		return c, ok
	}

	return s.tracker.report()
}

// Links reports the address of each connection by index; nil with one. See
// engine.LinkReporter.
func (s *Sender) Links() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.links) < 2 {
		return nil
	}

	out := make([]string, len(s.links))
	for i, l := range s.links {
		out[i] = l.address
	}

	return out
}

// CloseStats counts the transports that closed during the run, by what the
// connection was doing when it closed.
type CloseStats struct {
	// PingRejected is what KeepaliveRejected reports.
	PingRejected bool
	// IdleOurs closed with no call on them, by our own idle timer.
	IdleOurs int
	// IdlePeer closed with no call on them, by the other side or the network, or
	// by our answer to its GOAWAY.
	IdlePeer int
	// Busy closed with a call on them.
	Busy int
	// PeerIdleMin is the shortest time a connection of IdlePeer had gone without
	// a call; zero when IdlePeer is zero.
	PeerIdleMin time.Duration
}

// Closes reports the connection closes counted so far; the run's own Close is
// not one. Zero with the caller's credentials in DialOptions: no transport
// passes through the sender's own.
func (s *Sender) Closes() CloseStats {
	s.mu.RLock()
	links := s.links
	s.mu.RUnlock()

	if len(links) < 2 {
		links = []*link{s.link}
	}

	total := CloseStats{PingRejected: s.KeepaliveRejected()}
	for _, l := range links {
		got := l.closes.read()
		total.IdleOurs += got.IdleOurs
		total.Busy += got.Busy
		if got.IdlePeer > 0 && (total.IdlePeer == 0 || got.PeerIdleMin < total.PeerIdleMin) {
			total.PeerIdleMin = got.PeerIdleMin
		}
		total.IdlePeer += got.IdlePeer
	}

	return total
}

// KeepaliveRejected reports whether a transport of any connection read GOAWAY
// ENHANCE_YOUR_CALM with the exact debug bytes "too_many_pings": the peer
// refused our keepalive ping policy. False with keepalive omitted and with the
// caller's credentials in DialOptions: no transport passes through the
// sender's own. The flag survives reconnects; it says what happened during the
// run, not what is happening now.
func (s *Sender) KeepaliveRejected() bool {
	s.mu.RLock()
	links := s.links
	s.mu.RUnlock()

	if len(links) < 2 {
		links = []*link{s.link}
	}

	for _, l := range links {
		if l.calmRejected.Load() {
			return true
		}
	}

	return false
}

// limit is the stream limit of the last handshake heard; MaxUint32, the
// client's own quota, when none was announced or none was heard.
func (c *connTracker) limit() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.heard == 0 || !c.last.announced {
		return math.MaxUint32
	}

	return c.last.limit
}

// streamGauge counts the streams open on the connection, headers out and call
// not over, and remembers when it last stopped being full: every stream the
// target allows open. A snapshot at the start of a wait is not enough: five
// calls may all see 99 of 100 open, and four of them then wait for quota.
type streamGauge struct {
	limit func() uint32

	mu       sync.Mutex
	open     int64
	full     bool
	leftFull time.Time
	// idleSince is when the last stream ended, or when Connect began if none
	// has been open; meaningful while open is 0.
	idleSince time.Time
}

func (g *streamGauge) opened(at time.Time) { g.change(1, at) }

func (g *streamGauge) closed(at time.Time) { g.change(-1, at) }

func (g *streamGauge) change(by int64, at time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.open += by
	full := g.open >= int64(g.limit())
	if g.full && !full {
		g.leftFull = at
	}
	g.full = full
	if g.open == 0 {
		g.idleSince = at
	}
}

// idleFrom starts the idle time at at, if no call is open.
func (g *streamGauge) idleFrom(at time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.open == 0 {
		g.idleSince = at
	}
}

// idleState is how many streams are open and since when the connection has had
// none.
func (g *streamGauge) idleState() (open int64, idleSince time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.open, g.idleSince
}

// fullSince reports whether the connection was full at some moment from
// since until now: it is full now, or it stopped being full no earlier.
func (g *streamGauge) fullSince(since time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.full || !g.leftFull.Before(since)
}

// OpenStreams is how many streams are open now, on all connections: headers
// out, call not over. Zero once every call has returned; anything else is a
// stream counted in and never out, which would read every later delay as a
// wait for a stream.
func (s *Sender) OpenStreams() int {
	s.mu.RLock()
	links := s.links
	s.mu.RUnlock()

	if len(links) < 2 {
		links = []*link{s.link}
	}

	open := 0

	for _, l := range links {
		l.streams.mu.Lock()
		open += int(l.streams.open)
		l.streams.mu.Unlock()
	}

	return open
}
