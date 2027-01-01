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
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// dryRunBodyLimit is how many bytes of a request, a reply or a message the
// screen keeps: the question is whether it works, and a reply of a megabyte
// would carry the other blocks off the screen.
const dryRunBodyLimit = 4096

// DryRunCall is what one call of a dry run left behind.
type DryRunCall struct {
	// Method is "package.Service/Method", as the config wrote it.
	Method string
	// Info decodes the request and the reply; nil for a method reflection
	// did not know, which went out as an empty message.
	Info *descriptor.Method
	// Request is the encoded body that went out.
	Request []byte
	// Record and Records say which record of its file the request is: zero
	// Records for a call without a dataset.
	Record, Records int
	Outcome         engine.Outcome
	// Started is the moment before Send, Returned the one right after it:
	// the latency runs from Started to Outcome.DoneAt, or to Returned when the
	// sender left DoneAt zero.
	Started, Returned time.Time
	// Scenario names the scenario this block is a step of, and Step and Steps
	// say which: step 1 of 3. Empty and zero for a plain call.
	Scenario    string
	Step, Steps int
}

// DryRunPrinter writes a dry run's screen call by call, so that a stop in the
// middle leaves the blocks already printed.
type DryRunPrinter struct {
	W io.Writer
	// Total is the number of calls the run plans.
	Total int
	// Scenarios is how many of the Total calls are scenarios, each run as one
	// iteration of its steps.
	Scenarios int
	// Redact is applied to the target's message and to the reply's JSON before
	// the cut; nil leaves them as they came.
	Redact func(string) string
	// RedactRequestIDs masks a request preview that contains a generated
	// ID, including any overlapping secret spans in the original text.
	RedactRequestIDs func(string) string

	printed int
}

// Header prints the first line.
func (p *DryRunPrinter) Header() {
	switch {
	case p.Scenarios > 0 && p.Scenarios == p.Total && p.Total == 1:
		fmt.Fprintln(p.W, "dry run: 1 call, one iteration, nothing measured")
	case p.Scenarios > 0 && p.Scenarios == p.Total:
		fmt.Fprintf(p.W, "dry run: %d calls, one iteration each, nothing measured\n", p.Total)
	case p.Scenarios > 0:
		fmt.Fprintf(p.W, "dry run: %d calls, one request per plain call and one iteration per scenario, nothing measured\n", p.Total)
	case p.Total == 1:
		fmt.Fprintln(p.W, "dry run: 1 call, one request, nothing measured")
	default:
		fmt.Fprintf(p.W, "dry run: %d calls, one request each, nothing measured\n", p.Total)
	}
}

// Call prints the next block: a plain call, or one step of a scenario. The
// steps of a scenario are one call of the config and share its number.
func (p *DryRunPrinter) Call(call DryRunCall) {
	if call.Scenario == "" || call.Step <= 1 {
		p.printed++
	}

	out := call.Outcome

	var b strings.Builder

	b.WriteString(p.heading(call.Scenario, call.Step, call.Steps, call.Method) + ": " + out.Category.Name() + ", " + out.Code)

	if out.Category != engine.CategorySuccess {
		// The report's words (notes.go): a code the client set is not the target's answer.
		if out.CodeFromTarget {
			b.WriteString(" sent by the target")
		} else {
			b.WriteString(" set by the client")
		}
	}

	// As in a run, a call that got no status has no latency.
	if out.Category != engine.CategoryUnreachable && out.Category != engine.CategoryCutOff {
		done := out.DoneAt
		if done.IsZero() {
			done = call.Returned
		}

		b.WriteString(", " + formatLatency(done.Sub(call.Started)))
	}

	b.WriteString("\n  request")

	if call.Records > 0 {
		fmt.Fprintf(&b, " (record %d of %d)", call.Record, call.Records)
	}

	b.WriteString(": ")

	request := "{}"
	if call.Info != nil {
		var err error
		request, err = dryRunJSON(call.Info, call.Info.Input, call.Request)
		if err != nil {
			request = fmt.Sprintf("%d bytes, not decoded: %v", len(call.Request), err)
		}
	}
	if p.RedactRequestIDs != nil {
		request = p.RedactRequestIDs(request)
	}
	b.WriteString(request)

	b.WriteByte('\n')

	switch {
	case out.Category != engine.CategorySuccess:
		if msg := status.Convert(out.Err).Message(); msg != "" {
			b.WriteString("  message: " + p.shown(msg) + "\n")
		}
		if missed, ok := errors.AsType[engine.ExpectMismatch](out.Err); ok {
			for _, rule := range missed {
				b.WriteString("  expect " + p.shown(rule.Path+" "+rule.Operator) + "\n")
			}
		}
	case call.Info == nil:
		fmt.Fprintf(&b, "  response: %d bytes, not decoded: the method was not checked\n", len(out.Response))
	default:
		text, err := dryRunJSON(call.Info, call.Info.Output, out.Response)
		if err != nil {
			text = fmt.Sprintf("%d bytes, not decoded: %v", len(out.Response), err)
		}

		b.WriteString("  response: " + p.shown(text) + "\n")
	}

	_, _ = io.WriteString(p.W, b.String())
}

// NotReached prints the block of a step the iteration never got to, because an
// earlier step did not succeed.
func (p *DryRunPrinter) NotReached(scenario string, step, steps int, method string) {
	fmt.Fprintf(p.W, "%s: not reached\n", p.heading(scenario, step, steps, method))
}

// heading is the start of a block's first line: the number of the call of the
// total, then for a step of a scenario its name and place, and the method.
func (p *DryRunPrinter) heading(scenario string, step, steps int, method string) string {
	if scenario == "" {
		return fmt.Sprintf("%d/%d %s", p.printed, p.Total, method)
	}

	return fmt.Sprintf("%d/%d scenario %s, step %d of %d, %s", p.printed, p.Total, scenario, step, steps, method)
}

// Metadata prints the metadata line, from the values as the config wrote them.
func (p *DryRunPrinter) Metadata(raw map[string]string) {
	if len(raw) == 0 {
		return
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for i, k := range keys {
		if IsBinaryMetadataKey(k) {
			// A "-bin" header carries bytes, and the mask is all the screen gets:
			// neither the string as written nor what it decodes to.
			keys[i] = k + ": " + BinaryMetadataMask

			continue
		}

		keys[i] = k + ": " + raw[k]
	}

	fmt.Fprintf(p.W, "metadata: %s\n", escapeControls(strings.Join(keys, ", ")))
}

// Printed is the number of blocks printed so far.
func (p *DryRunPrinter) Printed() int {
	return p.printed
}

// shown is text as the screen gets it: the secrets replaced first, then the
// control characters, then the cut, so that no step can leave a piece of what
// the one before took away.
func (p *DryRunPrinter) shown(text string) string {
	if p.Redact != nil {
		text = p.Redact(text)
	}

	text = escapeControls(text)
	if len(text) <= dryRunBodyLimit {
		return text
	}

	cut := dryRunBodyLimit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	for i := cut - 1; i >= 0 && cut-i < 6; i-- {
		if text[i] != '\\' {
			continue
		}

		n := 0
		if i+1 < len(text) && text[i+1] == 'x' {
			n = 4
		} else if i+1 < len(text) && text[i+1] == 'u' {
			n = 6
		}

		if n > 0 && i+n > cut {
			cut = i
		}

		break
	}

	return fmt.Sprintf("%s… (%d bytes in all)", text[:cut], len(text))
}

// escapeControls writes the control characters of text as \xNN and the Unicode
// format characters (Cf) as \uNNNN: the target chooses a message, and a terminal
// acts on an escape sequence in it.
func escapeControls(text string) string {
	isEscaped := func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }
	if !strings.ContainsFunc(text, isEscaped) {
		return text
	}

	var b strings.Builder

	for _, r := range text {
		if unicode.IsControl(r) {
			fmt.Fprintf(&b, `\x%02x`, r)

			continue
		}

		if unicode.Is(unicode.Cf, r) {
			fmt.Fprintf(&b, `\u%04x`, r)

			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}

// dryRunJSON decodes body as a message of desc and prints it as compact JSON in
// the names of the .proto, the way the config is written. An empty body is the
// message with every field at its default.
func dryRunJSON(m *descriptor.Method, desc protoreflect.MessageDescriptor, body []byte) (string, error) {
	msg := dynamicpb.NewMessage(desc)
	if err := proto.Unmarshal(body, msg); err != nil {
		return "", err
	}

	opts := protojson.MarshalOptions{UseProtoNames: true}
	if m.Types != nil {
		// An Any names a type of the files the method came from.
		opts.Resolver = m.Types
	}

	raw, err := opts.Marshal(msg)
	if err != nil {
		return "", err
	}

	// protojson's spacing is not stable on purpose.
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return "", err
	}

	return compact.String(), nil
}

// DryRunRedactor returns the function that replaces, in a string, every
// occurrence of the value of each ${NAME} the metadata substituted with
// ${NAME}, in the raw form of the value and in the form it has inside a JSON
// string. raw is the metadata as the config wrote it; lookup is the
// environment. The value a ${file:PATH} read is replaced the same way by
// ${file:PATH}: files is what the config read, the value only, so the text
// around it in a header (Bearer ) stays.
//
// sent is the metadata as it goes out. Of its "-bin" keys the decoded bytes and
// their Base64, padded or not, are replaced with BinaryMetadataMask: such a value
// is a secret however it was written, a literal in the config included.
//
// The text is read once. Where occurrences overlap — one value inside another,
// or two that share a few characters — the stretch they cover is one piece and
// takes the placeholder of the longest value in it, so that neither the order
// of the variables nor a short value can leave part of a secret. Nothing that
// was put in is searched again.
func DryRunRedactor(raw map[string]string, lookup func(string) (string, bool), files []config.FileValue,
	sent ...map[string]string,
) func(string) string {
	forms := dryRunSecretForms(raw, lookup, files, sent)
	if len(forms) == 0 {
		return func(s string) string { return s }
	}
	return func(s string) string { return redactForms(s, forms, nil) }
}

// DryRunRedactorsWithRequestIDs merges generated ID spans with the ordinary
// credential spans against the same original string. Chaining replacements
// would leave the uncovered part of an overlapping secret visible. A request
// preview without a generated ID is still shown just as before.
func DryRunRedactorsWithRequestIDs(raw map[string]string, lookup func(string) (string, bool), files []config.FileValue,
	find func(string) [][2]int, sent ...map[string]string,
) (response, request func(string) string) {
	forms := dryRunSecretForms(raw, lookup, files, sent)
	if find == nil {
		return func(s string) string { return redactForms(s, forms, nil) }, func(s string) string { return s }
	}
	return func(s string) string {
			return redactForms(s, forms, find(s))
		}, func(s string) string {
			matches := find(s)
			if len(matches) == 0 {
				return s
			}
			return redactForms(s, forms, matches)
		}
}

func dryRunSecretForms(raw map[string]string, lookup func(string) (string, bool), files []config.FileValue,
	sent []map[string]string,
) []secretForm {
	seen := map[string]bool{}

	var names []string

	for _, value := range raw {
		for _, name := range config.SubstitutedEnvNames(value) {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	// A fixed order, so that two variables with one value always give the same name.
	slices.Sort(names)

	var forms []secretForm

	add := func(value, placeholder string) {
		if value == "" {
			return
		}

		forms = append(forms, secretForm{value, placeholder})

		if escaped := jsonEscaped(value); escaped != value {
			forms = append(forms, secretForm{escaped, placeholder})
		}
	}

	for _, name := range names {
		if value, ok := lookup(name); ok {
			add(value, "${"+name+"}")
		}
	}

	for _, f := range files {
		add(f.Value, "${file:"+f.Path+"}")
	}

	// After the names above: of two equal texts the first added wins, and
	// ${NAME} says more than the mask.
	for _, headers := range sent {
		for _, key := range slices.Sorted(maps.Keys(headers)) {
			if value := headers[key]; IsBinaryMetadataKey(key) {
				add(value, BinaryMetadataMask)
				add(base64.StdEncoding.EncodeToString([]byte(value)), BinaryMetadataMask)
				add(base64.RawStdEncoding.EncodeToString([]byte(value)), BinaryMetadataMask)
			}
		}
	}

	return forms
}

// secretForm is a text to hide and what to show in its place.
type secretForm struct{ text, placeholder string }

// jsonEscaped is how a metadata value looks inside a JSON string. Text values
// are printable ASCII, so the quote and the backslash are the whole difference;
// decoded bytes that need other escapes are matched only unescaped.
func jsonEscaped(value string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value)
}

// span is the half-open stretch [from, to) of a string that a form covers.
type span struct {
	from, to int
	form     *secretForm
}

// redactForms replaces the pieces of s that forms cover: see DryRunRedactor.
func redactForms(s string, forms []secretForm, requestIDs [][2]int) string {
	var spans []span

	for i := range forms {
		for at := 0; ; at++ {
			j := strings.Index(s[at:], forms[i].text)
			if j < 0 {
				break
			}

			at += j
			spans = append(spans, span{at, at + len(forms[i].text), &forms[i]})
		}
	}

	// The sender's ID ranges come from this same string. Never search
	// inside a placeholder inserted for another form.
	for _, r := range requestIDs {
		if r[0] < 0 || r[1] > len(s) || r[0] >= r[1] {
			continue
		}
		spans = append(spans, span{r[0], r[1], &secretForm{s[r[0]:r[1]], "[request-id]"}})
	}
	if len(spans) == 0 {
		return s
	}

	slices.SortStableFunc(spans, func(a, b span) int { return a.from - b.from })

	var out strings.Builder

	pos := 0

	for i := 0; i < len(spans); {
		piece := spans[i]
		longest := piece

		j := i + 1
		for ; j < len(spans) && spans[j].from < piece.to; j++ {
			piece.to = max(piece.to, spans[j].to)

			if len(spans[j].form.text) > len(longest.form.text) {
				longest = spans[j]
			}
		}

		out.WriteString(s[pos:piece.from])
		out.WriteString(longest.form.placeholder)

		pos, i = piece.to, j
	}

	out.WriteString(s[pos:])

	return out.String()
}
