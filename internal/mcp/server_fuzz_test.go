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

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

// Ground: boundary — malformed tool-call parameters must produce an error,
// not invoke a tool. Valid JSON arguments reach a tool unchanged; omitted
// arguments mean an empty object. Only an in-memory fixture handler is used.
func FuzzToolCallParams(f *testing.F) {
	for _, seed := range []string{
		"", "not JSON", "null", "[]", "123", "{}",
		`{"name":"fixture"}`,
		`{"name":"fixture","arguments":null}`,
		`{"name":"fixture","arguments":{"value":9007199254740993}}`,
		`{"name":"unknown","arguments":{}}`,
		`{"name":"fixture","arguments":`,
		`{"name":"fixture","arguments":["中文",true]}`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1024 {
			t.Skip()
		}

		id := json.RawMessage("7")
		var called int
		var received json.RawMessage
		s := &Server{Tools: []Tool{{
			Name: "fixture",
			Handler: func(_ context.Context, args json.RawMessage) (string, error) {
				called++
				received = args
				return "ok", nil
			},
		}}}

		call := func(params []byte) response {
			t.Helper()
			called, received = 0, nil
			got := s.handle(t.Context(), request{ID: id, Method: "tools/call", Params: params})
			if !bytes.Equal(got.ID, id) {
				t.Fatal("response changed the request ID")
			}
			if got.Error != nil {
				if got.Error.Code != -32602 || got.Result != nil || called != 0 {
					t.Fatal("invalid parameters did not return only a parameter error")
				}
			} else if got.Result == nil || called != 1 || !json.Valid(received) {
				t.Fatal("successful response must call one tool with valid JSON")
			}
			return got
		}

		if got := call(raw); !json.Valid(raw) && got.Error == nil {
			t.Fatal("malformed JSON parameters were accepted")
		}

		// Every input also exercises successful parsing. Embed valid JSON
		// verbatim (including numbers), or encode arbitrary bytes as a
		// string, so the wrapper never changes the selected fixture name.
		args := bytes.TrimSpace(raw)
		if !json.Valid(raw) {
			var err error
			args, err = json.Marshal(raw)
			if err != nil {
				t.Fatal("could not encode fixture bytes")
			}
		}
		params := append([]byte(`{"name":"fixture","arguments":`), args...)
		params = append(params, '}')
		if got := call(params); got.Error != nil || !bytes.Equal(received, args) {
			t.Fatal("valid arguments were refused or changed")
		}

		if got := call([]byte(`{"name":"fixture"}`)); got.Error != nil || !bytes.Equal(received, []byte("{}")) {
			t.Fatal("omitted arguments did not become an empty object")
		}
	})
}
