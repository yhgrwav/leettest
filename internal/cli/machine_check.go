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

package cli

import (
	"fmt"
	"io"
	"runtime"
	"strconv"
)

type fileLimitKind uint8

const (
	fileLimitFinite fileLimitKind = iota + 1
	fileLimitUnlimited
)

// A zero kind means the current process's soft FD limit could not be read.
type fileLimit struct {
	kind fileLimitKind
	soft uint64
}

type machineInfo struct {
	cpus, procs int
	quota       *float64
	files       fileLimit
}

func readMachineInfo() machineInfo {
	return machineInfo{
		cpus: runtime.NumCPU(), procs: runtime.GOMAXPROCS(0),
		quota: HostCPUQuota(), files: readFileLimit(),
	}
}

// printMachineCheck tells local observations, never a verdict for the target
// or the requested rate. Configured connections are channels, not a count of
// actual sockets or other open files.
func printMachineCheck(w io.Writer, connections int, info machineInfo) {
	fmt.Fprintln(w, "machine check (local process):")
	fmt.Fprintf(w, "  visible logical CPUs at startup: %d\n  GOMAXPROCS: %d\n", info.cpus, info.procs)
	quota := "not detected"
	if info.quota != nil {
		quota = strconv.FormatFloat(*info.quota, 'g', -1, 64)
	}
	fmt.Fprintf(w, "  own cgroup CPU quota (cores): %s\n", quota)
	if info.cpus < 2 || info.procs < 2 || (info.quota != nil && *info.quota < 2) {
		fmt.Fprintln(w, "  warning: a detected CPU bound is below 2; consider lower load or a less constrained generator")
	}

	fmt.Fprintf(w, "  configured connections: %d\n", connections)
	switch info.files.kind {
	case fileLimitFinite:
		fmt.Fprintf(w, "  soft file descriptor limit: %d\n", info.files.soft)
		if connections > 0 && info.files.soft <= uint64(connections) {
			fmt.Fprintln(w, "  warning: soft file descriptor limit is at or below configured connections; no room for extra descriptors if each connection needs one; review the limit or reduce connections")
		}
	case fileLimitUnlimited:
		fmt.Fprintln(w, "  soft file descriptor limit: unlimited")
	default:
		fmt.Fprintln(w, "  soft file descriptor limit: unknown")
	}
	fmt.Fprintln(w, "  load capacity and network not measured; target not contacted")
}
