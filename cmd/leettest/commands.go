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
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/internal/typo"
)

type commandContext struct {
	ctx            context.Context
	stops, aborts  <-chan struct{}
	stdout, stderr io.Writer
}

type command struct {
	name, description string
	exec              func(commandContext, []string) error
	// Non-flag commands have their own help text rather than asking a
	// positional-file command to open a file named -h.
	usage string
}

// commands is the sole list of executable bare commands. A function rather
// than an init-time variable lets help refer to the same registry.
func commands() []command {
	return []command{
		{name: "check", description: "check local configuration without contacting the target", exec: func(c commandContext, args []string) error { return cli.RunCheck(args, c.stdout, c.stderr) }},
		{name: "compare", description: "compare two saved JSON reports", exec: func(c commandContext, args []string) error { return runCompare(args, c.stdout, c.stderr) }},
		{name: "help", description: "print help for the tool or a command", exec: runHelp, usage: "Usage of leettest help: leettest help [command]"},
		{name: "init", description: "create a scenario file interactively", exec: func(c commandContext, args []string) error {
			return runInit(c.ctx, c.stops, c.aborts, args, os.Stdin, c.stdout, c.stderr)
		}},
		{name: "inspect", description: "inspect a gRPC schema without sending calls", exec: func(c commandContext, args []string) error {
			return runInspect(c.ctx, c.stops, c.aborts, args, c.stdout, c.stderr)
		}},
		{name: "mcp", description: "serve the Model Context Protocol over stdin and stdout", exec: func(c commandContext, args []string) error {
			return runMCP(c.ctx, c.stops, c.aborts, args, os.Stdin, c.stdout, c.stderr)
		}},
		{name: "summary", description: "summarize one saved JSON report", exec: func(c commandContext, args []string) error { return runSummary(args, c.stdout, c.stderr) }, usage: "Usage of leettest summary: leettest summary report.json"},
		{name: "version", description: "print the version and exit", exec: runVersion, usage: "Usage of leettest version: leettest version"},
	}
}

func findCommand(name string) (command, bool) {
	for _, cmd := range commands() {
		if cmd.name == name {
			return cmd, true
		}
	}
	return command{}, false
}

func commandHint(name string) string {
	cmds := commands()
	names := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		names = append(names, cmd.name)
	}
	if suggestion := typo.Suggest(name, names); suggestion != "" {
		return fmt.Sprintf("; did you mean %q?", suggestion)
	}
	return ""
}

func printRootUsage(flags *flag.FlagSet) {
	w := flags.Output()
	fmt.Fprintln(w, "Usage of leettest:")
	flags.PrintDefaults()
	fmt.Fprintln(w, "Commands:")
	for _, cmd := range commands() {
		fmt.Fprintf(w, "  %-10s %s\n", cmd.name, cmd.description)
	}
}

// flag.FlagSet does not report failed writes of usage. Remember the first
// output failure and return it ahead of flag.ErrHelp for the new help alias.
// The pre-existing -h paths still use their original writers.
type helpWriter struct {
	io.Writer
	err error
}

func (w *helpWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.Writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	w.err = err
	return n, err
}

func runHelp(c commandContext, args []string) error {
	w := &helpWriter{Writer: c.stdout}
	c.stdout = w
	err := writeHelp(c, args)
	if w.err != nil {
		return w.err
	}
	return err
}

func writeHelp(c commandContext, args []string) error {
	switch len(args) {
	case 0:
		_, _, err := parseFlags([]string{"-h"}, false, c.stdout, c.stdout)
		return err
	case 1:
		cmd, ok := findCommand(args[0])
		if !ok {
			return fmt.Errorf("help: unknown command%s", commandHint(args[0]))
		}
		if cmd.usage != "" {
			_, err := fmt.Fprintln(c.stdout, cmd.usage)
			return err
		}
		c.stderr = c.stdout
		return cmd.exec(c, []string{"-h"})
	default:
		return fmt.Errorf("help: want at most one command")
	}
}

func runVersion(c commandContext, args []string) error {
	if len(args) != 0 {
		return errors.New("version: unexpected argument")
	}
	_, _, err := parseFlags([]string{"-version"}, false, c.stdout, c.stderr)
	return err
}
