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
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Ground: contract - offline completion writes only the requested script and
// rejects missing/unsupported/extra arguments without a config or target.
func TestCompletion_ThreeShells(t *testing.T) {
	for _, tc := range []struct{ shell, marker string }{{"bash", "complete -o filenames"}, {"zsh", "compdef _leettest leettest"}, {"fish", "complete -c leettest"}} {
		out, stderr, err := commandResponse(t, "completion", tc.shell)
		if err != nil || stderr != "" || !strings.Contains(out, tc.marker) || !strings.Contains(out, "compare") || !strings.Contains(out, "max-p99-rise") {
			t.Errorf("%s: %q, %q, %v", tc.shell, out, stderr, err)
		}
	}
	for _, args := range [][]string{{"completion"}, {"completion", "powershell"}, {"completion", "bash", "extra"}} {
		out, _, err := commandResponse(t, args...)
		if exitCode(err) != 1 || out != "" {
			t.Errorf("%q: %q, %v", args, out, err)
		}
	}
	out, stderr, err := commandResponse(t, "help", "completion")
	if exitCode(err) != 0 || stderr != "" || !strings.Contains(out, "bash") || !strings.Contains(out, "zsh") || !strings.Contains(out, "fish") {
		t.Errorf("help: %q, %q, %v", out, stderr, err)
	}
}

func completionFile(t *testing.T, shell string) (bin, path string) {
	t.Helper()
	bin, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s not installed", shell)
	}
	out, stderr, err := commandResponse(t, "completion", shell)
	if err != nil || stderr != "" {
		t.Fatalf("completion %s: %q %v", shell, stderr, err)
	}
	path = filepath.Join(t.TempDir(), "leettest-completion")
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	return bin, path
}

// Ground: contract - real Bash completion produces only the expected context's
// items, including an option's value and names containing spaces.
func TestCompletion_BashCandidates(t *testing.T) {
	bin, path := completionFile(t, "bash")
	if out, e := exec.CommandContext(t.Context(), bin, "-n", path).CombinedOutput(); e != nil {
		t.Fatalf("syntax: %s %v", out, e)
	}
	file := filepath.Join(t.TempDir(), "file with spaces.yaml")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _leettest_complete; printf '%s\n' "${COMPREPLY[@]}"`
	for _, tc := range []struct {
		args []string
		want string
		not  string
	}{
		{[]string{"leettest", "che"}, "check", "compare"},
		{[]string{"leettest", "compare", "-max-p"}, "-max-p99-rise", "-max-in-flight"},
		{[]string{"leettest", "compare", "--max-p"}, "--max-p99-rise", "--max-in-flight"},
		{[]string{"leettest", "-json-"}, "-json-file", "compare"},
		{[]string{"leettest", "completion", "f"}, "fish", "bash"},
		{[]string{"leettest", "help", "sum"}, "summary", "check"},
		{[]string{"leettest", "compare", "-output", "j"}, "json", "text"},
		{[]string{"leettest", "compare", "--output=j"}, "--output=json", "--output=text"},
		{[]string{"leettest", "compare", "--output", "=", "j"}, "json", "text"},
		{[]string{"leettest", "-c", file[:len(file)-5]}, file, "compare"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			args := append([]string{"--noprofile", "--norc", "-c", script, "bash", path}, tc.args...)
			out, err := exec.CommandContext(t.Context(), bin, args...).CombinedOutput()
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if err != nil || !slices.Contains(lines, tc.want) || slices.Contains(lines, tc.not) {
				t.Fatalf("candidates: %q (%v)", out, err)
			}
		})
	}
}

// Ground: contract - Zsh script syntax and contextual compadd arguments.
// A stub records the candidates before Zsh's interactive prefix filtering.
func TestCompletion_ZshContext(t *testing.T) {
	bin, path := completionFile(t, "zsh")
	if out, e := exec.CommandContext(t.Context(), bin, "-n", path).CombinedOutput(); e != nil {
		t.Fatalf("syntax: %s %v", out, e)
	}
	script := `compdef() { :; }; compadd() { printf '%s\n' "$@"; }; compset() { PREFIX="${PREFIX[$(($2+1)),-1]}"; }; _files() { printf 'files\n'; }; source "$1"; shift; words=("$@"); CURRENT=$#; PREFIX="${words[$CURRENT]}"; _leettest`
	for _, tc := range []struct {
		args      []string
		want, not string
	}{
		{[]string{"leettest", "che"}, "check", "-max-p99-rise"},
		{[]string{"leettest", "compare", "-max-p"}, "-max-p99-rise", "-max-in-flight"},
		{[]string{"leettest", "completion", "f"}, "fish", "compare"},
		{[]string{"leettest", "-c", "file"}, "files", "compare"},
		{[]string{"leettest", "compare", "--output=j"}, "json", "-max-in-flight"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			args := append([]string{"-f", "-c", script, "zsh", path}, tc.args...)
			out, err := exec.CommandContext(t.Context(), bin, args...).CombinedOutput()
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if err != nil || !slices.Contains(lines, tc.want) || slices.Contains(lines, tc.not) {
				t.Fatalf("candidates: %q (%v)", out, err)
			}
		})
	}
}

// Ground: contract - Fish's actual non-interactive completion engine obtains
// the context-specific names. Skip only when the shell is not installed.
func TestCompletion_FishCandidates(t *testing.T) {
	bin, path := completionFile(t, "fish")
	if out, e := exec.CommandContext(t.Context(), bin, "-n", path).CombinedOutput(); e != nil {
		t.Fatalf("syntax: %s %v", out, e)
	}
	isolated := append(os.Environ(), "XDG_CONFIG_HOME="+t.TempDir(), "XDG_DATA_HOME="+t.TempDir(), "XDG_CACHE_HOME="+t.TempDir())
	for _, tc := range []struct{ input, want, not string }{{"leettest che", "check", "compare"}, {"leettest compare -max-p", "-max-p99-rise", "-max-in-flight"}, {"leettest completion f", "fish", "bash"}, {"leettest compare -output j", "json", "text"}} {
		cmd := exec.CommandContext(t.Context(), bin, "--no-config", "-c", `source "$argv[1]"; complete --do-complete="$argv[2]"`, path, tc.input)
		cmd.Env = isolated
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), tc.not) {
			t.Fatalf("%q: %q (%v)", tc.input, out, err)
		}
	}
}

// Ground: contract - the command registry is authoritative; completion's
// flag metadata must match every FlagSet parser's actual help.
func TestCompletion_FlagsMatchHelp(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\s+-([a-z][a-z0-9-]*)`)
	for _, scope := range completionScopes() {
		if scope.name == "help" || scope.name == "version" || scope.name == "summary" || scope.name == "completion" {
			continue
		}
		var help string
		if scope.name == "root" {
			_, help, _ = commandResponse(t, "-h")
		} else {
			help, _, _ = commandResponse(t, "help", scope.name)
		}
		var actual, want []string
		for _, m := range re.FindAllStringSubmatch(help, -1) {
			actual = append(actual, m[1])
		}
		for _, o := range scope.options {
			if o.name != "h" && o.name != "help" {
				want = append(want, o.name)
			}
		}
		slices.Sort(actual)
		slices.Sort(want)
		if !slices.Equal(actual, want) {
			t.Errorf("%s: completion flags %v, actual help %v", scope.name, want, actual)
		}
	}
}

// Ground: contract - a script or help that cannot be written is not success.
func TestCompletion_WriteError(t *testing.T) {
	if err := run(t.Context(), nil, nil, []string{"completion", "bash"}, completionBrokenWriter{}, io.Discard); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("script writer: %v", err)
	}
	if err := run(t.Context(), nil, nil, []string{"completion", "-h"}, io.Discard, completionBrokenWriter{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("help writer: %v", err)
	}
}

type completionBrokenWriter struct{}

func (completionBrokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// Ground: contract — offline comparison commands complete local file pairs.
func TestCompletion_ComparisonPositions(t *testing.T) {
	for _, scope := range completionScopes() {
		if scope.name == "compare-connections" || scope.name == "compare-payloads" {
			if scope.position != "@" {
				t.Errorf("%s position = %q, want files", scope.name, scope.position)
			}
		}
	}
}
