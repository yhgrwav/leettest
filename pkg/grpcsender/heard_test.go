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
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// hanging reads the request, sends headers when told to, and then holds the
// call until the caller gives up.
func hanging(headers bool) grpc.ServerOption {
	return grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		var in []byte
		if err := stream.RecvMsg(&in); err != nil {
			return err
		}
		if headers {
			if err := stream.SendHeader(metadata.MD{}); err != nil {
				return err
			}
		}
		<-stream.Context().Done()

		return stream.Context().Err()
	})
}

func sendHanging(t *testing.T, headers bool) engine.Outcome {
	t.Helper()

	sender := connected(t, listen(t, &seeingTarget{}, grpc.ForceServerCodec(rawCodec{}), hanging(headers)))

	req := request(time.Now())
	req.Method = "/leettest.test.Hang/Get"
	req.Deadline = time.Now().Add(100 * time.Millisecond)

	out, err := sender.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if out.Category != engine.CategoryTimeout {
		t.Fatalf("category = %v, want a timeout: the stand holds the call (%v)", out.Category, out.Err)
	}

	return out
}

// Ground: contract — Outcome.Heard is public: headers are the target's own,
// so a call that timed out after them was heard.
func TestHeard_HeadersBeforeATimeoutAreHeard(t *testing.T) {
	if out := sendHanging(t, true); !out.Heard {
		t.Error("heard = false: the target sent its headers")
	}
}

// Ground: contract — a target that sent nothing is silent, even when grpc-go
// on its side answers DEADLINE_EXCEEDED once its copy of the deadline runs
// out: that trailer says the target did not answer.
func TestHeard_NothingBeforeATimeoutIsSilence(t *testing.T) {
	if out := sendHanging(t, false); out.Heard {
		t.Errorf("heard = true on a call the target never answered (%v, code from target %v)", out.Err, out.CodeFromTarget)
	}
}

// Ground: contract — a target whose dependency times out answers
// DEADLINE_EXCEEDED long before our deadline: that is the target's own
// answer, and it is alive. Only the status at the end of our budget is the
// target's copy of our deadline running out.
func TestHeard_AnEarlyDeadlineExceededFromTheTargetIsHeard(t *testing.T) {
	answer := grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		var in []byte
		if err := stream.RecvMsg(&in); err != nil {
			return err
		}
		<-time.After(50 * time.Millisecond)

		return status.Error(codes.DeadlineExceeded, "the dependency timed out")
	})
	sender := connected(t, listen(t, &seeingTarget{}, grpc.ForceServerCodec(rawCodec{}), answer))

	req := request(time.Now())
	req.Method = "/leettest.test.Dependency/Get"
	req.Deadline = time.Now().Add(time.Second)

	out, err := sender.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if out.Code != codes.DeadlineExceeded.String() || !out.CodeFromTarget {
		t.Fatalf("code %s from target %v: want the target's DEADLINE_EXCEEDED (%v)", out.Code, out.CodeFromTarget, out.Err)
	}
	if !out.Heard {
		t.Error("heard = false: the target answered 950ms before our deadline")
	}
}

// Ground: signal grpc-go v1.84.0 — the target's copy of our deadline runs
// out first and it answers trailers-only DEADLINE_EXCEEDED before our own
// timer fires, the order a loaded client sees. The trailers-only answer must
// not pass for headers: it says the target did not answer in time. The stand
// answers at once, off the wire as trailers-only, and the trailer is placed
// at 95% of the budget (see trailerNearOurDeadline).
func TestHeard_ATrailersOnlyDeadlineExceededAtTheEndIsNotHeard(t *testing.T) {
	answer := grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		var in []byte
		if err := stream.RecvMsg(&in); err != nil {
			return err
		}

		return status.Error(codes.DeadlineExceeded, "the copy of the caller's deadline ran out")
	})
	opts := listen(t, &seeingTarget{}, grpc.ForceServerCodec(rawCodec{}), answer)
	opts.DialOptions = append(opts.DialOptions, trailerNearOurDeadline())
	sender := connected(t, opts)

	req := request(time.Now())
	req.Method = "/leettest.test.Frozen/Get"
	req.Deadline = time.Now().Add(time.Second)

	out, err := sender.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if out.Code != codes.DeadlineExceeded.String() || !out.CodeFromTarget {
		t.Fatalf("code %s from target %v: want the target's trailer before our deadline (%v)", out.Code, out.CodeFromTarget, out.Err)
	}
	if out.Heard {
		t.Error("heard = true: a trailers-only DEADLINE_EXCEEDED at 95% of the budget is the target's copy of our deadline")
	}
}

// Ground: contract — a success is heard.
func TestHeard_ASuccessIsHeard(t *testing.T) {
	if out := sendTo(t, 16, 0); out.Category != engine.CategorySuccess || !out.Heard {
		t.Errorf("category %v, heard %v; want a heard success", out.Category, out.Heard)
	}
}
