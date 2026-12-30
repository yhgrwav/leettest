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
	"errors"
	"strings"
	"testing"
)

func serve(t *testing.T, tools []Tool, in string) []map[string]any {
	t.Helper()

	var out bytes.Buffer
	s := &Server{Name: "x", Version: "1", Tools: tools}
	if err := s.Serve(t.Context(), strings.NewReader(in), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	var got []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("stdout holds a line that is not JSON: %q", line)
		}
		got = append(got, m)
	}

	return got
}

func echoTool() []Tool {
	return []Tool{{
		Name: "echo", Description: "d", Schema: json.RawMessage(`{"type":"object"}`),
		Handler: func(_ context.Context, a json.RawMessage) (string, error) {
			if strings.Contains(string(a), "boom") {
				return "", errors.New("it broke")
			}

			return "ok " + string(a), nil
		},
	}}
}

func TestProtocol(t *testing.T) {
	got := serve(t, echoTool(), strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"a":1}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{"boom":1}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":7,"method":"server/discover"}`,
		`not json`,
	}, "\n")+"\n")

	if len(got) != 8 { // the notification gets no answer
		t.Fatalf("got %d answers, want 8: %v", len(got), got)
	}

	res := func(i int) map[string]any { r, _ := got[i]["result"].(map[string]any); return r }

	if res(0)["protocolVersion"] != "2025-11-25" {
		t.Errorf("initialize: %v", res(0))
	}
	if tools, _ := res(1)["tools"].([]any); len(tools) != 1 {
		t.Errorf("tools/list: %v", res(1))
	}
	if res(2)["isError"] != false || !strings.Contains(string(mustJSON(res(2)["content"])), `ok {\"a\":1}`) {
		t.Errorf("tools/call: %v", res(2))
	}
	if res(3)["isError"] != true || !strings.Contains(string(mustJSON(res(3)["content"])), "it broke") {
		t.Errorf("a tool error must come back as isError: %v", res(3))
	}
	for i, code := range map[int]float64{4: -32602, 5: -32601, 7: -32700} {
		e, _ := got[i]["error"].(map[string]any)
		if e == nil || e["code"] != code {
			t.Errorf("answer %d: error %v, want code %v", i, got[i]["error"], code)
		}
	}
	if res(6)["supportedVersions"] == nil || res(6)["resultType"] != "complete" {
		t.Errorf("server/discover: %v", res(6))
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestLongLineEndsServer(t *testing.T) {
	var out bytes.Buffer
	s := &Server{Name: "x", Version: "1"}
	err := s.Serve(t.Context(), strings.NewReader(strings.Repeat("a", MaxMessage+10)+"\n"), &out)
	if err == nil {
		t.Fatal("a line over the limit must end the server with an error")
	}
	if out.Len() != 0 {
		t.Errorf("stdout must stay empty, got %q", out.String())
	}
}
