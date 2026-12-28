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
	"slices"
	"strings"

	"github.com/yhgrwav/leettest/pkg/report"
)

// htmlReportFlag is the flag that converts a report file: -report-html <path>.
const htmlReportFlag = "report-html"

// htmlReportConflicts are the flags a conversion ignores completely: they belong
// to a run — reading a configuration, reaching a target, choosing an output
// format — and none of them can change what a stored report says. They are
// refused the way -dry-run refuses them: a flag that changes nothing and says
// nothing is how a wrong conclusion gets drawn.
var htmlReportConflicts = []string{
	"c", "output", "json-file", "histograms-file", "plain", "label", "lang",
	"max-in-flight", "connect-timeout", "metrics-listen", "yes", "fake", "dry-run", "repeat",
}

// htmlReportFlags parses the command line into a set of the conversion's own,
// which holds every run flag so a conflict is reported by name rather than
// dropped as an unknown one. want says the caller has nothing else to do; err is
// the parse failure, printed by finishHTMLReport so both paths speak alike.
func htmlReportFlags(args []string, stderr io.Writer) (flags *flag.FlagSet, want bool, err error) {
	flags = flag.NewFlagSet("leettest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.String(htmlReportFlag, "", "convert a JSON report of a finished run to an offline HTML page on stdout; "+
		"sends nothing and reads no config, so no other flag applies")

	for _, name := range htmlReportConflicts {
		switch name {
		case "plain", "yes", "fake", "dry-run":
			flags.Bool(name, false, "belongs to a run: -"+htmlReportFlag+" sends no request, so it does nothing here")
		case "label":
			flags.Func(name, "belongs to a run: -"+htmlReportFlag+" writes no report of its own", func(string) error {
				return nil
			})
		default:
			flags.String(name, "", "belongs to a run: -"+htmlReportFlag+" sends no request, so it does nothing here")
		}
	}

	err = flags.Parse(args)
	if err != nil {
		return flags, true, err
	}

	if flags.Lookup(htmlReportFlag).Value.String() == "" {
		return flags, false, nil
	}

	if flags.NArg() > 0 {
		return flags, true, fmt.Errorf("unexpected argument %q: -%s takes a path and no subcommand",
			flags.Arg(0), htmlReportFlag)
	}

	return flags, true, checkHTMLReportFlags(flags)
}

// checkHTMLReportFlags rejects the run's own flags beside -report-html, naming
// both so the reader sees which one has to go.
func checkHTMLReportFlags(flags *flag.FlagSet) error {
	var err error

	flags.Visit(func(f *flag.Flag) {
		if err != nil || f.Name == htmlReportFlag {
			return
		}

		if slices.Contains(htmlReportConflicts, f.Name) || strings.HasPrefix(f.Name, "fake-") {
			err = fmt.Errorf("-%s with -%s: a conversion reads one report file and sends no request",
				f.Name, htmlReportFlag)
		}
	})

	return err
}

// finishHTMLReport converts when the flags allow it. The exit code speaks for the
// conversion alone: an invalid measurement renders with its verdict visible and
// still exits 0, because whether the target was fast enough is a question the
// report already answered, and answering it twice would give one fact two codes.
func finishHTMLReport(flags *flag.FlagSet, parseErr error, stdout, stderr io.Writer) error {
	if parseErr != nil {
		printError(stderr, parseErr)

		return errConversion
	}

	path := flags.Lookup(htmlReportFlag).Value.String()
	if path == "" {
		printError(stderr, fmt.Errorf("-%s wants the path of a JSON report file", htmlReportFlag))

		return errConversion
	}

	if err := report.ToHTML(stdout, path); err != nil {
		// ToHTML buffers the whole page, so a rejection leaves stdout empty; this
		// diagnostic is all a pipeline sees.
		printError(stderr, err)

		return errConversion
	}

	return nil
}

// errConversion is the conversion's own failure: exitCode maps it to 1 — no page
// as asked — while an invalid measurement inside a page that did render stays 0.
var errConversion = errors.New("the report could not be converted")
