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
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// ErrTemplateField is a placeholder in a field it does not fit: of another
// type, or in a number that is not the whole value.
var ErrTemplateField = errors.New("placeholder does not fit the field")

const (
	maxInt32Seq  = math.MaxInt32
	maxUint32Seq = math.MaxUint32
)

// CheckTemplatesFit refuses a run whose plan hands out more requests than the
// field a seq goes into holds, before anything is sent. The count is
// arithmetic over the stages (engine.Stage.Ticks), so a plan of hours costs
// nothing; it counts the requests the call has already handed out in this
// process too. The guard in the engine is the second layer: it stops the run
// before a seq that does not fit is built.
func CheckTemplatesFit(calls []engine.Call) error {
	var errs []error

	for _, call := range calls {
		if call.Template == nil || call.Template.Max == 0 {
			continue
		}

		total := uint64(call.Template.Counter.Handed()) //nolint:gosec // Handed counts Add(1) calls from zero, never negative
		for _, stage := range call.Stages {
			ticks := stage.Ticks()
			if total > math.MaxUint64-ticks {
				total = math.MaxUint64

				break
			}
			total += ticks
		}

		if total > call.Template.Max {
			// A narrow field in a step is named: the call's method is not the one to edit.
			field := "a field"
			if at := call.Template.MaxAt; at != "" {
				field = "a field of " + at // lang:en: an error
			}

			errs = append(errs, fmt.Errorf("%w: %s: the plan hands out %d requests and {{seq}} goes into %s that holds %d; "+
				"shorten the plan, or put {{seq}} into a 64-bit number or a string",
				engine.ErrSeqOverflow, call.Method, total, field, call.Template.Max))
		}
	}

	return errors.Join(errs...)
}

// templatesLine is the line under a templated method in the text report. It
// says what the last seq counts: the requests handed to workers, which the
// report's own counts leave out in the ramp and the warm-up.
func (l ReportLanguage) templatesLine(t *engine.TemplatesReport) string {
	if len(t.Placeholders) == 0 {
		// Only {{extract.<name>}} stand in the data: no placeholder of the engine's.
		return l.format("  data: templated (last seq %d, ramp and warm-up counted)", t.LastSeq)
	}

	return l.format("  data: templated, %s (last seq %d, ramp and warm-up counted)", strings.Join(t.Placeholders, " "), t.LastSeq)
}

func seqOverflowJSON(o *engine.SeqOverflow) *jsonSeqOverflow {
	if o == nil {
		return nil
	}

	return &jsonSeqOverflow{Method: o.Method, Limit: o.Limit}
}

// seqOverflowNote tells why a run ended early when the guard did it.
func (l ReportLanguage) seqOverflowNote(report engine.Report) []string {
	o := report.SeqOverflow
	if o == nil {
		return nil
	}

	field := l.text("its field")
	if o.LimitAt != "" {
		field = l.format("the field of %s", displayMethod(o.LimitAt))
	}

	return []string{l.noteLine("stopped: the next request of %s would carry a {{seq}} above %d, the largest %s\n"+
		"holds, so it was not built (a wrapped number would send a body that is not the one in\n"+
		"the config). Put {{seq}} into a 64-bit number or a string, or run a shorter plan.",
		displayMethod(o.Method), o.Limit, field)}
}

// buildTemplate makes the engine template of a templated call. Its
// placeholders are those of the call and of its templated steps; its limit is
// the call's own, and AttachMethods narrows it with the steps'.
func buildTemplate(method *descriptor.Method, call *config.Call) (*engine.Template, error) {
	// The call's own data reads no extract: it goes out before any reply.
	builder, limit, err := compileTemplate(method, call.Method, call.Data, nil)
	if err != nil {
		return nil, err
	}

	return engine.NewTemplate(call.AllTemplatePlaceholders(), limit, builder.build), nil
}

// compileTemplate makes the body builder of data, the data of a call or of a
// step of the method; name is what the errors call it. The type of each field
// the placeholders stand in comes from the method's descriptor, never from the
// look of the YAML. limit is the largest seq the narrowest number field holds,
// 0 when there is none.
//
// extract is where each {{extract.<name>}} of data reads, by name; a name
// that is not in it was refused where it was declared, and is not refused twice.
//
// The body is made from a message built once from the data, with a few places
// (slots) overwritten per request; the bytes are those of the plain path,
// substitute the text and build the message anew (the reference test).
func compileTemplate(
	method *descriptor.Method, name string, data any, extract map[string]extractPlace,
) (builder *templateBuilder, limit uint64, err error) {
	c := templateCompiler{method: name, extract: extract}
	prepared := c.message(method.Input, data, "data", nil)

	if len(c.errs) > 0 {
		return nil, 0, errors.Join(c.errs...)
	}

	msg, err := requestMessage(method.UnmarshalOptions(), method.Input, prepared)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %s: %w", ErrRequestData, name, err)
	}

	builder = &templateBuilder{msg: msg.ProtoReflect()}
	for _, s := range c.slots {
		bound, err := s.bind(msg.ProtoReflect())
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %s: %w", ErrRequestData, name, err)
		}
		builder.slots = append(builder.slots, bound)
	}

	// A trial: a body that cannot be written fails here, not as an empty request
	// in the middle of a run. Every name holds 0, which any kind a name may
	// go into takes; at least one place, for a name refused elsewhere.
	trial := make([]string, max(len(extract), 1))
	for i := range trial {
		trial[i] = "0"
	}

	if _, err := builder.write(1, trial); err != nil {
		return nil, 0, fmt.Errorf("%w: %s: %w", ErrRequestData, name, err)
	}

	return builder, c.limit, nil
}

// narrowestLimit is the smallest non-zero limit the templated steps of one call
// have, and the step it is in; 0 when no step has one. A plain min would let a
// step with no limit (0) switch the guard of the call off.
type narrowestLimit struct {
	limit uint64
	at    string
}

func (n *narrowestLimit) add(limit uint64, at string) {
	if limit != 0 && (n.limit == 0 || limit < n.limit) {
		n.limit, n.at = limit, at
	}
}

// narrow folds the steps' limit into the template of the call: its own limit
// stays when it is the smaller or the same.
func (n narrowestLimit) narrow(t *engine.Template) {
	if t == nil || n.limit == 0 || (t.Max != 0 && t.Max <= n.limit) {
		return
	}

	t.Max, t.MaxAt = n.limit, n.at
}

type hopMode int

const (
	hopField hopMode = iota // a singular field
	hopIndex                // an element of a repeated field
	hopKey                  // a value of a map field
)

// step is how a value is reached from the message that holds it.
type step struct {
	mode hopMode
	fd   protoreflect.FieldDescriptor
	idx  int
	key  protoreflect.MapKey
}

// partKind is what a part of a text slot is written as.
type partKind uint8

const (
	partText  partKind = iota // the text as it is
	partSeq                   // the seq of the request
	partUUID                  // a uuid of its own
	partValue                 // vals[index], what an earlier step extracted
	partInt                   // a random whole number from min to max
	partStr                   // n random letters and digits
	partNow                   // the time of the request, as text or a number by unit
)

// tplPart is one piece of a text slot; gen holds the arguments of seq (its
// offset), int, str and now.
type tplPart struct {
	kind  partKind
	text  string
	index int
	gen   config.TemplatePart
}

// slot is a place in the message a placeholder stands in: a string made of
// parts; or, with parts nil, a number of kind that takes the whole seq (plus
// offset), or, with fromVal, the whole of vals[val], or, with gen set, a whole
// generated number ({{int:MIN:MAX}}, {{now:unix}}).
type slot struct {
	path    []step
	leaf    step
	parts   []tplPart
	kind    protoreflect.Kind
	fromVal bool
	val     int
	offset  uint64
	gen     *config.TemplatePart
}

type templateCompiler struct {
	method  string
	extract map[string]extractPlace
	slots   []slot
	errs    []error
	// limit is the largest seq the narrowest number field holds; 0 is none.
	limit uint64
}

func (c *templateCompiler) fail(path, format string, args ...any) {
	c.errs = append(c.errs, fmt.Errorf("%w: %s: %s: %s", ErrTemplateField, c.method, path, fmt.Sprintf(format, args...)))
}

// message walks the data of message desc and returns it with a whole {{seq}}
// of a number field replaced by 0 (the slot fills it per request), so that
// the message can be built once. The data itself is not changed.
func (c *templateCompiler) message(desc protoreflect.MessageDescriptor, v any, path string, steps []step) any {
	fields, ok := v.(map[string]any)
	if !ok {
		return c.opaque(path, v)
	}

	out := make(map[string]any, len(fields))
	for key, e := range fields {
		fd := desc.Fields().ByJSONName(key)
		if fd == nil {
			fd = desc.Fields().ByName(protoreflect.Name(key))
		}
		if fd == nil {
			// The message builder names an unknown field; here it takes no placeholder.
			out[key] = c.opaque(path+"."+key, e)

			continue
		}

		out[key] = c.field(fd, e, path+"."+key, steps)
	}

	return out
}

func (c *templateCompiler) field(fd protoreflect.FieldDescriptor, v any, path string, steps []step) any {
	switch {
	case fd.IsMap():
		entries, ok := v.(map[string]any)
		if !ok {
			return c.opaque(path, v)
		}

		out := make(map[string]any, len(entries))
		for key, e := range entries {
			mapKey, ok := parseMapKey(fd.MapKey().Kind(), key)
			if !ok {
				out[key] = c.opaque(path+"."+key, e)

				continue
			}
			out[key] = c.value(fd.MapValue(), e, path+"."+key, steps, step{mode: hopKey, fd: fd, key: mapKey})
		}

		return out
	case fd.IsList():
		items, ok := v.([]any)
		if !ok {
			return c.opaque(path, v)
		}

		out := make([]any, len(items))
		for i, e := range items {
			out[i] = c.value(fd, e, fmt.Sprintf("%s[%d]", path, i), steps, step{mode: hopIndex, fd: fd, idx: i})
		}

		return out
	default:
		return c.value(fd, v, path, steps, step{mode: hopField, fd: fd})
	}
}

// value is one value of kind kfd, reached by at from the message at steps.
func (c *templateCompiler) value(kfd protoreflect.FieldDescriptor, v any, path string, steps []step, at step) any {
	switch kfd.Kind() {
	case protoreflect.StringKind:
		if text, ok := v.(string); ok {
			// Any scalar the extract reads is written as text: no fit to check here.
			if parts, _ := config.ParseTemplate(text); hasPlaceholder(parts) {
				c.slots = append(c.slots, slot{path: steps, leaf: at, parts: c.compileParts(parts)})
			}
		}

		return v
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return c.number(kfd, v, path, steps, at, maxInt32Seq)
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return c.number(kfd, v, path, steps, at, maxUint32Seq)
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return c.number(kfd, v, path, steps, at, 0)
	case protoreflect.MessageKind, protoreflect.GroupKind:
		inner := kfd.Message()
		if strings.HasPrefix(string(inner.FullName()), "google.protobuf.") {
			// A well-known type is written as a string or a number: no place for a part of it.
			return c.opaque(path, v)
		}

		below := make([]step, len(steps)+1)
		copy(below, steps)
		below[len(steps)] = at

		return c.message(inner, v, path, below)
	default:
		return c.opaque(path, v)
	}
}

// number is a value of a number field: only a whole {{seq}} fits, and then it
// is the field's seq of the largest limit (0: 64-bit, none); or a whole
// {{extract.<name>}} of an integer that fits the field.
func (c *templateCompiler) number(kfd protoreflect.FieldDescriptor, v any, path string, steps []step, at step, limit uint64) any {
	text, ok := v.(string)
	if !ok {
		return v
	}

	parts, _ := config.ParseTemplate(text)
	if !hasPlaceholder(parts) {
		return v
	}

	if name := firstExtract(parts); name != "" {
		if len(parts) != 1 {
			c.fail(path, "a %s field takes only a whole %s, not %q", kfd.Kind(), readPlaceholder(name), text) // lang:en: an error

			return v
		}

		src, known := c.extract[name]
		if known {
			if why := extractFit(src.leaf.Kind(), kfd.Kind()); why != "" {
				c.fail(path, "%s is %s", readPlaceholder(name), why)
			}
		}

		// The value is not known before the run: the place holds 0 while the body is built.
		c.slots = append(c.slots, slot{path: steps, leaf: at, kind: kfd.Kind(), fromVal: true, val: src.index})

		return 0
	}

	if len(parts) != 1 {
		c.fail(path, "a %s field takes only a whole placeholder, not %q", kfd.Kind(), text) // lang:en: an error

		return v
	}

	p := parts[0]

	switch {
	case p.Placeholder == config.PlaceholderSeq:
		// The field holds seq+offset, so the offset takes from its room.
		if limit != 0 {
			if p.Offset >= limit {
				c.fail(path, "{{seq+%d}}: the offset leaves no room in a %s field, which holds up to %d", p.Offset, kfd.Kind(), limit) // lang:en: an error

				return v
			}

			limit -= p.Offset
		}

		c.slots = append(c.slots, slot{path: steps, leaf: at, kind: kfd.Kind(), offset: p.Offset})
		if limit != 0 && (c.limit == 0 || limit < c.limit) {
			c.limit = limit
		}
	case p.Placeholder == config.PlaceholderInt && intFits(kfd.Kind(), p.Min, p.Max):
		c.slots = append(c.slots, slot{path: steps, leaf: at, kind: kfd.Kind(), gen: &p})
	case p.Placeholder == config.PlaceholderInt:
		c.fail(path, "{{int:%d:%d}} does not fit a %s field", p.Min, p.Max, kfd.Kind()) // lang:en: an error

		return v
	case p.Placeholder == config.PlaceholderNow && p.Unit != "" && limit == 0:
		c.slots = append(c.slots, slot{path: steps, leaf: at, kind: kfd.Kind(), gen: &p})
	default:
		c.fail(path, "a %s field takes only a whole {{seq}}, {{seq+N}}, {{int:MIN:MAX}} of a range it holds "+ // lang:en: an error
			"or, in a 64-bit field, {{now:unix}} or {{now:unixms}}, not %q", kfd.Kind(), text)

		return v
	}

	return 0
}

// intFits says every number from lo to hi is a value of a number field of kind.
func intFits(kind protoreflect.Kind, lo, hi int64) bool {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return lo >= math.MinInt32 && hi <= math.MaxInt32
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return lo >= 0 && hi <= math.MaxUint32
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return lo >= 0
	default:
		return true
	}
}

// opaque is a value in a place that takes no placeholder: an error if it holds one.
func (c *templateCompiler) opaque(path string, v any) any {
	if containsPlaceholder(v) {
		c.fail(path, "a field of this type takes no placeholder") // lang:en: an error
	}

	return v
}

// hasPlaceholder says parts hold a placeholder of any of the three forms.
func hasPlaceholder(parts []config.TemplatePart) bool {
	for _, p := range parts {
		if p.Placeholder != "" || p.Extract != "" {
			return true
		}
	}

	return false
}

// compileParts is parts as the builder writes them: each {{extract.<name>}} as
// the place of its name in vals. A name that is not known was refused where it
// was declared; its place is 0, and the body is never used.
func (c *templateCompiler) compileParts(parts []config.TemplatePart) []tplPart {
	out := make([]tplPart, len(parts))

	for i, p := range parts {
		switch {
		case p.Extract != "":
			out[i] = tplPart{kind: partValue, index: c.extract[p.Extract].index}
		case p.Placeholder == config.PlaceholderSeq:
			out[i] = tplPart{kind: partSeq, gen: p}
		case p.Placeholder == config.PlaceholderUUID:
			out[i] = tplPart{kind: partUUID}
		case p.Placeholder == config.PlaceholderInt:
			out[i] = tplPart{kind: partInt, gen: p}
		case p.Placeholder == config.PlaceholderStr:
			out[i] = tplPart{kind: partStr, gen: p}
		case p.Placeholder == config.PlaceholderNow:
			out[i] = tplPart{kind: partNow, gen: p}
		default:
			out[i] = tplPart{kind: partText, text: p.Text}
		}
	}

	return out
}

// readPlaceholder is the placeholder that reads name, as the user wrote it: a
// name with a dot is a field of a record a part of a flow took.
func readPlaceholder(name string) string {
	if strings.Contains(name, ".") {
		return config.TakePrefix + name + "}}"
	}

	return config.ExtractPrefix + name + "}}"
}

// firstExtract is the name the first {{extract.<name>}} or
// {{take.<name>.<field>}} in parts reads, "" if none.
func firstExtract(parts []config.TemplatePart) string {
	for _, p := range parts {
		if p.Extract != "" {
			return p.Extract
		}
	}

	return ""
}

func containsPlaceholder(v any) bool {
	switch x := v.(type) {
	case string:
		parts, _ := config.ParseTemplate(x)

		return hasPlaceholder(parts)
	case []any:
		for _, e := range x {
			if containsPlaceholder(e) {
				return true
			}
		}
	case map[string]any:
		for _, e := range x {
			if containsPlaceholder(e) {
				return true
			}
		}
	}

	return false
}

// parseMapKey is the key of a map field as protojson reads it from a JSON name.
func parseMapKey(kind protoreflect.Kind, key string) (protoreflect.MapKey, bool) {
	switch kind {
	case protoreflect.StringKind:
		return protoreflect.ValueOfString(key).MapKey(), true
	case protoreflect.BoolKind:
		b, err := strconv.ParseBool(key)

		return protoreflect.ValueOfBool(b).MapKey(), err == nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, err := strconv.ParseInt(key, 10, 32)

		return protoreflect.ValueOfInt32(int32(n)).MapKey(), err == nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, err := strconv.ParseInt(key, 10, 64)

		return protoreflect.ValueOfInt64(n).MapKey(), err == nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, err := strconv.ParseUint(key, 10, 32)

		return protoreflect.ValueOfUint32(uint32(n)).MapKey(), err == nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := strconv.ParseUint(key, 10, 64)

		return protoreflect.ValueOfUint64(n).MapKey(), err == nil
	default:
		return protoreflect.MapKey{}, false
	}
}

// boundSlot is a slot tied to the one message every request is made in: set
// writes its value into the place.
type boundSlot struct {
	parts   []tplPart
	kind    protoreflect.Kind
	fromVal bool
	val     int
	offset  uint64
	gen     *config.TemplatePart
	set     func(protoreflect.Value)
}

// bind finds the place of the slot in msg once, so that a request does no walk.
func (s slot) bind(msg protoreflect.Message) (boundSlot, error) {
	m := msg

	for _, st := range s.path {
		inner, err := st.message(m)
		if err != nil {
			return boundSlot{}, err
		}
		m = inner
	}

	bound := boundSlot{parts: s.parts, kind: s.kind, fromVal: s.fromVal, val: s.val, offset: s.offset, gen: s.gen}
	leaf := s.leaf

	switch leaf.mode {
	case hopField:
		bound.set = func(v protoreflect.Value) { m.Set(leaf.fd, v) }
	case hopIndex:
		list := m.Mutable(leaf.fd).List()
		if leaf.idx >= list.Len() {
			return boundSlot{}, fmt.Errorf("%s: element %d is not there", leaf.fd.FullName(), leaf.idx)
		}
		bound.set = func(v protoreflect.Value) { list.Set(leaf.idx, v) }
	default:
		entries := m.Mutable(leaf.fd).Map()
		if !entries.Has(leaf.key) {
			return boundSlot{}, fmt.Errorf("%s: key %v is not there", leaf.fd.FullName(), leaf.key)
		}
		bound.set = func(v protoreflect.Value) { entries.Set(leaf.key, v) }
	}

	return bound, nil
}

// message is the message st leads to from m.
func (st step) message(m protoreflect.Message) (protoreflect.Message, error) {
	switch st.mode {
	case hopField:
		return m.Mutable(st.fd).Message(), nil
	case hopIndex:
		list := m.Mutable(st.fd).List()
		if st.idx >= list.Len() {
			return nil, fmt.Errorf("%s: element %d is not there", st.fd.FullName(), st.idx)
		}

		return list.Get(st.idx).Message(), nil
	default:
		entries := m.Mutable(st.fd).Map()
		if !entries.Has(st.key) {
			return nil, fmt.Errorf("%s: key %v is not there", st.fd.FullName(), st.key)
		}

		return entries.Get(st.key).Message(), nil
	}
}

// templateBuilder makes the body of request number seq in one message that is
// rewritten each time; the mutex is for a Template shared by runs.
type templateBuilder struct {
	mu    sync.Mutex
	msg   protoreflect.Message
	slots []boundSlot
	buf   []byte
}

// build is engine.Template.Build: the body of a call, which reads no value
// extracted. A body that cannot be written was caught by the trial of
// compileTemplate, so an error here is not expected.
func (b *templateBuilder) build(seq uint64) []byte {
	return b.buildWith(seq, nil)
}

// buildWith is engine.Step.Build: the body of a step, with the values the
// earlier steps of the iteration extracted.
func (b *templateBuilder) buildWith(seq uint64, vals []string) []byte {
	body, err := b.write(seq, vals)
	if err != nil {
		return nil
	}

	return body
}

func (b *templateBuilder) write(seq uint64, vals []string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for i := range b.slots {
		s := &b.slots[i]

		switch {
		case s.parts != nil:
			s.set(protoreflect.ValueOfString(b.text(s.parts, seq, vals)))
		case s.fromVal:
			// The value is the text of an integer that fits the field (extractFit),
			// as the extract wrote it: a failure here is not expected.
			v, err := numberFromText(s.kind, vals[s.val])
			if err != nil {
				return nil, err
			}

			s.set(v)
		case s.gen != nil:
			s.set(numberOfInt(s.kind, generatedNumber(*s.gen)))
		default:
			s.set(numberOf(s.kind, seq+s.offset))
		}
	}

	return proto.MarshalOptions{Deterministic: true}.Marshal(b.msg.Interface())
}

// text is the parts written out: {{seq}} as the number, each {{uuid}} as a
// value of its own, each {{extract.<name>}} as the value of its name.
func (b *templateBuilder) text(parts []tplPart, seq uint64, vals []string) string {
	buf := b.buf[:0]

	for _, p := range parts {
		switch p.kind {
		case partSeq:
			buf = strconv.AppendUint(buf, seq+p.gen.Offset, 10)
		case partUUID:
			buf = appendUUID(buf)
		case partInt:
			buf = strconv.AppendInt(buf, generatedNumber(p.gen), 10)
		case partStr:
			buf = appendRandomString(buf, p.gen.Len)
		case partNow:
			buf = appendNow(buf, p.gen.Unit)
		case partValue:
			buf = append(buf, vals[p.index]...)
		default:
			buf = append(buf, p.text...)
		}
	}

	b.buf = buf

	return string(buf)
}

// numberFromText is the whole number in text, as a value of a number field of
// kind: the integer an extract wrote, which the check at start let into this field.
func numberFromText(kind protoreflect.Kind, text string) (protoreflect.Value, error) {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, err := strconv.ParseInt(text, 10, 32)

		return protoreflect.ValueOfInt32(int32(n)), err
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, err := strconv.ParseUint(text, 10, 32)

		return protoreflect.ValueOfUint32(uint32(n)), err
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := strconv.ParseUint(text, 10, 64)

		return protoreflect.ValueOfUint64(n), err
	default:
		n, err := strconv.ParseInt(text, 10, 64)

		return protoreflect.ValueOfInt64(n), err
	}
}

// numberOf is seq as a value of a number field of kind. A 32-bit field never
// gets a seq above its width: the check and the engine's guard see to it.
func numberOf(kind protoreflect.Kind, seq uint64) protoreflect.Value {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(int32(seq)) //nolint:gosec // seq <= MaxInt32 by the Template's Max
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(uint32(seq)) //nolint:gosec // seq <= MaxUint32 by the Template's Max
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(seq)
	default:
		return protoreflect.ValueOfInt64(int64(seq)) //nolint:gosec // 2^63 requests are not sent
	}
}

// numberOfInt is n as a value of a number field of kind; the placeholder was
// checked to fit the field (intFits), so no cast loses a digit.
func numberOfInt(kind protoreflect.Kind, n int64) protoreflect.Value {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(int32(n)) //nolint:gosec // intFits checked the range
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(uint32(n)) //nolint:gosec // intFits checked the range
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(uint64(n)) //nolint:gosec // intFits checked n >= 0
	default:
		return protoreflect.ValueOfInt64(n)
	}
}

// generatedNumber is the value of {{int:MIN:MAX}} (uniform, both ends
// included) or of a numeric {{now:...}}. The source is not secret: these are
// values for a request, not keys.
func generatedNumber(p config.TemplatePart) int64 {
	switch {
	case p.Placeholder == config.PlaceholderNow && p.Unit == config.NowUnixMS:
		return time.Now().UnixMilli()
	case p.Placeholder == config.PlaceholderNow:
		return time.Now().Unix()
	}

	span := uint64(p.Max) - uint64(p.Min) + 1 //nolint:gosec // Max >= Min; the wrap to 0 is the whole int64 range, handled below
	if span == 0 {
		return int64(rand.Uint64()) //nolint:gosec // not a secret; any 64 bits are a value of the whole range
	}

	return int64(uint64(p.Min) + rand.Uint64N(span)) //nolint:gosec // not a secret; the sum wraps back into [Min, Max]
}

const alphanumeric = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// appendRandomString writes n characters of a-z, A-Z, 0-9.
func appendRandomString(dst []byte, n int) []byte {
	for range n {
		dst = append(dst, alphanumeric[rand.IntN(len(alphanumeric))]) //nolint:gosec // not a secret
	}

	return dst
}

// appendNow writes the time of the request in UTC: RFC 3339 to the second, or
// the whole unix seconds or milliseconds.
func appendNow(dst []byte, unit string) []byte {
	now := time.Now()

	switch unit {
	case config.NowUnix:
		return strconv.AppendInt(dst, now.Unix(), 10)
	case config.NowUnixMS:
		return strconv.AppendInt(dst, now.UnixMilli(), 10)
	default:
		return now.UTC().AppendFormat(dst, time.RFC3339)
	}
}

// appendUUID writes a random version 4 uuid, lower case, 36 characters. The
// source is not secret: a uuid here is a unique value in a request, and 122
// random bits of the runtime's generator do for that.
func appendUUID(dst []byte) []byte {
	var raw [16]byte

	binary.BigEndian.PutUint64(raw[:8], rand.Uint64()) //nolint:gosec // not a secret
	binary.BigEndian.PutUint64(raw[8:], rand.Uint64()) //nolint:gosec // not a secret
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80

	var text [36]byte

	hex.Encode(text[0:8], raw[0:4])
	text[8] = '-'
	hex.Encode(text[9:13], raw[4:6])
	text[13] = '-'
	hex.Encode(text[14:18], raw[6:8])
	text[18] = '-'
	hex.Encode(text[19:23], raw[8:10])
	text[23] = '-'
	hex.Encode(text[24:36], raw[10:16])

	return append(dst, text[:]...)
}
