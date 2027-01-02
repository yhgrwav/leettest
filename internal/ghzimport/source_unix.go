// Copyright 2027 yhgrwav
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

package ghzimport

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Open through directory handles, never following symlinks in any component.
// The selected path is absolute and clean. Mounts are chosen by the OS: this
// does not certify physical storage locality.
func openRegular(path string) (*os.File, error) {
	const dirFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW
	dir, err := unix.Open("/", dirFlags, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dir) }()
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for _, component := range parts[:len(parts)-1] {
		next, problem := unix.Openat(dir, component, dirFlags, 0)
		if problem != nil {
			return nil, problem
		}
		_ = unix.Close(dir)
		dir = next
	}

	base := parts[len(parts)-1]
	// Do not open an already visible non-regular file. O_NONBLOCK and
	// O_NOFOLLOW limit races with a replacement between stat and open.
	var before unix.Stat_t
	if problem := unix.Fstatat(dir, base, &before, unix.AT_SYMLINK_NOFOLLOW); problem != nil {
		return nil, problem
	}
	if before.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, errors.New("source must be regular")
	}
	fd, err := unix.Openat(dir, base, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	var actual unix.Stat_t
	if problem := unix.Fstat(fd, &actual); problem != nil {
		_ = unix.Close(fd)
		return nil, problem
	}
	if actual.Mode&unix.S_IFMT != unix.S_IFREG || before.Dev != actual.Dev || before.Ino != actual.Ino {
		_ = unix.Close(fd)
		return nil, errors.New("source changed or is not regular")
	}
	return os.NewFile(uintptr(fd), path), nil
}
