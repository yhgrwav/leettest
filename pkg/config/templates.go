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

package config

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var (
	// ErrTemplatesValue is a templates that is not true or false, or has no value.
	ErrTemplatesValue = errors.New("templates must be true or false")
	// ErrTemplatesNoPlaceholders is templates: true on a call whose data has none.
	ErrTemplatesNoPlaceholders = errors.New("templates: true without placeholders in data")
	// ErrTemplatesUnknown is a {{ in data with templates on that is not a placeholder, or a placeholder with a malformed argument.
	ErrTemplatesUnknown = errors.New("unknown placeholder in data")
	// ErrTemplatesKey is a {{ in a key of data with templates on.
	ErrTemplatesKey = errors.New("placeholder in a key of data")
	// ErrTemplatesWithDataset is templates: true on a call with a dataset.
	ErrTemplatesWithDataset = errors.New("templates work with `data` only")
)

// The placeholders of a templated call's data: the names between the braces.
const (
	PlaceholderUUID = "uuid"
	PlaceholderSeq  = "seq"
	PlaceholderInt  = "int" // {{int:MIN:MAX}}
	PlaceholderStr  = "str" // {{str:N}}
	PlaceholderNow  = "now" // {{now}}, {{now:unix}}, {{now:unixms}}
)

// The largest {{str:N}}, and the largest {{seq+N}}: with 1<<62 a seq of a run
// of any real length still fits an int64.
const (
	MaxStrLen    = 1024
	MaxSeqOffset = 1 << 62
)

// The units of {{now:<unit>}}; the empty unit is the RFC 3339 text.
const (
	NowUnix   = "unix"
	NowUnixMS = "unixms"
)

// TemplatePart is a piece of a text with placeholders: a literal text, or, when
// Placeholder is set, the placeholder of that name (Text is then empty), or,
// when Extract is set, the value extracted under that name from the reply of an
// earlier step ({{extract.<name>}}; Text and Placeholder are then empty).
// The arguments of a placeholder: Min and Max of int, Len of str, Unit of now,
// Offset of seq (0 for a plain {{seq}}).
type TemplatePart struct {
	Text        string
	Placeholder string
	Extract     string
	Min, Max    int64
	Len         int
	Unit        string
	Offset      uint64
}

// ExtractPrefix opens {{extract.<name>}}, the placeholder of a value taken from
// the reply of an earlier step of a scenario.
const ExtractPrefix = "{{extract."

// ValidExtractName says name is a letter or underscore and then letters, digits
// and underscores: what {{extract.<name>}} and a key of extract may be.
func ValidExtractName(name string) bool {
	if name == "" {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]

		switch {
		case c == '_', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}

	return true
}

// extractAt reads {{extract.<name>}} at the start of rest: the name and the
// length of the placeholder.
func extractAt(rest string) (name string, size int, ok bool) {
	if !strings.HasPrefix(rest, ExtractPrefix) {
		return "", 0, false
	}

	end := strings.Index(rest, "}}")
	if end < 0 {
		return "", 0, false
	}

	name = rest[len(ExtractPrefix):end]

	return name, end + 2, ValidExtractName(name)
}

// canonicalInt reads s as a decimal integer written the one way strconv writes
// it: no plus, no leading zeros, no "-0".
func canonicalInt(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)

	return n, err == nil && strconv.FormatInt(n, 10) == s
}

// TakePrefix opens {{take.<name>.<field>}}, a value of the record a part of a
// flow took from a pool. The part's Extract holds "<name>.<field>".
const TakePrefix = "{{take."

// takeAt reads {{take.<name>.<field>}} at the start of rest: "<name>.<field>"
// and the length of the placeholder.
func takeAt(rest string) (name string, size int, ok bool) {
	if !strings.HasPrefix(rest, TakePrefix) {
		return "", 0, false
	}

	end := strings.Index(rest, "}}")
	if end < 0 {
		return "", 0, false
	}

	name = rest[len(TakePrefix):end]
	alias, field, found := strings.Cut(name, ".")

	return name, end + 2, found && ValidExtractName(alias) && ValidExtractName(field)
}

// generatorAt reads a placeholder with an argument at the start of rest:
// {{int:MIN:MAX}}, {{str:N}}, {{now}}, {{now:unix}}, {{now:unixms}}, {{seq+N}}.
func generatorAt(rest string) (part TemplatePart, size int, ok bool) {
	end := strings.Index(rest, "}}")
	if end < 0 {
		return TemplatePart{}, 0, false
	}

	body, size := rest[2:end], end+2

	switch {
	case body == PlaceholderNow:
		return TemplatePart{Placeholder: PlaceholderNow}, size, true
	case body == PlaceholderNow+":"+NowUnix, body == PlaceholderNow+":"+NowUnixMS:
		return TemplatePart{Placeholder: PlaceholderNow, Unit: body[len(PlaceholderNow)+1:]}, size, true
	case strings.HasPrefix(body, PlaceholderStr+":"):
		n, valid := canonicalInt(body[len(PlaceholderStr)+1:])

		return TemplatePart{Placeholder: PlaceholderStr, Len: int(n)}, size, valid && n >= 1 && n <= MaxStrLen
	case strings.HasPrefix(body, PlaceholderSeq+"+"):
		n, valid := canonicalInt(body[len(PlaceholderSeq)+1:])

		return TemplatePart{Placeholder: PlaceholderSeq, Offset: uint64(n)}, size, valid && n >= 1 && n <= MaxSeqOffset //nolint:gosec // n is checked to be positive
	case strings.HasPrefix(body, PlaceholderInt+":"):
		lo, hi, found := strings.Cut(body[len(PlaceholderInt)+1:], ":")
		minV, okMin := canonicalInt(lo)
		maxV, okMax := canonicalInt(hi)

		return TemplatePart{Placeholder: PlaceholderInt, Min: minV, Max: maxV}, size, found && okMin && okMax && minV <= maxV
	}

	return TemplatePart{}, 0, false
}

// ParseTemplate splits text into literal pieces and placeholders. Only
// {{uuid}}, {{seq}}, {{seq+N}}, {{int:MIN:MAX}}, {{str:N}}, {{now}},
// {{now:unix}}, {{now:unixms}} and {{extract.<name>}} are placeholders, written
// exactly: no spaces, no other case, no escape. bad is the first fragment that starts a
// placeholder and is none, from its {{ to the next }} or the end of the text;
// parts are then nil.
func ParseTemplate(text string) (parts []TemplatePart, bad string) {
	rest := text

	for {
		i := strings.Index(rest, "{{")
		if i < 0 {
			break
		}
		if i > 0 {
			parts = append(parts, TemplatePart{Text: rest[:i]})
		}

		rest = rest[i:]

		name, size, isExtract := extractAt(rest)

		switch {
		case strings.HasPrefix(rest, "{{"+PlaceholderUUID+"}}"):
			parts = append(parts, TemplatePart{Placeholder: PlaceholderUUID})
			rest = rest[len("{{"+PlaceholderUUID+"}}"):]
		case strings.HasPrefix(rest, "{{"+PlaceholderSeq+"}}"):
			parts = append(parts, TemplatePart{Placeholder: PlaceholderSeq})
			rest = rest[len("{{"+PlaceholderSeq+"}}"):]
		case isExtract:
			parts = append(parts, TemplatePart{Extract: name})
			rest = rest[size:]
		default:
			if taken, takeSize, isTake := takeAt(rest); isTake {
				parts = append(parts, TemplatePart{Extract: taken})
				rest = rest[takeSize:]

				continue
			}

			if gen, genSize, isGen := generatorAt(rest); isGen {
				parts = append(parts, gen)
				rest = rest[genSize:]

				continue
			}

			if end := strings.Index(rest[2:], "}}"); end >= 0 {
				return nil, rest[:end+4]
			}

			return nil, rest
		}
	}

	if rest != "" {
		parts = append(parts, TemplatePart{Text: rest})
	}

	return parts, ""
}

// TemplatesOn says the call's data is a template.
func (c Call) TemplatesOn() bool {
	return c.Templates != nil && *c.Templates
}

// TemplatesOn says the step's data is a template: templates: true was written.
func (s Step) TemplatesOn() bool {
	return s.Templates != nil && *s.Templates
}

// TemplatePlaceholders are the placeholders the step's data uses, sorted; nil
// when the step's templates are off.
func (s Step) TemplatePlaceholders() []string {
	if !s.TemplatesOn() {
		return nil
	}

	var scan templateScan
	scan.walk("data", s.Data)

	return scan.names()
}

// AllTemplatePlaceholders are the placeholders of the call's data and of the
// data of its templated steps, sorted, each once; nil when the call's templates
// are off.
func (c Call) AllTemplatePlaceholders() []string {
	if !c.TemplatesOn() {
		return nil
	}

	found := map[string]bool{}

	for _, name := range c.TemplatePlaceholders() {
		found[name] = true
	}

	for _, step := range c.Steps {
		for _, name := range step.TemplatePlaceholders() {
			found[name] = true
		}
	}

	if len(found) == 0 {
		return nil
	}

	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}

	sort.Strings(out)

	return out
}

// TemplatePlaceholders are the placeholders the call's data uses, sorted; nil
// when templates are off.
func (c Call) TemplatePlaceholders() []string {
	if !c.TemplatesOn() {
		return nil
	}

	var scan templateScan
	scan.walk("data", c.Data)

	return scan.names()
}

// templateScan is one walk over a call's data. found holds uuid and seq, reads
// the names {{extract.<name>}} reads: those are not placeholders to list.
type templateScan struct {
	found  map[string]bool
	reads  map[string]bool
	braces bool
	errs   []error
}

// readNames are the extract names the walk saw read, sorted.
func (s *templateScan) readNames() []string {
	out := make([]string, 0, len(s.reads))
	for name := range s.reads {
		out = append(out, name)
	}

	sort.Strings(out)

	return out
}

func (s *templateScan) names() []string {
	out := make([]string, 0, len(s.found))
	for name := range s.found {
		out = append(out, name)
	}

	sort.Strings(out)

	if len(out) == 0 {
		return nil
	}

	return out
}

func (s *templateScan) walk(path string, v any) {
	switch x := v.(type) {
	case string:
		s.text(path, x)
	case []any:
		for i, e := range x {
			s.walk(fmt.Sprintf("%s[%d]", path, i), e)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}

		slices.Sort(keys)

		for _, k := range keys {
			if strings.Contains(k, "{{") {
				s.braces = true
				s.errs = append(s.errs, fmt.Errorf("%w: %s has the key %q; a key is a name that does not change "+
					"per request, only a value takes a placeholder", ErrTemplatesKey, path, k))
			}

			s.walk(path+"."+k, x[k])
		}
	}
}

func (s *templateScan) text(path, text string) {
	if !strings.Contains(text, "{{") {
		return
	}

	s.braces = true

	parts, bad := ParseTemplate(text)
	if bad != "" {
		s.errs = append(s.errs, fmt.Errorf("%w: %s has %q; the placeholders are {{%s}}, {{%s}}, {{%s+N}}, {{%s:MIN:MAX}}, "+
			"{{%s:N}}, {{%s}}, {{%s:%s}}, {{%s:%s}} and {{extract.<name>}}, written exactly (no spaces, no other case; "+
			"N from 1, str up to %d characters, seq offset up to 2^62); there is no escape: a literal {{ goes out "+
			"from a call without templates", ErrTemplatesUnknown, path, bad, PlaceholderUUID, PlaceholderSeq, PlaceholderSeq,
			PlaceholderInt, PlaceholderStr, PlaceholderNow, PlaceholderNow, NowUnix, PlaceholderNow, NowUnixMS, MaxStrLen))

		return
	}

	if s.found == nil {
		s.found = map[string]bool{}
	}
	if s.reads == nil {
		s.reads = map[string]bool{}
	}

	for _, p := range parts {
		switch {
		case p.Placeholder != "":
			s.found[p.Placeholder] = true
		case p.Extract != "":
			s.reads[p.Extract] = true
		}
	}
}

// validateTemplates checks a call that asks for templates: they work with data
// only, and the data must use a placeholder, spelled as the list above. The data
// of a step with templates: true counts: a call may be templated for the sake of
// its steps.
func (c Call) validateTemplates() []error {
	if !c.TemplatesOn() {
		return nil
	}
	if c.RawDataset != nil {
		return []error{fmt.Errorf("%w: templates: true with a dataset; the records of a file are not templated", ErrTemplatesWithDataset)}
	}

	var scan templateScan
	scan.walk("data", c.Data)

	if !scan.braces && !c.stepsHaveBraces() {
		return []error{fmt.Errorf("%w: templates: true changes nothing; put {{%s}} or {{%s}} into a string of data, "+
			"or of a step with templates: true, or remove the key", ErrTemplatesNoPlaceholders, PlaceholderUUID, PlaceholderSeq)}
	}

	if c.Flow == nil {
		scan.errs = append(scan.errs, scan.refuseTake("data")...)
	}

	// The reads of a scenario are checked with its steps (validateExtract).
	if c.RawSteps == nil {
		scan.errs = append(scan.errs, scan.refuseExtract("data")...)
	}

	return scan.errs
}

// refuseTake is an error for each {{take.<name>.<field>}} the walk saw: it
// reads a record a part of a flow took, and only a part has one.
func (s *templateScan) refuseTake(path string) []error {
	var errs []error

	for _, name := range s.readNames() {
		if strings.Contains(name, ".") {
			errs = append(errs, fmt.Errorf("%w: %s has {{take.%s}}, which only a part of a flow can read", ErrTemplatesUnknown, path, name))
		}
	}

	return errs
}

// refuseExtract is an error for each {{extract.<name>}} the walk saw: it reads
// the reply of an earlier step of a scenario, and a call without steps has none.
func (s *templateScan) refuseExtract(path string) []error {
	var errs []error

	for _, name := range s.readNames() {
		if !strings.Contains(name, ".") {
			errs = append(errs, fmt.Errorf("%w: %s has {{extract.%s}}, which only a later step of a scenario can read", ErrTemplatesUnknown, path, name))
		}
	}

	return errs
}

// stepsHaveBraces says some step with templates: true has braces in its data.
func (c Call) stepsHaveBraces() bool {
	for _, step := range c.Steps {
		if !step.TemplatesOn() {
			continue
		}

		var scan templateScan
		scan.walk("data", step.Data)

		if scan.braces {
			return true
		}
	}

	return false
}

// validateStepTemplates checks the templates of one step by its path: a step
// takes them only from a call that has them (2a), uses a placeholder of its own
// (2e) spelled right (2b), and braces in a step that left the key out are
// refused, for a templated call (2d). templates: false sends the braces as text.
func (c Call) validateStepTemplates(step string, s Step) []error {
	switch {
	case s.Templates != nil && !*s.Templates:
		return nil
	case s.Templates == nil && !c.TemplatesOn():
		return nil
	}

	if s.TemplatesOn() && !c.TemplatesOn() {
		return []error{fmt.Errorf("%w: %s: a step's templates need templates: true on the call", ErrScenario, step)}
	}

	var scan templateScan
	scan.walk(step+".data", s.Data)

	if !s.TemplatesOn() {
		if !scan.braces {
			return nil
		}

		return []error{fmt.Errorf("%w: %s: the data has {{ and the call has templates: true; "+
			"set templates: true on the step, or templates: false to send the braces as text", ErrScenario, step)}
	}

	if !scan.braces {
		return []error{fmt.Errorf("%w: %s: templates: true changes nothing; put {{%s}} or {{%s}} into a string of "+
			"the step's data or remove the key", ErrTemplatesNoPlaceholders, step, PlaceholderUUID, PlaceholderSeq)}
	}

	return scan.errs
}
