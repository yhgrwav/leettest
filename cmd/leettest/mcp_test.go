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
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const mcpTarget = "127.0.0.1:50051"

func mcpConfig(target, load string) string {
	host, port, _ := strings.Cut(target, ":")

	return fmt.Sprintf("app:\n  target: {ip: %s, port: %s}\n  tls: false\n%s", host, port, load)
}

const mcpPlainLoad = "load:\n  calls:\n    - method: grpc.health.v1.Health/Check\n      rps: 50\n      duration: 5s\n"

func mcpFolder(t *testing.T, files map[string]string) string {
	t.Helper()

	root, err := resolveDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func mcpLimited() mcpLimits {
	return mcpLimits{targets: []string{mcpTarget}, maxRPS: 100, maxDuration: 30 * time.Second}
}

func call(t *testing.T, tools *mcpTools, name, args string) (string, error) {
	t.Helper()

	for _, tool := range tools.list() {
		if tool.Name == name {
			return tool.Handler(t.Context(), json.RawMessage(args))
		}
	}
	t.Fatalf("no tool %s", name)

	return "", nil
}

func toolNames(tools *mcpTools) string {
	var names []string
	for _, tool := range tools.list() {
		names = append(names, tool.Name)
	}

	return strings.Join(names, ",")
}

func TestRunTestAbsentWithoutLimits(t *testing.T) {
	root := mcpFolder(t, nil)
	if got := toolNames(&mcpTools{root: root}); strings.Contains(got, "run_test") {
		t.Errorf("run_test must be absent without the three flags: %s", got)
	}
	if got := toolNames(&mcpTools{root: root, limits: mcpLimited()}); !strings.Contains(got, "run_test") {
		t.Errorf("run_test must be present with the flags: %s", got)
	}
}

func TestMCPFlagsGoTogether(t *testing.T) {
	for _, args := range [][]string{
		{"-allow-target", mcpTarget},
		{"-max-rps", "10"},
		{"-allow-target", mcpTarget, "-max-rps", "10"},
		{"-allow-target", "nohostport", "-max-rps", "10", "-max-duration", "5s"},
		{"-max-rps", "-1", "-max-duration", "5s", "-allow-target", mcpTarget},
		{"extra"},
	} {
		err := runMCP(t.Context(), nil, nil, append([]string{"-root", t.TempDir()}, args...), strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestMCPServerOverPipes(t *testing.T) {
	var out, errOut bytes.Buffer
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n"
	if err := runMCP(t.Context(), nil, nil, []string{"-root", t.TempDir()}, strings.NewReader(in), &out, &errOut); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("stdout must hold only the answer: %q", out.String())
	}
	if len(resp.Result.Tools) != 3 {
		t.Errorf("tools: %+v, want the three that send nothing", resp.Result.Tools)
	}
	if !strings.Contains(errOut.String(), "run_test is off") {
		t.Errorf("stderr should say run_test is off: %q", errOut.String())
	}
}

func TestConfineRefusesOutside(t *testing.T) {
	root := mcpFolder(t, map[string]string{"in/ok.txt": "x"})
	outside := mcpFolder(t, map[string]string{"secret.txt": "x"})

	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("no symlinks here")
	}

	for _, p := range []string{"../" + filepath.Base(outside) + "/secret.txt", filepath.Join(outside, "secret.txt"), "link/secret.txt", "in/../../x", ".."} {
		if _, err := confine(root, root, p); err == nil {
			t.Errorf("%q must be refused", p)
		}
	}
	if _, err := confine(root, root, "in/ok.txt"); err != nil {
		t.Errorf("a file inside: %v", err)
	}
	if _, err := confine(root, root, "in/../in/ok.txt"); err != nil {
		t.Errorf("a path that goes up and back down inside: %v", err)
	}
}

func TestReadToolsRefuseOutside(t *testing.T) {
	root := mcpFolder(t, nil)
	outside := mcpFolder(t, map[string]string{"r.json": "{}", "c.yaml": mcpConfig(mcpTarget, mcpPlainLoad)})
	tools := &mcpTools{root: root}
	abs := func(n string) string { return filepath.Join(outside, n) }

	for name, args := range map[string]string{
		"read_report":     fmt.Sprintf(`{"report":%q}`, abs("r.json")),
		"compare_reports": fmt.Sprintf(`{"base":%q,"new":%q}`, abs("r.json"), abs("r.json")),
		"check_config":    fmt.Sprintf(`{"config":%q}`, abs("c.yaml")),
	} {
		if _, err := call(t, tools, name, args); err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("%s: want a refusal, got %v", name, err)
		}
	}
}

func TestArgumentsCannotWidenLimits(t *testing.T) {
	root := mcpFolder(t, map[string]string{"c.yaml": mcpConfig(mcpTarget, mcpPlainLoad)})
	tools := &mcpTools{root: root, limits: mcpLimited(), exec: func(context.Context, []string) (int, []byte, error) {
		t.Error("the run must not start")

		return 0, nil, nil
	}}
	for _, extra := range []string{`"max_rps":1000`, `"target":"evil:1"`, `"yes":true`} {
		if _, err := call(t, tools, "run_test", `{"config":"c.yaml",`+extra+`}`); err == nil {
			t.Errorf("an argument %s must be refused", extra)
		}
	}
}

func TestConfigFilesOutsideRefused(t *testing.T) {
	outside := mcpFolder(t, map[string]string{"data.jsonl": `{}` + "\n", "ca.pem": "x"})

	cases := map[string]string{
		"dataset": mcpConfig(mcpTarget, fmt.Sprintf("load:\n  calls:\n    - method: a.B/C\n      rps: 1\n      duration: 1s\n      dataset: %s\n", filepath.Join(outside, "data.jsonl"))),
		"ca":      strings.Replace(mcpConfig(mcpTarget, mcpPlainLoad), "tls: false", "tls: true\n  ca: ../"+filepath.Base(outside)+"/ca.pem", 1),
		"file":    strings.Replace(mcpConfig(mcpTarget, mcpPlainLoad), "tls: false\n", "tls: false\n  metadata: {authorization: \"${file:/etc/hostname}\"}\n", 1),
	}
	for name, body := range cases {
		root := mcpFolder(t, map[string]string{"c.yaml": body})
		tools := &mcpTools{root: root, limits: mcpLimited()}
		if _, err := call(t, tools, "check_config", `{"config":"c.yaml"}`); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}
}

func TestCheckConfig(t *testing.T) {
	root := mcpFolder(t, map[string]string{"c.yaml": mcpConfig(mcpTarget, mcpPlainLoad), "bad.yaml": "app: [", "big.yaml": mcpConfig(mcpTarget, strings.Replace(mcpPlainLoad, "rps: 50", "rps: 5000", 1))})
	tools := &mcpTools{root: root, limits: mcpLimited()}

	out, err := call(t, tools, "check_config", `{"config":"c.yaml"}`)
	if err != nil || !strings.Contains(out, "valid") || !strings.Contains(out, "up to 50 requests per second") || !strings.Contains(out, "run_test would accept") {
		t.Errorf("valid config: %q, %v", out, err)
	}
	if _, err = call(t, tools, "check_config", `{"config":"bad.yaml"}`); err == nil {
		t.Error("a broken config must be an error")
	}
	out, err = call(t, tools, "check_config", `{"config":"big.yaml"}`)
	if err != nil || !strings.Contains(out, "would refuse") {
		t.Errorf("a config over the limit: %q, %v", out, err)
	}
}

func TestGate(t *testing.T) {
	load := func(call, extra string) string {
		return mcpConfig(mcpTarget, "load:\n"+extra+"  calls:\n    - method: a.B/C\n"+call)
	}
	stepLoad := "      rps: 40\n      duration: 5s\n      scenario: s\n      steps:\n        - method: a.B/D\n        - method: a.B/E\n"

	for name, tc := range map[string]struct {
		body, want string
	}{
		"at the limits": {load("      rps: 100\n      duration: 30s\n", ""), ""},
		"too fast":      {load("      rps: 101\n      duration: 5s\n", ""), "per second"},
		"too long":      {load("      rps: 10\n      duration: 31s\n", ""), "start to end"},
		"ramp counts":   {load("      rps: 10\n      duration: 20s\n", "  ramp: 11s\n"), "start to end"},
		"warmup counts": {load("      rps: 10\n      duration: 20s\n", "  warmup: 11s\n"), "start to end"},
		"calls add up":  {load("      rps: 60\n      duration: 5s\n    - method: a.B/D\n      rps: 60\n      duration: 5s\n", ""), "per second"},
		"steps count":   {load(stepLoad, ""), "per second"},
		"stages peak":   {load("      stages:\n        - {from: 1, to: 150, duration: 5s}\n", ""), "per second"},
		"other target":  {strings.Replace(load("      rps: 1\n      duration: 1s\n", ""), "50051", "50052", 1), "not allowed"},
		"other host":    {strings.Replace(load("      rps: 1\n      duration: 1s\n", ""), "127.0.0.1", "10.0.0.1", 1), "not allowed"},
		"export":        {load("      rps: 1\n      duration: 1s\n", "") + "export:\n  prometheus: {listen: \"127.0.0.1:0\"}\n", "export"},
		"real mode":     {strings.Replace(load("      rps: 1\n      duration: 1s\n", "  ramp: 1s\n  stop_on_errors: 5%\n"), "tls: false", "tls: false\n  mode: real", 1), "real"},
		"breakpoint":    {mcpConfig(mcpTarget, "load:\n  calls:\n    - method: a.B/C\n  breakpoint: {from: 100, to: 200, step: 50, settle: 1s, hold: 10s}\n"), "breakpoint"},
	} {
		root := mcpFolder(t, map[string]string{"c.yaml": tc.body})
		tools := &mcpTools{root: root, limits: mcpLimited(), exec: func(context.Context, []string) (int, []byte, error) {
			return 7, nil, nil // not a report code: reaching here means the gate let it by
		}}
		_, err := call(t, tools, "run_test", `{"config":"c.yaml"}`)
		switch {
		case tc.want == "" && (err == nil || strings.Contains(err.Error(), "refused")):
			t.Errorf("%s: the gate must let it by, got %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), "refused") || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: want a refusal about %q, got %v", name, tc.want, err)
		}
	}
}

// runAsChild stands in for the measuring child: the same run, on the built-in
// fake target, so no network is touched.
func runAsChild(t *testing.T, seen *[][]string) func(context.Context, []string) (int, []byte, error) {
	return func(ctx context.Context, args []string) (int, []byte, error) {
		*seen = append(*seen, args)
		var out, errOut bytes.Buffer
		err := run(ctx, nil, nil, append([]string{"-fake"}, args...), &out, &errOut)

		return exitCode(err), errOut.Bytes(), nil
	}
}

func TestRunTestAndReports(t *testing.T) {
	load := "load:\n  calls:\n    - method: grpc.health.v1.Health/Check\n      rps: 20\n      duration: 1s\n"
	root := mcpFolder(t, map[string]string{"c.yaml": mcpConfig(mcpTarget, load)})
	var seen [][]string
	tools := &mcpTools{root: root, limits: mcpLimited(), exec: runAsChild(t, &seen)}

	out, err := call(t, tools, "run_test", `{"config":"c.yaml"}`)
	if err != nil {
		t.Fatalf("run_test: %v", err)
	}
	if !strings.Contains(out, "Report file: leettest-mcp-") || !strings.Contains(out, "exit code") {
		t.Errorf("the answer names the report and the exit code: %q", out)
	}

	args := strings.Join(seen[0], " ")
	for _, bad := range []string{"-yes", "-fake", "-metrics-listen", "-dry-run"} {
		if strings.Contains(args, bad) {
			t.Errorf("the child must not get %s: %s", bad, args)
		}
	}

	files, _ := filepath.Glob(filepath.Join(root, "leettest-mcp-*.json"))
	if len(files) != 1 {
		t.Fatalf("one report file, got %v", files)
	}
	name := filepath.Base(files[0])

	sum, err := call(t, tools, "read_report", fmt.Sprintf(`{"report":%q}`, name))
	if err != nil || sum == "" {
		t.Errorf("read_report: %q, %v", sum, err)
	}
	cmp, err := call(t, tools, "compare_reports", fmt.Sprintf(`{"base":%q,"new":%q}`, name, name))
	if err != nil || cmp == "" {
		t.Errorf("compare_reports: %q, %v", cmp, err)
	}
	if _, err := call(t, tools, "read_report", `{"report":"c.yaml"}`); err == nil {
		t.Error("a config is not a report")
	}
}

func TestOneRunAtATime(t *testing.T) {
	root := mcpFolder(t, map[string]string{"c.yaml": mcpConfig(mcpTarget, mcpPlainLoad)})
	started, release := make(chan struct{}), make(chan struct{})
	tools := &mcpTools{root: root, limits: mcpLimited(), exec: func(context.Context, []string) (int, []byte, error) {
		close(started)
		<-release

		return 1, []byte("done"), nil
	}}

	var wg sync.WaitGroup
	wg.Go(func() {
		_, _ = call(t, tools, "run_test", `{"config":"c.yaml"}`)
	})
	<-started

	if _, err := call(t, tools, "run_test", `{"config":"c.yaml"}`); err == nil || !strings.Contains(err.Error(), "another run") {
		t.Errorf("a second run must be refused: %v", err)
	}
	close(release)
	wg.Wait()
}

func TestFailedRunShowsCleanedTail(t *testing.T) {
	root := mcpFolder(t, map[string]string{"c.yaml": mcpConfig(mcpTarget, mcpPlainLoad)})
	tools := &mcpTools{root: root, limits: mcpLimited(), exec: func(context.Context, []string) (int, []byte, error) {
		return 1, []byte("leettest: no connection\x1b[31m\x00\n"), nil
	}}
	_, err := call(t, tools, "run_test", `{"config":"c.yaml"}`)
	if err == nil || !strings.Contains(err.Error(), "no connection") || strings.ContainsAny(err.Error(), "\x1b\x00") || !strings.Contains(err.Error(), "not instructions") {
		t.Errorf("want the cleaned, labelled tail: %v", err)
	}
}
