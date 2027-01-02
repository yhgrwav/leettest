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
	"flag"
	"fmt"
	"io"
	"strings"
)

const completionUsage = "Usage of leettest completion: leettest completion bash|zsh|fish"
const shellNames = "bash zsh fish"

// A value is either a list of known choices, a file/directory (@), an arbitrary
// value (?), or empty for a boolean. No completion reads a config or target.
type completionOption struct{ name, value string }
type completionScope struct {
	name       string
	options    []completionOption
	position   string
	singleOnly bool
}

// completionScopes uses commands for all bare names and keeps flags scoped to
// the existing parsers. Tests check the option lists against actual help.
func completionScopes() []completionScope {
	root := completionScope{name: "root", options: []completionOption{
		{"c", "@"}, {"connect-timeout", "?"}, {"dry-run", ""}, {"error-samples", ""}, {"fake", ""}, {"fake-delay", "?"}, {"fake-jitter", "?"}, {"fake-fail-ratio", "?"}, {"histograms-file", "@"}, {"json-file", "@"}, {"label", "?"}, {"lang", "en ru de zh-CN"}, {"max-in-flight", "?"}, {"metrics-listen", "?"}, {"output", "text json"}, {"plain", ""}, {"repeat", "?"}, {"report-html", "@"}, {"slowest-calls", ""}, {"version", ""}, {"yes", ""},
	}}
	cmds := commands()
	scopes := make([]completionScope, 0, len(cmds)+1)
	scopes = append(scopes, withHelp(root))
	for _, cmd := range cmds {
		scope := completionScope{name: cmd.name}
		switch cmd.name {
		case "check":
			scope.options = []completionOption{{"c", "@"}, {"machine", ""}}
			scope = withHelp(scope)
		case "compare":
			scope.options = []completionOption{{"max-capacity-drop", "?"}, {"max-p99-rise", "?"}, {"max-errors-rise", "?"}, {"output", "text json"}}
			scope.position = "@"
			scope = withHelp(scope)
		case "compare-connections":
			scope.options = []completionOption{{"min-p99-improvement", "?"}, {"output", "text json"}}
			scope.position = "@"
			scope = withHelp(scope)
		case "compare-payloads":
			scope.position = "@"
			scope = withHelp(scope)
		case "completion":
			scope.position = shellNames
			scope = withHelp(scope)
		case "help":
			scope.position = commandNames()
		case "init":
			scope.options = []completionOption{{"o", "@"}}
			scope = withHelp(scope)
		case "inspect":
			scope.options = []completionOption{{"proto", "@"}, {"import-path", "@"}, {"protoset", "@"}, {"target", "?"}, {"tls", ""}, {"method", "?"}}
			scope = withHelp(scope)
		case "mcp":
			scope.options = []completionOption{{"root", "@"}, {"allow-target", "?"}, {"max-rps", "?"}, {"max-duration", "?"}}
			scope = withHelp(scope)
		case "summary":
			scope.options = []completionOption{{"method-names", ""}}
			scope.position = "@"
			scope.singleOnly = true
		}
		scopes = append(scopes, scope)
	}
	return scopes
}

func withHelp(s completionScope) completionScope {
	s.options = append(s.options, completionOption{name: "h"}, completionOption{name: "help"})
	return s
}

func commandNames() string {
	cmds := commands()
	names := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		names = append(names, cmd.name)
	}
	return strings.Join(names, " ")
}

func runCompletion(c commandContext, args []string) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help" || args[0] == "--h") {
		if _, err := fmt.Fprintln(c.stderr, completionUsage); err != nil {
			return err
		}
		return flag.ErrHelp
	}
	if len(args) != 1 {
		return fmt.Errorf("completion: want one shell: %s", shellNames)
	}
	var script string
	scopes := completionScopes()
	switch args[0] {
	case "bash":
		script = bashCompletion(scopes)
	case "zsh":
		script = zshCompletion(scopes)
	case "fish":
		script = fishCompletion(scopes)
	default:
		return fmt.Errorf("completion: unknown shell: choose %s", shellNames)
	}
	_, err := io.WriteString(c.stdout, script)
	return err
}

// scopeCases and valueCases generate only literals defined by this command's
// own registry. No user-controlled text is interpolated into the scripts.
func scopeCases(b *strings.Builder, scopes []completionScope) {
	fmt.Fprintln(b, `    case "$scope" in`)
	for _, s := range scopes {
		var names []string
		for _, o := range s.options {
			names = append(names, "-"+o.name)
			if !s.singleOnly {
				names = append(names, "--"+o.name)
			}
		}
		fmt.Fprintf(b, "        %s) flags='%s'; position='%s' ;;\n", s.name, strings.Join(names, " "), s.position)
	}
	fmt.Fprintln(b, "    esac")
}

func valueCases(b *strings.Builder, scopes []completionScope) {
	fmt.Fprintln(b, `    case "$scope:$prev" in`)
	for _, s := range scopes {
		for _, o := range s.options {
			if o.value == "" {
				continue
			}
			fmt.Fprintf(b, "        '%s:-%s'", s.name, o.name)
			if !s.singleOnly {
				fmt.Fprintf(b, "|'%s:--%s'", s.name, o.name)
			}
			fmt.Fprintf(b, ") value='%s' ;;\n", o.value)
		}
	}
	fmt.Fprintln(b, "    esac")
}

func bashCompletion(scopes []completionScope) string {
	var b strings.Builder
	b.WriteString(`# Bash completion for leettest. Source this file.
_leettest_complete() {
    local cur prev scope flags position value choices item attached splitValue
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    scope=root
    flags=''; position=''; value=''; choices=''; attached=''; splitValue=''
    COMPREPLY=()
    if [[ "$cur" == -*=* ]]; then
        prev="${cur%%=*}"
        attached="$prev="
        cur="${cur#*=}"
        splitValue=yes
    elif [[ "$prev" == = && $COMP_CWORD -gt 1 ]]; then
        prev="${COMP_WORDS[COMP_CWORD-2]}"
        splitValue=yes
    fi
    if (( COMP_CWORD > 1 )); then
        case "${COMP_WORDS[1]}" in
`)
	fmt.Fprintf(&b, `            %s) scope="${COMP_WORDS[1]}" ;;`+"\n", strings.ReplaceAll(commandNames(), " ", "|"))
	b.WriteString("        esac\n    fi\n")
	scopeCases(&b, scopes)
	valueCases(&b, scopes)
	b.WriteString(`    if [[ -n "$value" ]]; then
        choices="$value"
    elif [[ "$splitValue" == yes ]]; then
        return
    elif [[ "$cur" == -* && "$prev" != -- ]]; then
        choices="$flags"
    elif [[ "$scope" == root && $COMP_CWORD -eq 1 ]]; then
`)
	fmt.Fprintf(&b, "        choices='%s'\n", commandNames())
	b.WriteString(`    elif [[ "$position" == @ || $COMP_CWORD -eq 2 ]]; then
        choices="$position"
    fi
    case "$choices" in
        @) while IFS= read -r item; do COMPREPLY+=("$attached$item"); done < <(compgen -f -- "$cur") ;;
        '?'|'') ;;
        *) while IFS= read -r item; do COMPREPLY+=("$attached$item"); done < <(compgen -W "$choices" -- "$cur") ;;
    esac
}
complete -o filenames -F _leettest_complete leettest
`)
	return b.String()
}

func zshCompletion(scopes []completionScope) string {
	var b strings.Builder
	b.WriteString(`#compdef leettest
# Zsh completion for leettest. Source after compinit.
_leettest() {
    local scope prev flags position value choices attached
    scope=root
    prev="${words[CURRENT-1]}"
    flags=''; position=''; value=''; choices=''; attached=''
    if [[ "$PREFIX" == -*=* ]]; then
        prev="${PREFIX%%=*}"
        attached=yes
        compset -p $(( ${#prev} + 1 ))
    fi
    if (( CURRENT > 2 )); then
        case "${words[2]}" in
`)
	fmt.Fprintf(&b, `            %s) scope="${words[2]}" ;;`+"\n", strings.ReplaceAll(commandNames(), " ", "|"))
	b.WriteString("        esac\n    fi\n")
	scopeCases(&b, scopes)
	valueCases(&b, scopes)
	b.WriteString(`    if [[ -n "$value" ]]; then
        choices="$value"
    elif [[ "$attached" == yes ]]; then
        return
    elif [[ "$PREFIX" == -* && "$prev" != -- ]]; then
        choices="$flags"
    elif [[ "$scope" == root && $CURRENT -eq 2 ]]; then
`)
	fmt.Fprintf(&b, "        choices='%s'\n", commandNames())
	b.WriteString(`    elif [[ "$position" == @ || $CURRENT -eq 3 ]]; then
        choices="$position"
    fi
    case "$choices" in
        @) _files ;;
        '?'|'') ;;
        *) compadd -- ${=choices} ;;
    esac
}
compdef _leettest leettest
`)
	return b.String()
}

func fishCompletion(scopes []completionScope) string {
	var b strings.Builder
	b.WriteString(`# Fish completion for leettest. Source this file.
function __leettest_scope
    set -l words (commandline -opc)
    set -l scope root
    if test (count $words) -ge 2
`)
	fmt.Fprintf(&b, "        if contains -- $words[2] %s\n", commandNames())
	b.WriteString(`            set scope $words[2]
        end
    end
    test "$scope" = "$argv[1]"
end
complete -c leettest -f
`)
	fmt.Fprintf(&b, "complete -c leettest -n '__leettest_scope root; and test (count (commandline -opc)) -eq 1' -a '%s'\n", commandNames())
	for _, s := range scopes {
		for _, o := range s.options {
			fmt.Fprintf(&b, "complete -c leettest -n '__leettest_scope %s' -o %s", s.name, o.name)
			if !s.singleOnly {
				fmt.Fprintf(&b, " -l %s", o.name)
			}
			switch o.value {
			case "":
			case "@":
				b.WriteString(" -r -F")
			case "?":
				b.WriteString(" -x")
			default:
				fmt.Fprintf(&b, " -x -a '%s'", o.value)
			}
			b.WriteByte('\n')
		}
		if s.position == "@" {
			fmt.Fprintf(&b, "complete -c leettest -n '__leettest_scope %s' -F\n", s.name)
		} else if s.position != "" {
			fmt.Fprintf(&b, "complete -c leettest -n '__leettest_scope %s; and test (count (commandline -opc)) -eq 2' -a '%s'\n", s.name, s.position)
		}
	}
	return b.String()
}
