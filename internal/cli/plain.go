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

package cli

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mattn/go-isatty"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Interactive reports whether the live view can be drawn.
func Interactive() bool {
	return isatty.IsTerminal(os.Stderr.Fd()) || isatty.IsCygwinTerminal(os.Stderr.Fd())
}

// StdinInteractive reports whether stdin is a terminal a person types on,
// the Git Bash (cygwin) pty included.
func StdinInteractive() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
}

// RunPlain executes the run without the live view, printing progress lines
// instead. It is used when stderr is not a terminal.
func RunPlain(w io.Writer, target string, eng *engine.Engine, run func() error) error {
	fmt.Fprintf(w, "running against %s\n", target)

	done := make(chan error, 1)
	go func() {
		done <- run()
	}()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			fmt.Fprintln(w, plainLine(eng.Snapshot()))
		}
	}
}

// plainLine is one second of the plain live view. During the warmup Sent is
// zero by design, so the line shows the calls going out instead.
func plainLine(s engine.Snapshot) string {
	if s.Warmup > 0 && s.Elapsed < s.Warmup {
		return fmt.Sprintf("%s  warming up: %d sent  in-flight %d  not-sent %d",
			formatDuration(s.Elapsed), s.WarmupSent, s.InFlight, s.NotSent)
	}

	// Ground: contract — RPS is the average over the sending window since
	// start, not the last second's rate; the label says so.
	return fmt.Sprintf("%s  sent %d  avg rps %.0f  in-flight %d  failed %d  not-sent %d  p99 %s",
		formatDuration(s.Elapsed), s.Sent, s.RPS, s.InFlight, s.Failed, s.NotSent, formatQuantile(s.P99))
}
