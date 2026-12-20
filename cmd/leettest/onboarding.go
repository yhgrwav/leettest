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
	"flag"
	"fmt"
	"io"

	"github.com/yhgrwav/leettest/internal/cli"
)

func runOnboarding(args []string, input io.Reader, stdout, stderr io.Writer, terminal bool) error {
	flags := flag.NewFlagSet("leettest onboarding", flag.ContinueOnError)
	flags.SetOutput(stderr)
	scripted := flags.Bool("script", false, "read lesson choices as lines from stdin")
	save := flags.String("save", "", "write training reports into a new directory and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*scripted && *save != "") {
		return errors.New("onboarding: use -script or -save DIR")
	}
	if *save != "" {
		if err := cli.SaveOnboarding(*save); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Training reports saved to", *save)
		return nil
	}
	if !*scripted && !terminal {
		return errors.New("onboarding: use a terminal, or -script for input from stdin")
	}
	if *scripted {
		return cli.Onboarding(input, stdout, nil)
	}
	theme := cli.ThemeFor("", cli.ModeDark)
	if settings, err := cli.LoadSettings(); err == nil {
		theme = cli.ThemeFor(settings.Palette, cli.Mode(settings.Mode))
	}
	return cli.Onboarding(input, stdout, &theme)
}
