//go:build grpcjava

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

package grpcsender_test

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
)

// Ground: signal — an actual grpc-java transport rejects a message before
// the application reads it; a synthetic status cannot establish the code or
// text that a different transport puts on the wire.
func TestJavaMessageSizeLimits(t *testing.T) {
	cp := os.Getenv("LEETTEST_GRPC_JAVA_CLASSPATH")
	if cp == "" {
		t.Fatal("set LEETTEST_GRPC_JAVA_CLASSPATH to the grpc-java jars and their dependencies")
	}
	// Fail visibly if the fixture starts inheriting Java options from the host.
	t.Setenv("JAVA_TOOL_OPTIONS", "-Xinvalid-interop-test-option")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "java", "-cp", cp, "testdata/grpcjava/SizeLimitServer.java")
	// Do not inherit Java option variables, inject credentials through the
	// environment, or echo VM diagnostics (they can contain local paths).
	// Java and Netty can use this directory for transient files on each OS.
	tmp := t.TempDir()
	cmd.Env = []string{"TMPDIR=" + tmp, "TEMP=" + tmp, "TMP=" + tmp} // os/exec supplies SystemRoot on Windows
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal("could not start Java fixture; check the JDK on PATH")
	}
	defer func() {
		_ = in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("Java fixture: %v", err)
		}
	}()
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		t.Fatalf("Java fixture did not report a port: %v", lines.Err())
	}
	port, err := strconv.ParseUint(lines.Text(), 10, 16)
	if err != nil || port == 0 {
		t.Fatal("Java fixture reported an invalid port")
	}
	s := grpcsender.New(grpcsender.Options{Target: net.JoinHostPort("127.0.0.1", strconv.FormatUint(port, 10)), MaxResponseBytes: 64})
	defer func() { _ = s.Close() }()
	if err := s.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name        string
		requestSize int
		category    engine.Category
		code        codes.Code
		target      bool
	}{
		{"exact_request_and_reply_limits", 32, engine.CategorySuccess, codes.OK, true},
		{"target_refuses_request", 33, engine.CategoryClientFault, codes.ResourceExhausted, true},
		{"client_refuses_reply", 1, engine.CategoryBadResponse, codes.ResourceExhausted, false},
		{"target_has_no_capacity", 2, engine.CategoryOverload, codes.ResourceExhausted, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			result, err := s.Send(ctx, engine.Request{Method: "/interop.Size/Check", Payload: make([]byte, c.requestSize), Deadline: time.Now().Add(5 * time.Second)})
			if err != nil {
				t.Fatal(err)
			}
			if c.code == codes.OK && result.ResponseBytes != 64 {
				t.Errorf("control reply = %d bytes, want exactly 64", result.ResponseBytes)
			}
			if result.Category != c.category || result.Code != c.code.String() || result.CodeFromTarget != c.target {
				t.Errorf("category=%v code=%s fromTarget=%t err=%v; want category=%v code=%s fromTarget=%t", result.Category, result.Code, result.CodeFromTarget, result.Err, c.category, c.code, c.target)
			}
		})
	}
}
