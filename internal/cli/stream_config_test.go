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

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ground: contract - offline preflight validates stream limits and RPC shape without a target.
func TestCheckStreamOptions(t *testing.T) {
	dir := t.TempDir()
	const schema = `syntax="proto3"; package watch.v1; message Msg {} service Service {
 rpc Once(Msg) returns (Msg); rpc Watch(Msg) returns (stream Msg);
 rpc Send(stream Msg) returns (Msg); rpc Exchange(stream Msg) returns (stream Msg); }`
	if err := os.WriteFile(filepath.Join(dir, "watch.proto"), []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	const head = "app:\n  target: {ip: 127.0.0.1, port: 1}\n  proto: {files: [watch.proto]}\nload:\n  calls:\n    - method: watch.v1.Service/"
	const options = "\n      duration: 1s\n      rps: 1\n      timeout: 2s\n"
	for _, tc := range []struct{ name, method, line, bad string }{
		{"unary", "Once", "", ""},
		{"bounded server", "Watch", "stream: {max_duration: 1s}", ""},
		{"each limit", "Watch", "stream: {max_duration: 1999ms, max_messages: 1, stall_timeout: 85ms}", ""},
		{"unary refuses block", "Once", "stream: {max_duration: 1s}", "stream"},
		{"no block", "Watch", "", "stream"},
		{"no timing limit", "Watch", "stream: {max_messages: 1}", "max_duration"},
		{"timeout tie", "Watch", "stream: {max_duration: 2s}", "max_duration"},
		{"above timeout", "Watch", "stream: {max_duration: 2001ms}", "max_duration"},
		{"zero duration", "Watch", "stream: {max_duration: 0s}", "max_duration"},
		{"no duration", "Watch", "stream: {}", "max_duration"},
		{"null stream", "Once", "stream: null", "stream"},
		{"zero count", "Watch", "stream: {max_duration: 1s, max_messages: 0}", "max_messages"},
		{"negative count", "Watch", "stream: {max_duration: 1s, max_messages: -1}", "max_messages"},
		{"fractional count", "Watch", "stream: {max_duration: 1s, max_messages: 1.5}", "max_messages"},
		{"quoted count", "Watch", "stream: {max_duration: 1s, max_messages: '1'}", "max_messages"},
		{"null count", "Watch", "stream: {max_duration: 1s, max_messages: null}", "max_messages"},
		{"zero stall", "Watch", "stream: {max_duration: 1s, stall_timeout: 0s}", "stall_timeout"},
		{"negative stall", "Watch", "stream: {max_duration: 1s, stall_timeout: -1ns}", "stall_timeout"},
		{"null stall", "Watch", "stream: {max_duration: 1s, stall_timeout: null}", "stall_timeout"},
		{"typo", "Watch", "stream: {max_duration: 1s, max_messags: 1}", "max_messags"},
		{"client stream", "Send", "", "client-streaming"},
		{"duplex", "Exchange", "stream: {max_duration: 1s}", "bidirectional-streaming"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := head + tc.method + options
			if tc.line != "" {
				body += "      " + tc.line + "\n"
			}
			p := writeCheckConfig(t, dir, body)
			_, _, err := checkRun(t, "-c", p)
			if tc.bad == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.bad) {
				t.Fatalf("got %v, want refusal naming %q", err, tc.bad)
			}
		})
	}
}
