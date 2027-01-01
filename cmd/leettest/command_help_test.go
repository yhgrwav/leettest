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
	"strings"
	"testing"
)

func commandResponse(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, stderr bytes.Buffer
	err := run(t.Context(), nil, nil, args, &out, &stderr)
	return out.String(), stderr.String(), err
}

// Ground: contract - root help advertises all executable subcommands and
// does not start a run; the additive help command returns the same guidance.
func TestCommandHelp_RootAndSubcommands(t *testing.T) {
	out, stderr, err := commandResponse(t, "-h")
	if exitCode(err) != 0 || out != "" {
		t.Fatalf("root: %q, %q, %v", out, stderr, err)
	}
	help, helpErr, err := commandResponse(t, "help")
	if exitCode(err) != 0 || helpErr != "" || help != stderr {
		t.Fatalf("help alias: %q, %q, %v", help, helpErr, err)
	}
	for _, name := range []string{"compare", "init", "inspect", "check", "mcp", "summary", "help", "version"} {
		if !strings.Contains(help, "  "+name+" ") {
			t.Errorf("root help missing %q", name)
		}
		stdout, stderr, err := commandResponse(t, "help", name)
		if exitCode(err) != 0 || stderr != "" || !strings.Contains(stdout, "leettest "+name) {
			t.Errorf("help %s: %q, %q, %v", name, stdout, stderr, err)
		}
	}
}

// Ground: contract - version remains the exact offline single-line alias.
func TestCommandHelp_VersionAlias(t *testing.T) {
	orig, _, err := commandResponse(t, "-version")
	if err != nil {
		t.Fatal(err)
	}
	out, stderr, err := commandResponse(t, "version")
	if err != nil || orig != out || stderr != "" {
		t.Fatalf("version alias: %q %q %v", out, stderr, err)
	}
	out, _, err = commandResponse(t, "version", "-c", "missing.yaml")
	if exitCode(err) != 1 || out != "" {
		t.Fatalf("version extra arguments: %q %v", out, err)
	}
}

// Ground: boundary - a close first command can be suggested, never executed;
// unrelated words and flags followed by a bare argument keep their refusal.
func TestCommandHelp_TypoDoesNotDispatch(t *testing.T) {
	for _, tc := range []struct {
		args []string
		hint bool
	}{
		{[]string{"comapre"}, true}, {[]string{"help", "comapre"}, true},
		{[]string{"unknownxyz"}, false}, {[]string{"-plain", "comapre"}, false},
		{[]string{"help", "compare", "extra"}, false},
	} {
		out, _, err := commandResponse(t, tc.args...)
		if exitCode(err) != 1 || out != "" || strings.Contains(err.Error(), "did you mean \"compare\"?") != tc.hint {
			t.Errorf("%q: %q %v", tc.args, out, err)
		}
	}
}
