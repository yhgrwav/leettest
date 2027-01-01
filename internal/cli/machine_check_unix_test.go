// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build linux || darwin

package cli

import (
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// Ground: signal — compare the reader with the process's independently queried
// soft limit (not a hard limit or the parent shell's pre-runtime snapshot).
func TestMachineCheck_NativeFileLimit(t *testing.T) {
	var want syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &want); err != nil {
		t.Skipf("soft file limit cannot be independently read: %v", err)
	}
	got := readFileLimit()
	if want.Cur == unix.RLIM_INFINITY {
		if got.kind != fileLimitUnlimited {
			t.Errorf("unlimited soft limit reported as %+v", got)
		}
	} else if got.kind != fileLimitFinite || got.soft != want.Cur {
		t.Errorf("got %+v, want finite current-process soft limit %d", got, want.Cur)
	}
}
