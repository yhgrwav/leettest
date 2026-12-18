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

package breakpoint

import (
	"fmt"
	"strings"
)

// Phrase is a sentence of the search kept as its format and values, so that a
// report in another language can word the format and keep the values. A value
// that is a Phrase or a Phrases is a part worded the same way. String is the
// English: the text of Step.Why and Result.Notes.
type Phrase struct {
	Format string
	Args   []any
}

func phrase(format string, args ...any) Phrase {
	return Phrase{Format: format, Args: args}
}

// String is the phrase in English; "" for none.
func (p Phrase) String() string {
	if p.Format == "" {
		return ""
	}

	return fmt.Sprintf(p.Format, p.Args...)
}

// Phrases are parts said one after the other, Sep between them.
type Phrases struct {
	Items []Phrase
	Sep   string
}

// String is the parts in English.
func (p Phrases) String() string {
	texts := make([]string, len(p.Items))
	for i, item := range p.Items {
		texts[i] = item.String()
	}

	return strings.Join(texts, p.Sep)
}
