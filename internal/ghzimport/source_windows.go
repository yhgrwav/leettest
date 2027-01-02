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

//go:build windows

package ghzimport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Reject remote/mapped drives and reparse-point ancestors before opening
// the selected source. Referenced paths are still only handled lexically.
func checkSourcePath(path string) error {
	root := filepath.VolumeName(path) + string(filepath.Separator)
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	switch windows.GetDriveType(p) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK, windows.DRIVE_CDROM:
	default:
		return errors.New("source must be on a local drive")
	}
	relative, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil {
		return err
	}
	if relative != "." {
		current := root
		for component := range strings.SplitSeq(relative, string(filepath.Separator)) {
			current = filepath.Join(current, component)
			p, err := windows.UTF16PtrFromString(current)
			if err != nil {
				return err
			}
			attributes, err := windows.GetFileAttributes(p)
			if err != nil {
				return err
			}
			if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				return errors.New("source has a reparse-point ancestor")
			}
		}
	}
	return nil
}

func openRegular(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(handle)
		return nil, errors.New("source is a reparse point")
	}
	return os.NewFile(uintptr(handle), path), nil
}
