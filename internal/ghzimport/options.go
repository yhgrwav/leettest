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

// Package ghzimport translates an explicit, offline subset of ghz test plans.
package ghzimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxInput = 1 << 20
const maxDepth = 64
const maxNodes = 4096
const maxPathBudget = 4 * maxInput
const maxEncoded = 4 * maxInput

// A setting is recognized, but only the representable subset is accepted.
// Unknown strings supplied by callers never become diagnostic labels.
var supported = map[string]bool{
	"host": true, "call": true, "rps": true, "duration": true,
	"timeout": true, "insecure": true, "authority": true, "cacert": true,
	"cert": true, "key": true, "cname": true, "proto": true, "protoset": true,
	"import-paths": true, "data": true, "load-schedule": true,
	"concurrency-schedule": true, "duration-stop": true,
}

var unsupported = map[string]bool{
	"config": true, "skipTLS": true, "async": true, "concurrency": true,
	"total": true, "max-duration": true, "load-start": true, "load-step": true,
	"load-end": true, "load-step-duration": true, "load-max-duration": true,
	"concurrency-start": true, "concurrency-end": true, "concurrency-step": true,
	"concurrency-step-duration": true, "concurrency-max-duration": true,
	"data-file": true, "binary": true, "binary-file": true,
	"metadata": true, "metadata-file": true, "reflect-metadata": true,
	"stream-interval": true, "stream-call-duration": true, "stream-call-count": true,
	"stream-dynamic-messages": true, "output": true, "format": true,
	"skipFirst": true, "count-errors": true, "connections": true,
	"connect-timeout": true, "keepalive": true, "name": true, "tags": true,
	"cpus": true, "debug": true, "enable-compression": true, "lb-strategy": true,
	"max-recv-message-size": true, "max-send-message-size": true,
	"disable-template-functions": true, "disable-template-data": true,
	"help": true, "version": true,
}

var shortNames = map[string]string{
	"-i": "import-paths", "-r": "rps", "-t": "timeout", "-z": "duration",
	"-d": "data", "-c": "concurrency", "-n": "total", "-x": "max-duration",
	"-D": "data-file", "-b": "binary", "-B": "binary-file", "-m": "metadata",
	"-M": "metadata-file", "-o": "output", "-O": "format",
	"-e": "enable-compression", "-h": "help", "-v": "version",
}

func settingError(key, problem string) error {
	return fmt.Errorf("import-ghz: %s: %s", key, problem)
}

func verifySetting(key string) error {
	if supported[key] {
		return nil
	}
	if unsupported[key] {
		return settingError(key, "unsupported setting")
	}
	return errors.New("import-ghz: unknown setting")
}

func validateArgs(args []string) error {
	n := 0
	for _, arg := range args {
		// Count argument separators too, and avoid overflow when checking lengths.
		if len(arg) >= maxInput-n || !utf8.ValidString(arg) || strings.ContainsRune(arg, 0) {
			return errors.New("import-ghz: input exceeds 1 MiB or is not valid UTF-8 text")
		}
		n += len(arg) + 1
	}
	return nil
}

func parseArgs(args []string) (map[string]any, error) {
	out := make(map[string]any)
	if len(args) > 0 && args[0] == "ghz" {
		args = args[1:]
	}

	for len(args) != 0 {
		arg := args[0]
		args = args[1:]
		if !strings.HasPrefix(arg, "-") {
			if _, exists := out["host"]; exists {
				return nil, settingError("host", "extra positional argument")
			}
			out["host"] = arg
			continue
		}
		name, value, hasValue := strings.Cut(arg, "=")
		key := shortNames[name]
		negated := name == "--no-insecure"
		if negated {
			key = "insecure"
		} else if key == "" {
			key = strings.TrimPrefix(name, "--")
			if rest, ok := strings.CutPrefix(key, "no-"); ok && unsupported[rest] {
				return nil, settingError(rest, "unsupported setting")
			}
			if key == name || key == "host" {
				return nil, errors.New("import-ghz: unknown option")
			}
		}

		if err := verifySetting(key); err != nil {
			return nil, err
		}
		if _, exists := out[key]; exists {
			return nil, settingError(key, "duplicate setting")
		}
		if key == "insecure" {
			if negated && hasValue {
				return nil, settingError(key, "invalid boolean")
			}
			if !hasValue {
				out[key] = !negated
			} else {
				switch value {
				case "true":
					out[key] = true
				case "false":
					out[key] = false
				default:
					return nil, settingError(key, "invalid boolean")
				}
			}
			continue
		}
		if !hasValue {
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return nil, settingError(key, "missing value")
			}
			value, args = args[0], args[1:]
		}

		switch key {
		case "rps":
			out[key] = json.Number(value)
		case "import-paths":
			value = strings.TrimSpace(value)
			if strings.Count(value, ",") >= maxNodes {
				return nil, settingError(key, "path count exceeds structural budget")
			}
			paths := strings.Split(value, ",")
			items := make([]any, len(paths))
			for i, path := range paths {
				items[i] = path
			}
			out[key] = items
		case "data":
			body, err := decodeObject([]byte(value), false)
			if err != nil {
				return nil, err
			}
			out[key] = body
		default:
			out[key] = value
		}
	}
	return out, nil
}

// decodeObject rejects duplicate keys, trailing values and excessively nested
// JSON before any YAML code runs. It keeps numeric lexemes, not float64s.
func decodeObject(raw []byte, configFile bool) (map[string]any, error) {
	label := "data"
	if configFile {
		label = "config"
	}
	if !utf8.Valid(raw) || !validUnicodeEscapes(raw) {
		return nil, settingError(label, "invalid UTF-8 or Unicode escape")
	}

	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	remaining := maxNodes
	value, err := readValue(d, 1, label, configFile, &remaining)
	if err != nil {
		return nil, err
	}
	if _, trailing := d.Token(); !errors.Is(trailing, io.EOF) {
		return nil, settingError(label, "trailing JSON")
	}
	out, ok := value.(map[string]any)
	if !ok {
		return nil, settingError(label, "requires one JSON object")
	}
	return out, nil
}

func readValue(d *json.Decoder, depth int, label string, top bool, remaining *int) (any, error) {
	if *remaining <= 0 {
		return nil, settingError(label, "JSON structural budget exceeded")
	}
	*remaining--
	tok, err := d.Token()
	if err != nil {
		return nil, settingError(label, "invalid JSON")
	}
	if depth > maxDepth && (tok == json.Delim('{') || tok == json.Delim('[')) {
		return nil, settingError(label, "JSON nesting exceeds 64")
	}
	switch tok {
	case json.Delim('{'):
		return readObject(d, depth, label, top, remaining)
	case json.Delim('['):
		var out []any
		for d.More() {
			v, err := readValue(d, depth+1, label, false, remaining)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		if _, err := d.Token(); err != nil {
			return nil, settingError(label, "invalid JSON array")
		}
		if out == nil {
			out = []any{}
		}
		return out, nil
	default:
		if _, delim := tok.(json.Delim); delim {
			return nil, settingError(label, "invalid JSON")
		}
		return tok, nil
	}
}

func readObject(d *json.Decoder, depth int, label string, top bool, remaining *int) (map[string]any, error) {
	out := make(map[string]any)
	for d.More() {
		if *remaining <= 0 {
			return nil, settingError(label, "JSON structural budget exceeded")
		}
		*remaining--
		tok, err := d.Token()
		key, ok := tok.(string)
		if err != nil || !ok {
			return nil, settingError(label, "invalid JSON object")
		}
		childLabel := label
		if top {
			if problem := verifySetting(key); problem != nil {
				return nil, problem
			}
			childLabel = key
		}
		if _, exists := out[key]; exists {
			return nil, settingError(childLabel, "duplicate JSON key")
		}
		v, err := readValue(d, depth+1, childLabel, false, remaining)
		if err != nil {
			return nil, err
		}
		out[key] = v
	}
	if _, err := d.Token(); err != nil {
		return nil, settingError(label, "invalid JSON object")
	}
	return out, nil
}

// encoding/json replaces an unmatched escaped UTF-16 surrogate with U+FFFD.
// Refuse it instead of silently changing the requested body.
func validUnicodeEscapes(raw []byte) bool {
	inString := false
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '"':
			inString = !inString
		case '\\':
			if !inString {
				continue
			}
			i++
			if i >= len(raw) {
				return false
			}
			if raw[i] != 'u' {
				continue
			}
			if i+4 >= len(raw) {
				return false
			}
			n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
			if err != nil {
				return false
			}
			i += 4
			switch {
			case n >= 0xD800 && n <= 0xDBFF:
				if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
					return false
				}
				low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
				if err != nil || low < 0xDC00 || low > 0xDFFF {
					return false
				}
				i += 6
			case n >= 0xDC00 && n <= 0xDFFF:
				return false
			}
		}
	}
	return true
}
