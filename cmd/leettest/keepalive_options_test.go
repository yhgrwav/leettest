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

package main

import (
	"testing"
	"time"

	"google.golang.org/grpc/keepalive"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: wiring (keepalive) — the block reaches the sender's options as
// written, and a config without it adds nothing.
func TestSenderOptions_Keepalive(t *testing.T) {
	opts, _, err := senderOptions(&config.App{}, false)
	if err != nil || opts.Keepalive != nil {
		t.Fatalf("keepalive %v, error %v, want none", opts.Keepalive, err)
	}

	opts, _, err = senderOptions(&config.App{Keepalive: &config.ResolvedKeepalive{
		Time: 6 * time.Minute, Timeout: 7 * time.Second, PermitWithoutStream: true, ServerMinTime: time.Minute,
	}}, false)
	want := keepalive.ClientParameters{Time: 6 * time.Minute, Timeout: 7 * time.Second, PermitWithoutStream: true}
	if err != nil || opts.Keepalive == nil || *opts.Keepalive != want {
		t.Fatalf("keepalive %v, error %v, want %v", opts.Keepalive, err, want)
	}
}
