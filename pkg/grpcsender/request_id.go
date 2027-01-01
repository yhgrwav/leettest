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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	requestIDHeader = "x-request-id"
	requestIDBytes  = 16
)

// ErrRequestIDConflict is returned before connecting when configured metadata
// already has the header that RequestID generates. Values are never included.
var ErrRequestIDConflict = errors.New("x-request-id is reserved when request IDs are enabled")

// generatedRequestID is only called by interceptors installed by the opt-in.
// The real sender sets invokedAt before handing a workload request to gRPC;
// the callStats of transportCause's diagnostic probe deliberately leaves it
// zero. Merely checking callKey would incorrectly tag the probe.
func generatedRequestID(ctx context.Context) (string, error) {
	call, ok := ctx.Value(callKey{}).(*callStats)
	if !ok || call == nil || call.read().invokedAt.IsZero() {
		return "", nil
	}
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if _, exists := md[requestIDHeader]; exists {
			return "", status.Error(codes.InvalidArgument, ErrRequestIDConflict.Error())
		}
	}
	var raw [requestIDBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", status.Error(codes.Internal, "cannot generate request ID")
	}
	id := hex.EncodeToString(raw[:])
	if capture, ok := ctx.Value(requestIDRedactionKey{}).(*requestIDRedaction); ok {
		capture.add(id)
	}
	// The interceptor is called once per logical RPC, before grpc-go begins
	// attempts. A transparent retry keeps the same outgoing context.
	return id, nil
}

func attachRequestID(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
	invoke grpc.UnaryInvoker, opts ...grpc.CallOption,
) error {
	id, err := generatedRequestID(ctx)
	if err != nil {
		return err
	}
	if id != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, requestIDHeader, id)
	}
	return invoke(ctx, method, req, reply, cc, opts...)
}

type requestIDRedactionKey struct{}

type requestIDRedaction struct {
	mu  sync.RWMutex
	ids map[string]struct{}
}

// WithRequestIDRedaction is for explicit dry-run screens that decode and show
// target replies. The returned function finds half-open byte ranges [from,to)
// of IDs of calls in that context, including prior steps. Merge these ranges
// with secret spans on the original text before replacing anything.
// Measured runs never create a capture or retain generated IDs.
func WithRequestIDRedaction(ctx context.Context) (redactionCtx context.Context, find func(string) [][2]int) {
	c := &requestIDRedaction{ids: make(map[string]struct{})}
	return context.WithValue(ctx, requestIDRedactionKey{}, c), c.ranges
}

func (c *requestIDRedaction) add(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids[id] = struct{}{}
}

func (c *requestIDRedaction) ranges(text string) [][2]int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.ids) == 0 {
		return nil
	}
	const size = 2 * requestIDBytes
	// Fixed-width IDs allow one pass even when a dry run has many steps;
	// a map lookup also catches an ID embedded in a longer hex string.
	var matches [][2]int
	for i := 0; i+size <= len(text); i++ {
		if _, found := c.ids[text[i:i+size]]; found {
			matches = append(matches, [2]int{i, i + size})
		}
	}
	return matches
}
