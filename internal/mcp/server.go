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
//
// Requests are answered one at a time, in order, but input is read all the
// while and a ping is answered at once: the end of input cancels the call in flight (the answer is still
// written), and a notifications/cancelled cancels the call it names and drops
// its answer. When ctx is done Serve returns after the call in flight has
// returned, so a run the call started has stopped by then.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type job struct {
		req    request
		pre    *response // an answer already made, such as a parse error
		ctx    context.Context
		cancel context.CancelFunc
	}

	var (
		mu        sync.Mutex
		writeMu   sync.Mutex
		pending   = map[string]*job{}
		jobs      = make(chan *job, 64)
		readErr   = make(chan error, 1)
		cancelled = map[*job]bool{}
	)

	write := func(r response) {
		r.JSONRPC = "2.0"
		b, err := json.Marshal(r)
		if err != nil {
			return
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = out.Write(append(b, '\n'))
	}

	go func() {
		defer close(jobs)
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 0, 64<<10), MaxMessage)
		for sc.Scan() {
			line := bytesTrim(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var req request
			if err := json.Unmarshal(line, &req); err != nil {
				pre := &response{ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}}
				select {
				case jobs <- &job{pre: pre, ctx: ctx, cancel: func() {}}:
					continue
				case <-ctx.Done():
					return
				}
			}
			if len(req.ID) == 0 || string(req.ID) == "null" {
				if req.Method == "notifications/cancelled" {
					var p struct {
						RequestID json.RawMessage `json:"requestId"`
					}
					_ = json.Unmarshal(req.Params, &p)
					mu.Lock()
					if j := pending[string(p.RequestID)]; j != nil {
						cancelled[j] = true
						j.cancel()
					}
					mu.Unlock()
				}

				continue
			}
			if req.Method == "ping" {
				// At once, also while a call works: a client that hears nothing
				// takes the server for dead. The result must have no fields.
				write(response{ID: req.ID, Result: struct{}{}})

				continue
			}
			jctx, jcancel := context.WithCancel(ctx)
			j := &job{req: req, ctx: jctx, cancel: jcancel}
			mu.Lock()
			pending[string(req.ID)] = j
			mu.Unlock()
			select {
			case jobs <- j:
			case <-ctx.Done():
				return
			}
		}
		readErr <- sc.Err()
		// The input ended: the person closed the tool. Stop what is running.
		mu.Lock()
		for _, j := range pending {
			j.cancel()
		}
		mu.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case j, ok := <-jobs:
			if !ok {
				select {
				case err := <-readErr:
					if errors.Is(err, bufio.ErrTooLong) {
						return errors.New("mcp: a message is longer than 1 MiB")
					}

					return err
				default:
					return nil
				}
			}
			if j.pre != nil {
				write(*j.pre)

				continue
			}
			resp := s.handle(j.ctx, j.req)
			mu.Lock()
			skip := cancelled[j]
			delete(pending, string(j.req.ID))
			delete(cancelled, j)
			mu.Unlock()
			j.cancel()
			if !skip {
				write(resp)
			}
		}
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
			"_meta": map[string]any{"io.modelcontextprotocol/serverInfo": s.info()},
			"ttlMs": 0, "cacheScope": "public",
		})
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
