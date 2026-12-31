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

package engine

import (
	"errors"
	"slices"
	"strings"
)

// ExpectRule names a configured reply check without carrying the value or pattern.
type ExpectRule struct {
	Path, Operator string
}

// ExpectMismatch is the set of checks one otherwise successful reply failed.
type ExpectMismatch []ExpectRule

func (ExpectMismatch) Error() string { return "reply did not meet expectations" }

// ExpectFailure counts measured replies failing one rule on one report row.
type ExpectFailure struct {
	Path, Operator string
	Count          int
}

type expectCounts map[ExpectRule]int

func (m *methodStats) countMismatch(err error) bool {
	e, ok := errors.AsType[ExpectMismatch](err)
	if !ok {
		return false
	}
	if m.expect == nil {
		m.expect = make(expectCounts, len(e))
	}
	for _, rule := range e {
		m.expect[rule]++
	}
	return true
}

func (counts expectCounts) sorted() []ExpectFailure {
	if len(counts) == 0 {
		return nil
	}
	failures := make([]ExpectFailure, 0, len(counts))
	for rule, n := range counts {
		failures = append(failures, ExpectFailure{Path: rule.Path, Operator: rule.Operator, Count: n})
	}
	slices.SortFunc(failures, func(a, b ExpectFailure) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Operator, b.Operator)
	})
	return failures
}
