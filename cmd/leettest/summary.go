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
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/report"
)

// runSummary is `leettest summary`: one saved JSON report becomes a Markdown
// summary on stdout. It reads the file only — no config, no network, no run.
// Exit codes: 0 the summary was written, whatever the report's outcome; 1 the
// file could not be read or is not a report this leettest summarizes, or the
// write failed. Diagnostics name neither the file nor its content.
func runSummary(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		if len(args) == 2 && args[0] == "-method-names" {
			return writeMarkdownSummary(args[1], stdout, report.RenderWithMethodNames)
		}
		return errors.New("summary: want one report file")
	}

	return writeMarkdownSummary(args[0], stdout, report.Render)
}

func writeMarkdownSummary(path string, stdout io.Writer, render func([]byte) ([]byte, error)) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return errors.New("summary: cannot read the report file")
	}

	raw, err = config.UTF8Text(raw, "")
	if err != nil {
		return fmt.Errorf("summary: %w", err)
	}

	out, err := render(raw)
	if err != nil {
		return fmt.Errorf("summary: %w", err)
	}

	if _, err := stdout.Write(out); err != nil {
		return errors.New("summary: writing the summary failed")
	}

	return nil
}
