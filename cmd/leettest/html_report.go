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

	"github.com/yhgrwav/leettest/pkg/report"
)

// htmlReportFlag is the flag that converts a report file: -report-html <path>.
const htmlReportFlag = "report-html"

// htmlReportAsked says whether the command line names -report-html, with a path
// or with an empty one.
func htmlReportAsked(flags *flag.FlagSet) bool {
	asked := false

	flags.Visit(func(f *flag.Flag) { asked = asked || f.Name == htmlReportFlag })

	return asked
}

// errConversion is what a failed conversion returns, after its reason went to
// stderr: exit 1, no page as asked.
var errConversion = errors.New("the report could not be converted")

// convertReport converts and says on stderr why it could not.
func convertReport(flags *flag.FlagSet, path string, stdout, stderr io.Writer) error {
	if err := writeHTMLReport(flags, path, stdout); err != nil {
		printError(stderr, err)

		return errConversion
	}

	return nil
}

// writeHTMLReport writes the HTML page of the report at path. Every other flag
// belongs to a run and is refused: a flag that changes nothing and says nothing
// is how a wrong conclusion gets drawn. The result speaks for the conversion
// alone: an invalid measurement renders with its verdict and is no error.
func writeHTMLReport(flags *flag.FlagSet, path string, stdout io.Writer) error {
	var err error

	flags.Visit(func(f *flag.Flag) {
		if err == nil && f.Name != htmlReportFlag {
			err = fmt.Errorf("-%s with -%s: a conversion reads one report file and sends no request",
				f.Name, htmlReportFlag)
		}
	})

	if err != nil {
		return err
	}

	if path == "" {
		return fmt.Errorf("-%s wants the path of a JSON report file", htmlReportFlag)
	}

	return report.ToHTML(stdout, path)
}
