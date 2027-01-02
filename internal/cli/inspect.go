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
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
)

// inspectLookupTimeout bounds a reflection lookup, as init's does: a wrong
// address must not hold the command up.
const inspectLookupTimeout = 3 * time.Second

// anyFullName is the one type whose payload is not expanded: an Any names its
// content at run time, so the schema cannot say what is inside.
const anyFullName = "google.protobuf.Any"

// inspectFlags collects every -proto and -import-path as given; the source
// check runs once the flags are parsed, so the error is the command's.
type inspectFlags struct {
	configPath  string
	protos      []string
	importPaths []string
	protoset    string
	target      string
	useTLS      bool
	method      string
	methodGiven bool
}

// RunInspect implements `leettest inspect`: it lists a schema's methods or
// prints one method's signature and reachable type definitions. It never
// calls an application method, starts the load engine or writes config.
func RunInspect(ctx context.Context, stdout, stderr io.Writer, args []string) error {
	flags, err := parseInspectFlags(args, stderr)
	if err != nil {
		return err
	}
	if badSource := flags.checkSource(); badSource != nil {
		return badSource
	}

	if flags.configPath != "" {
		return inspectConfigured(ctx, flags, stdout)
	}

	if flags.target != "" {
		conn, dialErr := dialInspect(flags.target, flags.useTLS)
		if dialErr != nil {
			return dialErr
		}
		defer conn.Close()

		lookupCtx, cancel := context.WithTimeout(ctx, inspectLookupTimeout)
		defer cancel()

		return inspectWithConn(lookupCtx, descriptor.NewReflectionResolver(conn), flags.method, flags.methodGiven, stdout)
	}

	resolver, err := inspectFileResolver(flags)
	if err != nil {
		return err
	}

	return inspectFiles(ctx, resolver, flags.method, flags.methodGiven, stdout)
}

// inspectConfigured authenticates one bounded reflection lookup; it doesn't
// start the load engine, refresh credentials, or apply the run's connection pool.
func inspectConfigured(ctx context.Context, f *inspectFlags, stdout io.Writer) error {
	app, err := config.LoadReflectionApp(f.configPath)
	if errors.Is(err, config.ErrProtoSource) {
		return errors.New("inspect: local schema configured; use -proto or -protoset instead of online reflection")
	}
	if err != nil {
		return errors.New("inspect: cannot read the scenario; check the file and its settings")
	}
	opts, err := inspectConnectionOptions(app)
	if err != nil {
		return errors.New("inspect: cannot read connection credentials; check app.ca, app.cert, app.key and app.metadata")
	}
	lookupCtx, cancel := context.WithTimeout(ctx, inspectLookupTimeout)
	defer cancel()
	sender := grpcsender.New(opts)
	defer func() { _ = sender.Close() }()
	if err := sender.Connect(lookupCtx); err != nil {
		if lookupCtx.Err() != nil {
			return lookupCtx.Err()
		}
		return errors.New("inspect: connection failed; check the target and its TLS settings")
	}
	out, err := inspectReflection(lookupCtx, descriptor.NewReflectionResolver(sender.Conn()), f.method, f.methodGiven)
	if err != nil {
		if lookupCtx.Err() != nil {
			return lookupCtx.Err()
		}
		switch status.Code(err) {
		case codes.PermissionDenied, codes.Unauthenticated:
			return errors.New("inspect: reflection access denied; check the credentials and permissions")
		}
		if errors.Is(err, descriptor.ErrReflectionUnsupported) {
			return errors.New("inspect: reflection is unavailable; use -proto or -protoset")
		}
		return errors.New("inspect: schema lookup failed; check reflection access and the method name")
	}
	return flushInspect(stdout, out)
}

// RunInspectWithConn is RunInspect over an already-open connection, so tests
// can point reflection at an in-process server. The connection's own deadline
// governs the lookup; no new one is imposed.
func RunInspectWithConn(ctx context.Context, conn *grpc.ClientConn, stdout, stderr io.Writer, args []string) error {
	flags, err := parseInspectFlags(args, stderr)
	if err != nil {
		return err
	}
	if badSource := flags.checkSource(); badSource != nil {
		return badSource
	}
	if flags.configPath != "" {
		return errors.New("inspect: -c cannot be used with a pre-opened connection")
	}
	if flags.target == "" {
		return errors.New("inspect: -target is required with a connection")
	}

	return inspectWithConn(ctx, descriptor.NewReflectionResolver(conn), flags.method, flags.methodGiven, stdout)
}

// parseInspectFlags reads the flags; help goes to stderr and returns
// flag.ErrHelp, which the caller treats as success.
func parseInspectFlags(args []string, stderr io.Writer) (*inspectFlags, error) {
	flags := flag.NewFlagSet("leettest inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)

	f := &inspectFlags{}
	var configPath configOnly
	flags.Var(&configPath, "c", "a trusted scenario file for online reflection using its target, TLS and headers")
	flags.Func("proto", "a .proto file to read; repeat for several", func(path string) error {
		f.protos = append(f.protos, path)
		return nil
	})
	flags.Func("import-path", "a directory imports are looked up in; repeat for several", func(path string) error {
		f.importPaths = append(f.importPaths, path)
		return nil
	})
	flags.StringVar(&f.protoset, "protoset", "", "a protoset file, as protoc --descriptor_set_out writes")
	flags.StringVar(&f.target, "target", "", "a gRPC target to reflect over")
	flags.BoolVar(&f.useTLS, "tls", false, "use TLS for -target (minimum version 1.2)")
	flags.Func("method", "print one method's signature and types, package.Service/Method", func(name string) error {
		f.method = name
		f.methodGiven = true
		return nil
	})

	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	if configPath.present {
		if configPath.value == "" {
			return nil, errors.New("inspect: -c must name a file")
		}
		var mixed bool
		flags.Visit(func(fl *flag.Flag) {
			if fl.Name != "c" && fl.Name != "method" {
				mixed = true
			}
		})
		if mixed || flags.NArg() != 0 {
			return nil, errors.New("inspect: -c takes only an optional -method")
		}
		f.configPath = configPath.value
	}
	if flags.NArg() > 0 {
		return nil, fmt.Errorf("inspect: unexpected argument %q", flags.Arg(0))
	}

	return f, nil
}

// checkSource enforces exactly one schema source before any I/O: repeated
// -proto (with optional -import-path), or one -protoset, or one -target. Only
// -target accepts -tls. There is no implicit target and no fallback.
func (f *inspectFlags) checkSource() error {
	if f.configPath != "" {
		return nil
	}
	hasProto := len(f.protos) > 0
	hasSet := f.protoset != ""
	hasTarget := f.target != ""

	sources := 0
	for _, has := range []bool{hasProto, hasSet, hasTarget} {
		if has {
			sources++
		}
	}
	if sources == 0 {
		return errors.New("inspect: give one schema source: -proto (repeatable), -protoset, or -target")
	}
	if sources > 1 {
		return errors.New("inspect: give exactly one schema source, not a mix of -proto, -protoset and -target")
	}
	if f.useTLS && !hasTarget {
		return errors.New("inspect: -tls needs -target")
	}
	for _, p := range f.protos {
		if p == "" {
			return errors.New("inspect: -proto needs a file path")
		}
	}

	return nil
}

// dialInspect opens the connection with init's transport policy: insecure by
// default, TLS with a 1.2 floor when asked.
func dialInspect(address string, useTLS bool) (*grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if useTLS {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}

	return grpc.NewClient(address, grpc.WithTransportCredentials(creds))
}

// inspectFileResolver builds the local resolver from the flags.
func inspectFileResolver(f *inspectFlags) (*descriptor.FileResolver, error) {
	if f.protoset != "" {
		raw, err := os.ReadFile(f.protoset)
		if err != nil {
			return nil, fmt.Errorf("inspect: read protoset: %w", err)
		}

		return descriptor.NewProtosetResolver(raw)
	}

	return descriptor.NewProtoResolver(f.protos, f.importPaths)
}

// inspectFiles lists or details from compiled files, reading memory only.
func inspectFiles(_ context.Context, r *descriptor.FileResolver, method string, methodGiven bool, stdout io.Writer) error {
	var out bytes.Buffer
	if !methodGiven {
		renderInspectListing(&out, fileEntries(r))
	} else {
		md, err := r.FindMethod(method)
		if err != nil {
			return err
		}
		renderInspectDetail(&out, md)
	}

	return flushInspect(stdout, out.Bytes())
}

// inspectWithConn lists or details through reflection over an open connection.
func inspectWithConn(ctx context.Context, r *descriptor.ReflectionResolver, method string, methodGiven bool, stdout io.Writer) error {
	out, err := inspectReflection(ctx, r, method, methodGiven)
	if err != nil {
		return err
	}
	return flushInspect(stdout, out)
}

func inspectReflection(ctx context.Context, r *descriptor.ReflectionResolver, method string, methodGiven bool) ([]byte, error) {
	var out bytes.Buffer
	if !methodGiven {
		entries, err := r.ListAllEntries(ctx)
		if err != nil {
			return nil, err
		}
		renderInspectListing(&out, entries)
	} else {
		md, err := r.FindMethod(ctx, method)
		if err != nil {
			return nil, err
		}
		renderInspectDetail(&out, md)
	}

	return out.Bytes(), nil
}

// flushInspect writes the whole result at once, so a failure leaves stdout
// empty rather than half a listing.
func flushInspect(stdout io.Writer, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if _, err := stdout.Write(data); err != nil {
		return fmt.Errorf("inspect: write output: %w", err)
	}

	return nil
}

// fileEntries lists every method of every file the resolver holds, sorted by
// fully qualified name.
func fileEntries(r *descriptor.FileResolver) []descriptor.InspectedMethod {
	var entries []descriptor.InspectedMethod
	for _, f := range r.Files() {
		services := f.Services()
		for i := range services.Len() {
			sd := services.Get(i)
			ms := sd.Methods()
			for j := range ms.Len() {
				md := ms.Get(j)
				entries = append(entries, descriptor.InspectedMethod{
					Name:   string(sd.FullName()) + "/" + string(md.Name()),
					Input:  string(md.Input().FullName()),
					Output: string(md.Output().FullName()),
					Kind:   inspectKind(md),
				})
			}
		}
	}
	slices.SortFunc(entries, func(a, b descriptor.InspectedMethod) int { return strings.Compare(a.Name, b.Name) })

	return entries
}

// renderInspectListing prints one line per method — name, fully qualified
// input and output types, RPC kind — or says the schema has none.
func renderInspectListing(out *bytes.Buffer, entries []descriptor.InspectedMethod) {
	if len(entries) == 0 {
		out.WriteString("no methods found\n")

		return
	}
	for _, e := range entries {
		fmt.Fprintf(out, "%s %s -> %s %s\n", e.Name, e.Input, e.Output, e.Kind)
	}
}

// inspectKind names the RPC kind from the two streaming flags.
func inspectKind(md protoreflect.MethodDescriptor) string {
	switch {
	case md.IsStreamingClient() && md.IsStreamingServer():
		return "bidirectional"
	case md.IsStreamingClient():
		return "client-streaming"
	case md.IsStreamingServer():
		return "server-streaming"
	default:
		return "unary"
	}
}

// renderInspectDetail prints the signature and every reachable type
// definition, each type once, fields by number, enums in declaration order.
func renderInspectDetail(out *bytes.Buffer, md protoreflect.MethodDescriptor) {
	fmt.Fprintf(out, "%s/%s %s -> %s %s\n",
		md.Parent().FullName(), md.Name(),
		md.Input().FullName(), md.Output().FullName(), inspectKind(md))

	w := &inspectWalker{seen: make(map[protoreflect.FullName]bool), defs: make(map[protoreflect.FullName]string)}
	w.walkMessage(md.Input())
	w.walkMessage(md.Output())

	names := make([]protoreflect.FullName, 0, len(w.defs))
	for name := range w.defs {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		out.WriteByte('\n')
		out.WriteString(w.defs[name])
	}
}

// inspectWalker collects type definitions, visiting each full name once so
// cycles and shared types print as references instead of repeating. The first
// visit claims the definition slot: a re-visit returns before overwriting it.
type inspectWalker struct {
	seen map[protoreflect.FullName]bool
	defs map[protoreflect.FullName]string
}

func (w *inspectWalker) walkMessage(md protoreflect.MessageDescriptor) {
	name := md.FullName()
	if w.seen[name] || name == anyFullName || md.IsMapEntry() {
		return
	}
	w.seen[name] = true
	var b strings.Builder
	fmt.Fprintf(&b, "message %s\n", name)

	fields := md.Fields()
	nums := make([]protoreflect.FieldNumber, 0, fields.Len())
	for i := range fields.Len() {
		nums = append(nums, fields.Get(i).Number())
	}
	slices.Sort(nums)
	for _, n := range nums {
		fd := fields.ByNumber(n)
		b.WriteString(inspectFieldLine(fd))
		b.WriteByte('\n')
		if fd.IsMap() {
			w.walkField(fd.MapValue())
		} else {
			w.walkField(fd)
		}
	}

	w.defs[name] = b.String()
}

func (w *inspectWalker) walkEnum(ed protoreflect.EnumDescriptor) {
	name := ed.FullName()
	if w.seen[name] {
		return
	}
	w.seen[name] = true
	var b strings.Builder
	fmt.Fprintf(&b, "enum %s\n", name)
	values := ed.Values()
	for i := range values.Len() {
		v := values.Get(i)
		fmt.Fprintf(&b, "  %s = %d\n", v.Name(), v.Number())
	}

	w.defs[name] = b.String()
}

// walkField follows a field's message or enum type, if it has one.
func (w *inspectWalker) walkField(fd protoreflect.FieldDescriptor) {
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		w.walkMessage(fd.Message())
	case protoreflect.EnumKind:
		w.walkEnum(fd.Enum())
	}
}

// inspectFieldLine renders one field: number, proto name, JSON name, type,
// repetition, requiredness, explicit presence and real oneof membership.
func inspectFieldLine(fd protoreflect.FieldDescriptor) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  %d %s", fd.Number(), fd.Name())
	if json := fd.JSONName(); json != string(fd.Name()) {
		fmt.Fprintf(&b, " (json %s)", json)
	}
	b.WriteString(" ")
	b.WriteString(inspectFieldType(fd))

	if fd.IsList() && !fd.IsMap() {
		b.WriteString(" repeated")
	}
	if fd.HasOptionalKeyword() {
		b.WriteString(" optional")
	} else if fd.HasPresence() && !fd.IsList() && !fd.IsMap() {
		b.WriteString(" presence")
	}
	if oo := fd.ContainingOneof(); oo != nil && !oo.IsSynthetic() {
		fmt.Fprintf(&b, " oneof %s", oo.Name())
	}
	if ref := inspectReference(fd); ref != "" {
		fmt.Fprintf(&b, " -> %s", ref)
	}

	return b.String()
}

// inspectReference names the type a message or enum field points at, so a
// cycle or a shared type reads as a reference to its definition. A map's
// synthetic entry is not a type the schema declares, so it gets no reference.
func inspectReference(fd protoreflect.FieldDescriptor) string {
	if fd.IsMap() {
		return ""
	}
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return string(fd.Message().FullName())
	case protoreflect.EnumKind:
		return string(fd.Enum().FullName())
	default:
		return ""
	}
}

// inspectFieldType is the field's type: a map as key/value types, a message or
// enum by full name, a scalar by its proto name.
func inspectFieldType(fd protoreflect.FieldDescriptor) string {
	if fd.IsMap() {
		return fmt.Sprintf("map<%s, %s>", inspectScalarType(fd.MapKey()), inspectScalarType(fd.MapValue()))
	}

	return inspectScalarType(fd)
}

func inspectScalarType(fd protoreflect.FieldDescriptor) string {
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return string(fd.Message().FullName())
	case protoreflect.EnumKind:
		return string(fd.Enum().FullName())
	default:
		return fd.Kind().String()
	}
}
