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
	"context"
	"io"

	"github.com/yhgrwav/leettest/internal/cli"
)

// runInspect is `leettest inspect`: read a schema, never call it. A press of
// Ctrl+C or a SIGTERM ends the lookup, as it ends init's questions.
func runInspect(ctx context.Context, stops, aborts <-chan struct{}, args []string, stdout, stderr io.Writer) error {
	askCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		select {
		case <-stops:
			cancel()
		case <-aborts:
			cancel()
		case <-done:
		}
	}()
	err := cli.RunInspect(askCtx, stdout, stderr, args)
	close(done)
	cancel()

	return err
}
