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

// Command serverstream starts a small loopback-only server for the streaming example.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"time"

	health "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/yhgrwav/leettest/test/stand"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	lis, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:50072")
	if err != nil {
		return err
	}
	s := stand.StartWatchOn(lis, stand.WatchPlan{Messages: []stand.WatchMessage{
		{After: 20 * time.Millisecond, Status: health.HealthCheckResponse_SERVING},
		{After: 30 * time.Millisecond, Status: health.HealthCheckResponse_SERVING},
	}, EndDelay: 10 * time.Millisecond})
	defer s.Stop()

	fmt.Println("serving grpc.health.v1.Health/Watch on", lis.Addr(), "for at most one minute")
	<-ctx.Done()
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
