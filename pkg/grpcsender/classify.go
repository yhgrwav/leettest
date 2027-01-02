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
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// sizeLimit is how grpc-go words a message over a size limit, on either side
// (v1.85.0): "grpc: received message larger than max (N vs. M)". Pinned by a
// test, so an upgrade that rewords it goes red instead of silently turning
// these calls back into overload.
const sizeLimit = "larger than max"

// javaSizeRefusal recognizes the exact size pair in grpc-java's inbound
// message-limit status. This reports what the target said: an application
// can send the same status and text as the transport.
func javaSizeRefusal(msg string) bool {
	const prefix = "gRPC message exceeds maximum size "
	// Both values are nonnegative Java ints (at most ten decimal digits).
	if len(msg) > len(prefix)+10+2+10 || !strings.HasPrefix(msg, prefix) {
		return false
	}
	limit, actual, ok := strings.Cut(msg[len(prefix):], ": ")
	if !ok {
		return false
	}
	parse := func(s string) (uint64, bool) {
		if s == "" || (len(s) > 1 && s[0] == '0') {
			return 0, false
		}
		n, err := strconv.ParseUint(s, 10, 31)
		return n, err == nil
	}
	l, ok := parse(limit)
	if !ok {
		return false
	}
	a, ok := parse(actual)
	return ok && a > l
}

// replyRefusals are how our grpc-go words a reply it received and would not
// accept, for its encoding or its shape (v1.85.0, rpc_util.go, stream.go, call.go). Only our
// client writes them, so they are ours whatever came over the wire: the
// target's trailer may well have said OK.
var replyRefusals = []string{
	"grpc: failed to decompress",
	"grpc: no decompressor available",
	"which is not allowed by AcceptCompressors",
	"message after decompression larger than max",
	// A unary reply that is not one message (stream.go:1305, call.go:73 and
	// stream.go:222). The same family on the server side (stream.go:1942,
	// :1981) is the target's and arrives as a status, so no shared prefix.
	"received no response message from non-server-streaming RPC",
	"expected <EOF> for non server-streaming RPCs, but received another message",
}

// refusedReply reports whether the client itself refused a reply that had
// arrived. answered says a status came over the wire: a size refusal with a
// status from the target is the target refusing our request instead.
func refusedReply(err error, answered bool) bool {
	msg := status.Convert(err).Message()
	// Our client words it INTERNAL (rpc_util.go:917); a target without gzip
	// sends the same words as UNIMPLEMENTED (server.go:1402): its refusal of
	// our request, not ours of its reply.
	if strings.Contains(msg, "grpc: Decompressor is not installed") && status.Code(err) == codes.Internal {
		return true
	}

	for _, r := range replyRefusals {
		if strings.Contains(msg, r) {
			return true
		}
	}

	return !answered && status.Code(err) == codes.ResourceExhausted && strings.Contains(msg, sizeLimit)
}

// streamRefused is how grpc-go v1.85.0 words a stream the target reset with
// REFUSED_STREAM (internal/transport/http2_client.go:1333, the same since
// v1.20.0). It has no type of its own: the transport marks the stream
// unprocessed internally and the caller gets this text under UNAVAILABLE.
// Pinned by a test against grpc-go itself.
const streamRefused = "stream terminated by RST_STREAM with error code: REFUSED_STREAM"

// refusedStream reports whether the target refused the call's last stream
// unprocessed (RFC 9113 §8.7): an answer from a live target, refusing work.
func refusedStream(err error) bool {
	return status.Code(err) == codes.Unavailable && strings.Contains(status.Convert(err).Message(), streamRefused)
}

// categorize maps a finished call onto the engine's categories. answered says
// whether a status came back over the wire: the same code means different
// things depending on who produced it. wentOut says whether the last attempt's
// request was written to the connection.
func categorize(err error, answered, wentOut bool) engine.Category {
	if err == nil {
		return engine.CategorySuccess
	}

	code := status.Code(err)

	// Checked before answered: a trailer saying OK can come with a code our
	// client set on the reply it refused.
	if refusedReply(err, answered) {
		return engine.CategoryBadResponse
	}

	// A request that does not fit will not fit at any rate: the request's
	// fault, not the load's. Unknown wording keeps the status-code fallback.
	if answered && code == codes.ResourceExhausted {
		msg := status.Convert(err).Message()
		if strings.Contains(msg, sizeLimit) || javaSizeRefusal(msg) {
			return engine.CategoryClientFault
		}
	}

	if !answered {
		// No status came back. A deadline is still a bound on the latency. A
		// request that went out reached the other end, which reset the stream or
		// dropped the connection: it may have been processed. One that did not
		// go out reached no one: no connection, or the client's own stack
		// refused to send it.
		switch {
		case code == codes.DeadlineExceeded:
			return engine.CategoryTimeout
		case refusedStream(err):
			// No status came back, but the target's refusal did: not
			// processed, so not cut off.
			return engine.CategoryOverload
		case wentOut:
			return engine.CategoryCutOff
		case code == codes.Unavailable:
			return engine.CategoryUnreachable
		default:
			return engine.CategoryClientError
		}
	}

	switch code {
	case codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.PermissionDenied,
		codes.Unauthenticated, codes.FailedPrecondition, codes.OutOfRange, codes.Unimplemented:
		return engine.CategoryClientFault
	case codes.ResourceExhausted, codes.Unavailable:
		// UNAVAILABLE is also a proxy with no live upstream: the category says
		// what the status says, not what the target is.
		return engine.CategoryOverload
	case codes.DeadlineExceeded:
		return engine.CategoryTimeout
	default:
		// Internal, Unknown, DataLoss, a server that cancelled on its own side,
		// and Aborted: a conflict between concurrent changes, which load makes
		// more frequent but which is not a lack of capacity.
		return engine.CategoryServerFault
	}
}
