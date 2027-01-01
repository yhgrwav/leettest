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

package cli

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// stepDatasetLine distinguishes draws assigned to scenario iterations from requests sent.
func (l ReportLanguage) stepDatasetLine(d *engine.DatasetReport) string {
	if d.Choice == "" {
		return l.datasetLine(d)
	}
	name := path.Base(strings.ReplaceAll(d.File, `\`, "/"))
	return l.format("  data: %d iterations assigned records with replacement from %s (records in the file: %d), %s order, seed %d", d.Draws, name, d.Records, d.Choice, d.Seed)
}

// datasetLine is what the text report says of a call's dataset, indented as a
// sub-line of its method. It states how much of the file went out and how often
// the most used request did, never that the target saw that many distinct
// requests: a request can repeat in the file itself.
func (l ReportLanguage) datasetLine(d *engine.DatasetReport) string {
	// The path as the config wrote it, whichever separator the host that wrote
	// it used.
	name := path.Base(strings.ReplaceAll(d.File, `\`, "/"))

	rule := ""
	if d.Once {
		rule = l.text(", each at most once")
	}

	// A drawn record says nothing about how much of the file went out, so the
	// line gives the draws and the size of the file, each as what it is.
	if d.Choice != "" {
		return l.format("  data: %d %s drawn with replacement from %s (records in the file: %d), %s order, seed %d",
			d.Draws, l.noun(d.Draws, "request"), name, d.Records, d.Choice, d.Seed)
	}

	order := ""
	if d.Random {
		order = l.format(", random order, seed %d", d.Seed)
	}

	if d.Used == 0 {
		return l.format("  data: none of %d %s from %s used%s%s", d.Records, l.noun(d.Records, "request"), name, rule, order)
	}

	if d.Once {
		return l.format("  data: %d of %d %s from %s%s%s", d.Used, d.Records, l.noun(d.Records, "request"), name, rule, order)
	}

	return l.format("  data: %d of %d %s from %s, each used up to %d %s%s",
		d.Used, d.Records, l.noun(d.Records, "request"), name, d.UsedMax, l.noun(d.UsedMax, "time"), order)
}

// noun is word as it follows the number n: in English the plural unless n
// is 1.
func (l ReportLanguage) noun(n int, word string) string {
	forms, ok := pluralForms[word]
	switch {
	case l == Russian && ok:
		return forms.ru[russianPlural(n)]
	case l == German && ok && n == 1:
		return forms.de[0]
	case l == German && ok:
		return forms.de[1]
	case l == SimplifiedChinese && ok:
		return forms.zh
	case n == 1:
		return word
	}

	return word + "s"
}

// hasRamp says whether a plan has a stage whose rate moves.
func hasRamp(stages []engine.Stage) bool {
	return slices.ContainsFunc(stages, func(s engine.Stage) bool { return s.StartRPS != s.TargetRPS })
}

// CheckDatasetsFit refuses a run whose plan hands out more requests than a
// dataset_reuse: false file has records, before anything is sent. The count is
// the engine's own, warm-up and ramp included: they use records. A call that
// reuses its file is not checked.
func CheckDatasetsFit(calls []engine.Call) error {
	var errs []error

	for i := range calls {
		call := &calls[i]
		if call.Dataset == nil || !call.Dataset.Once {
			continue
		}

		need := engine.ScheduledAfter(call.Stages, 0)
		if have := len(call.Payloads); have < need {
			included := "warm-up" // lang:en: an error
			switch {
			case call.Profile:
				included = "all stages" // lang:en: an error
			case hasRamp(call.Stages):
				included = "ramp and warm-up" // lang:en: an error
			}
			errs = append(errs, fmt.Errorf("call %q: dataset %s has %d records, the run hands out %d (%s included); "+
				"dataset_reuse: false sends each at most once",
				displayMethod(call.Method), path.Base(strings.ReplaceAll(call.Dataset.File, `\`, "/")), have, need, included))
		}
	}

	return errors.Join(errs...)
}
