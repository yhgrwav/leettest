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

// Package mcp is a Model Context Protocol server over stdio: newline-delimited
// JSON-RPC, a fixed list of tools, nothing else. It knows nothing of LeetTest.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

// MaxMessage is the longest line the server reads; a longer one ends it.
const MaxMessage = 1 << 20

// Versions are the protocol revisions the server answers to, newest first.
var Versions = []string{"2026-07-28", "2025-11-25", "2025-06-18"}

// Tool is one function the AI can call. Handler's text goes back as the
// answer; an error goes back as a tool error the AI can read.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the arguments, an object.
	Schema  json.RawMessage
	Handler func(ctx context.Context, args json.RawMessage) (string, error)
}

// Server answers requests one at a time, in the order they arrive: one run
// at a time is a rule of the tools, and a stdio client sends few requests.
type Server struct {
	Name, Version string
	Tools         []Tool
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads requests from in until it ends or ctx is done and writes the
// answers to out, one per line. Nothing else is ever written to out.
// A tool call runs while later lines wait; when in ends, a call in flight is
// cancelled so a run stops softly.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	lines := make(chan []byte)
	scanErr := make(chan error, 1)

	go func() {
		defer close(lines)
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 0, 64<<10), MaxMessage)
		for sc.Scan() {
			line := append([]byte(nil), sc.Bytes()...)
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
		scanErr <- sc.Err()
	}()

	var mu sync.Mutex
	write := func(r response) {
		r.JSONRPC = "2.0"
		b, err := json.Marshal(r)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = out.Write(append(b, '\n'))
	}

	for line := range lines {
		if len(bytesTrim(line)) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			write(response{ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue // a notification: no answer
		}
		write(s.handle(ctx, req))
	}

	select {
	case err := <-scanErr:
		if errors.Is(err, bufio.ErrTooLong) {
			return errors.New("mcp: a message is longer than 1 MiB")
		}
		return err
	default:
		return nil
	}
}

func bytesTrim(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r') {
		b = b[1:]
	}
	return b
}

func (s *Server) info() map[string]string {
	return map[string]string{"name": s.Name, "version": s.Version}
}

func (s *Server) handle(ctx context.Context, req request) response {
	ok := func(res map[string]any) response {
		res["resultType"] = "complete"
		return response{ID: req.ID, Result: res}
	}
	fail := func(code int, msg string) response {
		return response{ID: req.ID, Error: &rpcError{Code: code, Message: msg}}
	}

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := Versions[len(Versions)-1]
		for _, v := range Versions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		return ok(map[string]any{
			"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": s.info(),
		})
	case "server/discover":
		return ok(map[string]any{
			"supportedVersions": Versions, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": s.info(),
		})
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		list := make([]map[string]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Schema})
		}
		return ok(map[string]any{"tools": list, "ttlMs": 0, "cacheScope": "public"})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return fail(-32602, "bad params")
		}
		for _, t := range s.Tools {
			if t.Name != p.Name {
				continue
			}
			if len(p.Arguments) == 0 {
				p.Arguments = json.RawMessage("{}")
			}
			text, err := t.Handler(ctx, p.Arguments)
			isErr := err != nil
			if isErr {
				text = err.Error()
			}
			return ok(map[string]any{
				"content": []map[string]string{{"type": "text", "text": text}}, "isError": isErr,
			})
		}
		return fail(-32602, "unknown tool")
	}

	return fail(-32601, "method not found")
}
