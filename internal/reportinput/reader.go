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

// Package reportinput reads one saved JSON document without changing each
// command's established treatment of ambiguous input. File access and the
// fields a command consumes are the caller's responsibility.
package reportinput

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Profile identifies the compatibility contract of the caller.
type Profile string

const (
	Compare Profile = "compare"
	Summary Profile = "summary"
	HTML    Profile = "html"
)

var (
	errInvalid   = errors.New("the report is not valid JSON")
	errMalformed = errors.New("the file is not well-formed JSON")
)

// Decode reads the whole document. Compare preserves encoding/json errors;
// Summary sanitizes them. HTML rejects ambiguous keys and preserves numeric
// lexemes for its renderer (including integers past 2^53).
func Decode(raw []byte, p Profile, out any) error {
	switch p {
	case HTML:
		if err := CheckUnique(raw); err != nil {
			return err
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if err := d.Decode(out); err != nil {
			return errMalformed
		}
		return nil
	case Compare:
		return json.Unmarshal(raw, out)
	case Summary:
		first := bytes.TrimLeft(raw, " \t\r\n")
		if len(first) == 0 || first[0] != '{' {
			return errInvalid
		}
		if err := json.Unmarshal(raw, out); err == nil {
			return nil
		}
		// Preserve the summary's distinct trailing-data message, even if a
		// consumed field in the first object is mistyped. Never echo input.
		d := json.NewDecoder(bytes.NewReader(raw))
		var skip struct{}
		if err := d.Decode(&skip); err == nil && d.More() {
			return errors.New("trailing data after the report")
		}
		return errInvalid
	default:
		return errors.New("unknown report input profile")
	}
}

// CheckUnique is also the validation-only path for consumers that need
// strict keys without materializing another copy of the object.
func CheckUnique(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := walk(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one JSON document, or bytes after it")
	}
	return nil
}

func walk(d *json.Decoder, depth int) error {
	const maxDepth = 100
	tok, err := d.Token()
	if err != nil || depth > maxDepth {
		return errMalformed
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return errMalformed
			}
			if seen[name] {
				return errors.New("an object repeats a key")
			}
			seen[name] = true
		}
		if err := walk(d, depth+1); err != nil {
			return err
		}
	}
	if _, err := d.Token(); err != nil {
		return errMalformed
	}
	return nil
}
