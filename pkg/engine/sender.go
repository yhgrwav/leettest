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
	"context"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

type Category int

const (
	// CategoryUnknown is the zero value: a sender that forgot to set Category
	// gets counted as a failure instead of silently passing as a success.
	CategoryUnknown Category = iota
	CategorySuccess
	// CategoryClientFault means the request will fail the same way again; it
	// usually points at the run's config, not at the target.
	CategoryClientFault
	CategoryServerFault
	CategoryTimeout
	// CategoryOverload means an error status came back for lack of capacity,
	// not because of anything wrong with the request itself. The status may
	// come from a proxy in front of the target: nginx answers 14 when it has no
	// live upstream.
	CategoryOverload
	// CategoryUnreachable means the call never reached the target and no reply
	// was coming: the connection was refused, dropped, or never established.
	// It carries no latency to speak of вЂ” a refused connection comes back in
	// microseconds вЂ” so it is counted apart from the distribution rather than
	// recorded as a fast response.
	CategoryUnreachable
	// CategoryAborted means the run was aborted while the call was in flight.
	// It is no fault of the target: the call is known only to have lasted at
	// least until the abort, and is recorded as censored at that moment.
	CategoryAborted
	// CategoryCutOff means the request went out and no status came back: the
	// other end, the target or a proxy, reset the stream or dropped the
	// connection. It may have been processed. There is no status to time, so
	// it carries no latency, and it does not count as an answer.
	CategoryCutOff
	// CategoryClientError means the client stack refused to send: a request it
	// could not encode, a codec or interceptor that failed. Nothing reached the
	// target, and the same call will fail again.
	CategoryClientError
	// CategoryBadResponse means a reply reached the client and the client did
	// not accept it: over its size limit, a body it could not decompress, or, in
	// a scenario, a reply that lacks the value a later step reads (Call.Extract;
	// its code stays the target's OK).
	// The target answered, so the latency is real; the call is not a success.
	CategoryBadResponse
)

type Outcome struct {
	// SentAt is when the request was handed to the transport's send queue
	// (grpc-go's OutPayload), after the sender was granted transport quota; it
	// is not when the request reached the wire, and a stalled transport can
	// keep a request that has a SentAt from the target. Zero if the sender does
	// not track this; the worker pool then falls back to the moment Send was
	// called.
	SentAt time.Time
	// NotSent marks a timeout whose request never went out. The engine tells
	// whose fault it was by who ate more of the budget: the generator's lag
	// or the wait on the connection. False when the sender does not track this.
	NotSent bool
	// NotSentOn is what an unsent call was waiting for when its deadline came,
	// if the generator's lag was not the larger part of it.
	NotSentOn Blocker
	// StreamWait is how long a call that went out waited for a free stream on
	// a ready connection: part of its latency the target never saw.
	StreamWait time.Duration
	// ConnWait is how long the call waited for a ready connection: name
	// resolution and picking a transport, summed over its attempts. It does
	// not overlap StreamWait. For a call that went out it is the whole wait;
	// for one that did not it is a lower bound вЂ” the attempt the deadline cut
	// short never reported its wait. The gap between one attempt failing and
	// the next beginning is in neither.
	//
	// Each attempt counts from its own start, except the first after a wait
	// for the resolver, which counts from the moment the call was handed to
	// the transport. That first stretch then also holds whatever the caller's
	// own interceptors spent: an overstatement. Without a resolver wait the
	// stretch before the attempt starts is the transport's own work вЂ” 0.5 to
	// 2.2 ms measured under -race on two CPUs вЂ” and is not counted.
	ConnWait time.Duration
	DoneAt   time.Time
	// RawBytes and WireBytes are the request body of the last attempt before
	// and after compression, without the 5-byte frame; 0 when no attempt
	// handed one to the transport.
	RawBytes, WireBytes int
	// ResponseBytes is the length of the reply body as the client's codec got
	// it, after decompression; 0 when no body came, and when the client
	// refused the reply as larger than its limit.
	ResponseBytes int
	// ResponseWireBytes is the same reply body before decompression, without
	// the 5-byte frame: the pair of WireBytes. Equal to ResponseBytes when
	// the reply was not compressed. Filled for successful calls.
	ResponseWireBytes int
	Category          Category
	// Err is the error as reported by the transport, including any text from
	// the target. Nil for CategorySuccess, non-nil otherwise. pkg/engine
	// does not inspect or print it; that is left to the caller.
	Err error
	// Response is the raw, undecoded response body, filled in only when
	// Request.KeepResponse is set.
	Response []byte
	// Code is the transport's own name for the outcome, carried through so the
	// report can print the fact next to the category. Category is a judgement
	// and sometimes a guess вЂ” gRPC's UNAVAILABLE covers overload, a failed
	// dependency and a rolling deploy alike вЂ” while this is what actually came
	// back. A string rather than a transport type: the engine stays independent
	// of the protocol.
	Code string
	// CodeFromTarget is true when Code came back over the wire, from the target
	// or a proxy in front of it; false when the transport set it itself: nothing
	// answered, the stream was reset, our own deadline ran out. The last attempt
	// of a transparently retried call decides.
	CodeFromTarget bool
	// Heard is true when anything of the target's came back for this call:
	// headers, a body or a trailer, a reply the client then refused included.
	// It is what tells the target's silence from a call that got nothing. A
	// sender that does not track it leaves it false, and a category that is
	// a status from the target counts as heard anyway.
	Heard bool
	// Link is the index of the connection the call was assigned to: 0 for a
	// sender with one connection. A call the sender returned an error for,
	// after it had picked its connection, carries it too.
	Link int
	// Stream is populated only for a server-streaming attempt.
	Stream *StreamOutcome
}

// Sender delivers one call to the target and reports what happened to it.
//
// A returned error means the attempt was never measured: the sender itself
// is unusable and the run cannot continue. Outcome.Category != CategorySuccess
// with a nil error means the call happened and failed; that is data about the
// target, and the run goes on.
//
// ctx being canceled is not a sender failure: it is the engine stopping the
// run. If cancellation is why Send returns an error, that error must wrap
// ctx.Err() (via %w), so callers can tell it apart with errors.Is.
//
// Implementations must be safe for concurrent use, and must apply
// req.Deadline as given rather than recompute it from the current time.
type Sender interface {
	Send(ctx context.Context, req Request) (Outcome, error)
}

// Blocker is what a call that never went out was waiting for.
type Blocker int

const (
	// BlockedUnknown is the zero value: a sender that left NotSentOn unset.
	// It is a defect of the sender, so such a call is in NotSent but in none
	// of its causes, and their sum falls short of it.
	BlockedUnknown Blocker = iota
	// BlockedOnConnection is a connection the sender cannot prove was ready
	// the whole time: then the call is not blamed on streams.
	BlockedOnConnection
	// BlockedOnStream is a ready connection with every stream the target
	// allows already in use.
	BlockedOnStream
	// BlockedOnGenerator is a ready connection with streams to spare: what held
	// the call back was on the generator's side.
	BlockedOnGenerator
)

// Connections is what a sender knows about the connections it ran over.
type Connections struct {
	// Open is how many connections carried calls at once.
	Open int
	// Reconnects counts successful handshakes after the first.
	Reconnects int
	// LimitAnnounced says the target named a stream limit in the first
	// SETTINGS of the last handshake; without it the client has no limit of
	// its own.
	LimitAnnounced bool
	// FirstLimit and LastLimit are the limits announced at the first and the
	// last handshake; LimitChanges counts handshakes that announced a limit
	// different from the one before.
	FirstLimit   uint32
	LastLimit    uint32
	LimitChanges int

	// Resolved is the addresses the target stands for, in the order the
	// resolver gave them: all of them, so with more addresses than connections
	// some carried no call. An IP address or a target with a scheme stands for
	// itself. Nil with one connection.
	Resolved []string
	// Refreshed says a DNS refresh may move the connections during the run:
	// each row of Each is a slot over the addresses it held, so no claim is
	// made about an address.
	Refreshed bool
	// Each is one entry per connection; nil with one connection.
	Each []LinkReport
	// InFlightLimit is the most calls the target lets the run have in flight
	// and InFlightAnnounced says every connection's last handshake named a
	// limit: with one connection LastLimit and LimitAnnounced, with several
	// the sum of the connections' limits.
	InFlightLimit     int
	InFlightAnnounced bool
}

// LinkReport is what one connection of several went through.
type LinkReport struct {
	Address string
	// Calls counts the measured calls assigned to the connection, sent or not,
	// warmup left out: the connections add up to Report.Sent + Report.NotSent.
	//
	// Failed is the connection's sent calls that were not a success, aborted
	// ones apart (Report.Failed's rule), and its unsent calls that timed out
	// waiting for the connection itself (NotSentConnection). An unsent call
	// held back by the generator or by a full stream is not the connection's
	// failure: the first says nothing of it, the second is a limit the run hit.
	// So the connections add up to Report.Failed + Report.NotSentConnection.
	//
	// StreamWaited counts the sent calls over the stream-wait floor, as
	// Report.StreamWaited does, and the connections add up to it. P99 is the run's
	// percentile rule over the calls that have a latency.
	Calls        int
	Failed       int
	StreamWaited int
	P99          metrics.Quantile
	// NotSentStream counts the connection's calls that expired unsent waiting
	// for a stream, by the rule of Report.NotSentStream.
	NotSentStream int

	LimitAnnounced bool
	FirstLimit     uint32
	LastLimit      uint32
	LimitChanges   int
}

// LinkReporter is a Sender with several connections. The engine asks once,
// after the sender has connected: the addresses by connection index. Fewer
// than two turn the per-connection report off.
type LinkReporter interface {
	Links() []string
}

// ConnectionReporter is a Sender that can say what connections it used. The
// engine asks once, when the run is over; false means the sender saw nothing
// it can vouch for, and the report then says nothing about connections.
type ConnectionReporter interface {
	Connections() (Connections, bool)
}

// Name is the category's name in machine-readable output. The set is a
// contract: a rename breaks scripts that read it.
func (c Category) Name() string {
	switch c {
	case CategorySuccess:
		return "success"
	case CategoryClientFault:
		return "request_error"
	case CategoryOverload:
		return "overload"
	case CategoryServerFault:
		return "failure"
	case CategoryTimeout:
		return "timed_out"
	case CategoryCutOff:
		return "cut_off"
	case CategoryUnreachable:
		return "unreachable"
	case CategoryClientError:
		return "client_error"
	case CategoryBadResponse:
		return "bad_response"
	case CategoryAborted:
		return "aborted"
	default:
		return "unclassified"
	}
}

// String is Name for people: words instead of underscores.
func (c Category) String() string {
	return strings.ReplaceAll(c.Name(), "_", " ")
}
