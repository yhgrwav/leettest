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
	"io/fs"
	"os"
	"sync/atomic"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// pendingHistogramsFile is the file reserved for -histograms-file and still
// empty, removed on a way out with no report, as the JSON file is.
var pendingHistogramsFile atomic.Pointer[string]

// reserveHistogramsFile creates the empty file before anything is sent: a
// path that exists or cannot be created ends the command with nothing sent.
func reserveHistogramsFile(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, jsonFileMode) //nolint:gosec // shared like the JSON report; umask narrows it
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("-histograms-file %s: exists; remove it or choose another path", path)
		}

		return fmt.Errorf("-histograms-file: %w", err)
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(path)

		return fmt.Errorf("-histograms-file %s: %w", path, err)
	}

	pendingHistogramsFile.Store(&path)

	return nil
}

func discardHistogramsFile() {
	if p := pendingHistogramsFile.Swap(nil); p != nil {
		_ = os.Remove(*p)
	}
}

// saveHistogramsFile writes the run's histograms into the reserved file and
// tells on stderr where they are and how to merge them.
func saveHistogramsFile(stderr io.Writer, path string, hs []metrics.Histogram) error {
	if path == "" {
		return nil
	}
	data, err := metrics.MarshalHistograms(hs)
	if err == nil {
		err = writeFileAtomic(path, data)
	}
	if err != nil {
		return fmt.Errorf("write the histograms to %s: %w", path, err)
	}
	pendingHistogramsFile.Store(nil)

	fmt.Fprintf(stderr, "histograms: %s, %d %s; merge runs with: go run github.com/yhgrwav/leettest/examples/histmerge@latest %s OTHER\n", // lang:en
		path, len(hs), plural(len(hs), "histogram", "histograms"), path)

	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
