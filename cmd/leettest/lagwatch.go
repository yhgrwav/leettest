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
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// lagSource is where the early warning reads the generator's window; tests
// replace it to script one.
var lagSource = func(eng *engine.Engine) cli.LagWindowSource { return eng }

// lagTickEvery is how often the warning looks at the window.
var lagTickEvery = time.Second

// startLagWatch looks at src every tick until ctx ends or stop is called, and
// hands deliver the warning line once, the first time the generator is behind.
// stop returns once the watch has. The notice that carries the line to the
// person is a lineNotice: in the live view while it is up, on stderr after it.
func startLagWatch(ctx context.Context, src cli.LagWindowSource, every time.Duration, deliver func(line string)) (stop func()) {
	watch := cli.NewLagWatch(src)

	return startTickWatch(ctx, every, func(now time.Time) bool {
		if line, ok := watch.Tick(now); ok {
			deliver(line)
		}

		return true
	})
}
