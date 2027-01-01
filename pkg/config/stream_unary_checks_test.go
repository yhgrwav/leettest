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

package config_test

import (
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract - a unary expectation must never quietly become a no-op on a stream.
func TestUnaryExpectCannotBeCombinedWithStream(t *testing.T) {
	_, err := config.Parse([]byte(validYAML + "      stream: {max_duration: 1s}\n      expect: {id: ready}\n"))
	if err == nil || !strings.Contains(err.Error(), "expect") || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("combined expect + stream: %v", err)
	}
}
