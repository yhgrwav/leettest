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

package descriptor

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

var readRoot atomic.Pointer[string]

// SetReadRoot makes every .proto file NewProtoResolver opens, entry files and
// imports alike, lie inside root once links are resolved; a file outside reads
// as missing. An empty root lifts the limit. It is process-wide and meant for
// a program that must not read beyond one folder, such as leettest mcp.
func SetReadRoot(root string) {
	if root == "" {
		readRoot.Store(nil)

		return
	}
	readRoot.Store(&root)
}

// sourceAccessor is the SourceResolver's Accessor under the read root, nil when
// there is none (protocompile then opens files itself).
func sourceAccessor() func(string) (io.ReadCloser, error) {
	root := readRoot.Load()
	if root == nil {
		return nil
	}

	return func(path string) (io.ReadCloser, error) {
		gone := &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}

		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, gone
		}
		rel, err := filepath.Rel(*root, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, gone
		}

		return os.Open(resolved)
	}
}
