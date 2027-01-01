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

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type twoMessagesThenError struct {
	health.UnimplementedHealthServer
}

func (twoMessagesThenError) Watch(req *health.HealthCheckRequest, stream grpc.ServerStreamingServer[health.HealthCheckResponse]) error {
	md, _ := metadata.FromIncomingContext(stream.Context())
	if req.GetService() != "check-stream" || len(md.Get("x-test-case")) != 1 || md.Get("x-test-case")[0] != "two-replies" {
		return status.Error(codes.InvalidArgument, "unexpected test request")
	}
	for _, msg := range []*health.HealthCheckResponse{{}, {Status: health.HealthCheckResponse_SERVING}} {
		if err := stream.Send(msg); err != nil {
			return err
		}
	}
	return status.Error(codes.FailedPrecondition, "fixture end")
}

// Ground: contract - two accepted protobuf messages (including an empty one) cannot hide
// a later non-OK trailer. Exercise the real transport without a scheduler or a network listener.
func TestServerStreamExchangeWirePreservesBodiesAndFinalStatus(t *testing.T) {
	opts := listen(t, twoMessagesThenError{})
	opts.Metadata = map[string]string{"x-test-case": "two-replies"}
	base := connected(t, opts)
	const method = health.Health_Watch_FullMethodName
	row := engine.Call{Method: method, Stream: &engine.StreamOptions{MaxDuration: 2 * time.Second}}
	sender := base.WithServerStreams([]engine.Call{row})
	payload, err := proto.Marshal(&health.HealthCheckRequest{Service: "check-stream"})
	if err != nil {
		t.Fatal(err)
	}
	tick := time.Now()
	out, err := sender.Send(bounded(t), engine.Request{Method: method, Payload: payload, ScheduledAt: tick, Deadline: tick.Add(3 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := uint64(proto.Size(&health.HealthCheckResponse{Status: health.HealthCheckResponse_SERVING}))
	if out.Stream == nil || out.Stream.Messages != 2 || out.Stream.Bytes != wantBytes || out.Stream.End != engine.StreamError || out.Category != engine.CategoryClientFault || !out.CodeFromTarget || out.Code != codes.FailedPrecondition.String() || out.NotSent || !out.Heard || out.Stream.FirstAt.Before(tick) || out.DoneAt.Before(out.Stream.FirstAt) || len(out.Response) != 0 {
		t.Fatalf("outcome: %+v stream: %+v", out, out.Stream)
	}
}
