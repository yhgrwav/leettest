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

package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/test/stand"
)

func startStand(t *testing.T) *stand.Stand {
	t.Helper()
	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	target := stand.StartOn(lis, stand.Capacity(270, 20*time.Millisecond))
	t.Cleanup(target.Stop)

	return target
}

// Ground: contract — init against a real reflection server lists its methods and writes a
// config; "Just show me the command" runs nothing.
func TestInit_WritesAConfigFromReflection(t *testing.T) {
	target := startStand(t)
	path := filepath.Join(t.TempDir(), "leettest.yaml")
	var stdout, stderr bytes.Buffer

	// address, tls, method 1, goal, six default limits and rates, "show".
	script := target.Target() + "\n\n\n\n" + strings.Repeat("\n", 5) + "2\n"
	err := runInit(t.Context(), nil, nil, []string{"-o", path}, strings.NewReader(script), &stdout, &stderr)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, stdout.String())
	}
	if !strings.Contains(stdout.String(), "reflection is on") {
		t.Errorf("reflection was not used:\n%s", stdout.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("config not written: %v\n%s", err, stdout.String())
	}
	if strings.Contains(stdout.String(), "breaking point") {
		t.Error("show-the-command must not run the search")
	}
}

// Ground: contract — a service that cannot be reached is not a dead end.
func TestInit_UnreachableServiceFallsBackToTyping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leettest.yaml")
	var stdout, stderr bytes.Buffer

	script := "127.0.0.1:1\n\nx.Y/Z\n" + strings.Repeat("\n", 6) + "2\n"
	if err := runInit(t.Context(), nil, nil, []string{"-o", path}, strings.NewReader(script), &stdout, &stderr); err != nil {
		t.Fatalf("init: %v\n%s", err, stdout.String())
	}
	if !strings.Contains(stdout.String(), "Could not list methods") {
		t.Errorf("no explanation:\n%s", stdout.String())
	}
}

// Ground: contract — after a run started by init the report is the plain run's, opened by the
// sentence for the developers.
func TestInit_RunOpensWithTheSentence(t *testing.T) {
	if testing.Short() {
		t.Skip("a search of ~10s")
	}
	target := startStand(t)
	section := "  breakpoint:\n    from: 100\n    to: 125\n    settle: 500ms\n    hold: 2500ms\n"
	cfg := writeSearchOf(t, target.Target(), section, "500ms", checkMethod)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	var stdout, stderr bytes.Buffer
	if err := runAfterInit(t.Context(), nil, nil, cfg, &stdout, &stderr); err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	out := stdout.String()
	i, j := strings.Index(out, "Your service"), strings.Index(out, "breaking point:")
	if j < 0 {
		t.Fatalf("the plain report is missing:\n%s", out)
	}
	if i < 0 {
		t.Skipf("premise: a machine that keeps the schedule; no verdict, so no sentence:\n%s", out)
	}
	if i > j {
		t.Errorf("the sentence must come before the report:\n%s", out)
	}
}
