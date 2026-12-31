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
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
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
	// Required in every answer that may be cached (2026-07-28); the server's name moved to _meta.
	meta, _ := res(6)["_meta"].(map[string]any)
	if res(6)["ttlMs"] == nil || res(6)["cacheScope"] == nil || meta["io.modelcontextprotocol/serverInfo"] == nil {
		t.Errorf("server/discover lacks ttlMs, cacheScope or the server's name: %v", res(6))
	}
}

// The official TypeScript client refuses a ping answer with any field in it,
// and a client that hears nothing during a long run takes the server for dead.
func TestPingIsAnsweredEmptyWhileACallWorks(t *testing.T) {
	started := make(chan struct{}, 1)
	pr, pw := io.Pipe()
	or, ow := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- (&Server{Tools: blocking(started)}).Serve(t.Context(), pr, ow) }()

	_, _ = pw.Write([]byte(callWait))
	<-started
	_, _ = pw.Write([]byte(`{"jsonrpc":"2.0","id":10,"method":"ping"}` + "\n"))

	line := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(or)
		sc.Scan()
		line <- sc.Text()
		_, _ = io.Copy(io.Discard, or)
	}()
	select {
	case got := <-line:
		if got != `{"jsonrpc":"2.0","id":10,"result":{}}` {
			t.Errorf("ping: %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("no answer to a ping while a call works")
	}
	_ = pw.Close()
	_ = within(t, "end of input", done)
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

// blocking is a tool that works until its context is cancelled.
func blocking(started chan<- struct{}) []Tool {
	return []Tool{{
		Name: "wait", Schema: json.RawMessage(`{"type":"object"}`),
		Handler: func(ctx context.Context, _ json.RawMessage) (string, error) {
			started <- struct{}{}
			<-ctx.Done()

			return "stopped", nil
		},
	}}
}

const callWait = `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"wait"}}` + "\n"

func within(t *testing.T, what string, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: Serve did not return", what)

		return nil
	}
}

func TestEndOfInputStopsTheCall(t *testing.T) {
	started := make(chan struct{}, 1)
	pr, pw := io.Pipe()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- (&Server{Tools: blocking(started)}).Serve(t.Context(), pr, &out) }()

	_, _ = pw.Write([]byte(callWait))
	<-started
	_ = pw.Close()

	if err := within(t, "end of input", done); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "stopped") {
		t.Errorf("the answer of a stopped call is still written: %q", out.String())
	}
}

func TestCancelledNotificationStopsTheCallAndDropsItsAnswer(t *testing.T) {
	started := make(chan struct{}, 1)
	pr, pw := io.Pipe()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- (&Server{Tools: blocking(started)}).Serve(t.Context(), pr, &out) }()

	_, _ = pw.Write([]byte(callWait))
	<-started
	_, _ = pw.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":9}}` + "\n"))
	_, _ = pw.Write([]byte(`{"jsonrpc":"2.0","id":10,"method":"ping"}` + "\n"))
	_ = pw.Close()

	if err := within(t, "cancelled", done); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "stopped") || !strings.Contains(out.String(), `"id":10`) {
		t.Errorf("no answer for the cancelled call, an answer for the next one: %q", out.String())
	}
}

func TestContextDoneEndsServeWhileInputIsOpen(t *testing.T) {
	started := make(chan struct{}, 1)
	pr, pw := io.Pipe()
	defer pw.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- (&Server{Tools: blocking(started)}).Serve(ctx, pr, io.Discard) }()

	_, _ = pw.Write([]byte(callWait))
	<-started
	cancel()
	within(t, "context", done)

	// idle: nothing running, input open
	ctx2, cancel2 := context.WithCancel(t.Context())
	pr2, pw2 := io.Pipe()
	defer pw2.Close()
	done2 := make(chan error, 1)
	go func() { done2 <- (&Server{}).Serve(ctx2, pr2, io.Discard) }()
	cancel2()
	within(t, "idle context", done2)
}
