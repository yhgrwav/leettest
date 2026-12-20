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
	"bytes"
	"io"
	"strings"
	"testing"
)

// Ground: boundary — no read can occur in CI unless scripting is requested.
func TestOnboardingRequiresScriptOffTerminal(t *testing.T) {
	reader, writer := io.Pipe()
	writer.CloseWithError(io.ErrUnexpectedEOF)
	defer reader.Close()
	var result bytes.Buffer
	if err := runOnboarding(nil, reader, &result, &result, false); err == nil || !strings.Contains(err.Error(), "-script") {
		t.Fatalf("unexpected result: %v", err)
	}
	if err := runOnboarding([]string{"-script"}, strings.NewReader("q\n"), &result, &result, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.String(), "Training data") {
		t.Fatalf("missing lesson: %s", result.String())
	}
}
