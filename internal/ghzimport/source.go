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

package ghzimport

import (
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// localPath is lexical only: references to schema or TLS files must not be
// opened during conversion. Refuse URL, UNC, device and drive-relative paths.
func localPath(path, key string) (string, error) {
	if !safePath(path) {
		return "", settingError(key, "requires a local path")
	}
	abs, err := filepath.Abs(path)
	if err != nil || !safePath(abs) {
		return "", settingError(key, "cannot resolve local path")
	}
	return abs, nil
}

func safePath(path string) bool {
	s := strings.ReplaceAll(path, "\\", "/")
	if strings.TrimSpace(s) == "" || s == "-" || strings.HasPrefix(s, "//") ||
		strings.Contains(s, "://") || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return false
	}
	// Windows drive letters are the only colons allowed in path spellings.
	if len(s) >= 2 && s[1] == ':' {
		if runtime.GOOS != "windows" || len(s) < 3 || s[2] != '/' {
			return false
		}
		s = s[2:]
	}
	if strings.Contains(s, ":") {
		return false
	}
	if runtime.GOOS == "windows" {
		for part := range strings.SplitSeq(s, "/") {
			stem, _, _ := strings.Cut(strings.ToUpper(strings.TrimRight(part, " .")), ".")
			stem = strings.TrimRight(stem, " ")
			switch stem {
			case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
				return false
			}
			for _, prefix := range []string{"COM", "LPT"} {
				if suffix, ok := strings.CutPrefix(stem, prefix); ok && utf8.RuneCountInString(suffix) == 1 {
					r, _ := utf8.DecodeRuneInString(suffix)
					if strings.ContainsRune("123456789\u00b9\u00b2\u00b3", r) {
						return false
					}
				}
			}
		}
	}
	return true
}

func readConfig(path string) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(path), ".toml") {
		return nil, errors.New("import-ghz: TOML is unsupported; supply JSON or separate ghz arguments")
	}
	if path != strings.TrimSpace(path) {
		return nil, settingError("config", "ambiguous surrounding whitespace")
	}
	// A lexical clean would erase a symlink ancestor in "link/../file".
	// Refuse that ambiguous path instead of selecting a different file.
	for part := range strings.SplitSeq(strings.ReplaceAll(path, "\\", "/"), "/") {
		if part == ".." {
			return nil, settingError("config", "ambiguous parent path component")
		}
	}
	abs, err := localPath(path, "config")
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(abs), ".json") {
		return nil, settingError("config", "supply a local JSON file (not TOML)")
	}

	f, err := openRegular(abs)
	if err != nil {
		return nil, settingError("config", "cannot open regular JSON file")
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() {
		return nil, settingError("config", "file changed or is not regular")
	}
	if actual.Size() > maxInput {
		return nil, settingError("config", "file exceeds 1 MiB")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxInput+1))
	if err != nil || len(raw) > maxInput {
		return nil, settingError("config", "file unreadable or exceeds 1 MiB")
	}
	return raw, nil
}
