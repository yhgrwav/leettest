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

package stand_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"

	"github.com/yhgrwav/leettest/test/stand"
	replyv1 "github.com/yhgrwav/leettest/test/stand/proto/reply/v1"
)

// Ground: contract - distinguish an absent optional field from an explicitly empty one.
func TestReplyOracleReturnsTheExactMessage(t *testing.T) {
	s := stand.Start(nil)
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient(s.Target(), s.DialOption(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), ceiling)
	defer cancel()

	msgs := []*replyv1.Sample{
		{},
		{Label: proto.String("")},
		{Id: "row", Label: proto.String("one"), Tags: []string{"a", "b"}, State: replyv1.Sample_READY},
	}
	client := replyv1.NewReplyServiceClient(conn)
	for _, want := range msgs {
		got, err := client.Echo(ctx, want)
		if err != nil || !proto.Equal(got, want) {
			t.Fatalf("Echo(%v) = %v, %v", want, got, err)
		}
	}
	if got := len(s.Arrivals()); got != len(msgs) {
		t.Errorf("stand counted %d arrivals for %d calls", got, len(msgs))
	}
}
