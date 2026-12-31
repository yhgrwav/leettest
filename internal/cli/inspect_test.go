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

package cli_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/test/stand"
)

// inspectTree writes files (name relative to the returned directory, content)
// into a fresh directory. Names use forward slashes.
func inspectTree(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

// inspectAt is a path under dir, in the form the OS writes it.
func inspectAt(dir string, names ...string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = filepath.Join(dir, filepath.FromSlash(n))
	}

	return out
}

// runInspect runs leettest inspect over args and returns stdout, stderr and
// the error the command would exit on.
func runInspect(ctx context.Context, t *testing.T, args ...string) (out, errOut string, err error) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	err = cli.RunInspect(ctx, &stdout, &stderr, args)

	return stdout.String(), stderr.String(), err
}

// inspectStand starts the reference stand on an in-process listener and
// returns its address and a dial option pointing at it. The stand's arrival
// counter proves inspection never calls an application method.
func inspectStand(t *testing.T, withReflection bool) (*stand.Stand, string, grpc.DialOption) {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	var s *stand.Stand
	if withReflection {
		s = stand.StartOn(lis, nil)
	} else {
		s = stand.StartBareOn(lis, nil)
	}
	t.Cleanup(s.Stop)

	return s, "passthrough:///bufnet", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return lis.DialContext(ctx)
	})
}

// inspectDial opens a client connection to the stand behind opts.
func inspectDial(t *testing.T, address string, opts ...grpc.DialOption) *grpc.ClientConn {
	t.Helper()

	opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	conn, err := grpc.NewClient(address, opts...)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// --- exactly one source ------------------------------------------------------

// Ground: contract — the command takes one schema source, never a mix.
func TestInspect_RequiresExactlyOneSource(t *testing.T) {
	dir := inspectTree(t, map[string]string{"a.proto": `syntax = "proto3"; package a.v1;`})
	set := inspectProtosetBytes(t, "a.proto")

	cases := map[string][]string{
		"no source":            {},
		"proto and protoset":   {"-proto", inspectAt(dir, "a.proto")[0], "-protoset", set},
		"proto and target":     {"-proto", inspectAt(dir, "a.proto")[0], "-target", "127.0.0.1:1"},
		"protoset and target":  {"-protoset", set, "-target", "127.0.0.1:1"},
		"all three":            {"-proto", inspectAt(dir, "a.proto")[0], "-protoset", set, "-target", "127.0.0.1:1"},
		"tls without target":   {"-proto", inspectAt(dir, "a.proto")[0], "-tls"},
		"tls with protoset":    {"-protoset", set, "-tls"},
		"empty proto value":    {"-proto", ""},
		"empty protoset value": {"-protoset", ""},
		"empty target value":   {"-target", ""},
		"positional argument":  {"staging"},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			stdout, _, err := runInspect(t.Context(), t, args...)
			if err == nil {
				t.Fatalf("args %v: err = nil, want a refusal", args)
			}
			if stdout != "" {
				t.Errorf("args %v: stdout = %q, want empty on a refusal", args, stdout)
			}
		})
	}
}

// Ground: boundary — a missing -proto file is refused before any reflection
// could be tried: no implicit target, no fallback.
func TestInspect_MissingProtoFileIsAnErrorWithEmptyStdout(t *testing.T) {
	dir := t.TempDir()
	stdout, _, err := runInspect(t.Context(), t, "-proto", filepath.Join(dir, "absent.proto"), "-import-path", dir)
	if err == nil {
		t.Fatal("err = nil, want a compile/read error")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// --- listing -----------------------------------------------------------------

const inspectShapesProto = `syntax = "proto3";
package shapes.v1;
message Req { string id = 1; }
message Resp { string name = 1; }
service Shapes {
  rpc Unary(Req) returns (Resp);
  rpc ServerStream(Req) returns (stream Resp);
  rpc ClientStream(stream Req) returns (Resp);
  rpc Bidi(stream Req) returns (stream Resp);
}
`

const inspectDepProto = `syntax = "proto3";
package dep.v1;
message DepReq { string id = 1; }
message DepResp { string name = 1; }
service DepService { rpc DepUnary(DepReq) returns (DepResp); }
`

const inspectEntryProto = `syntax = "proto3";
package entry.v1;
import "dep.proto";
message EntryReq { dep.v1.DepReq inner = 1; }
message EntryResp {}
service EntryService { rpc EntryUnary(EntryReq) returns (EntryResp); }
`

// Ground: contract — every RPC kind is listed once, lexically, with fully
// qualified types; services of imported files are listed too.
func TestInspect_ListsEveryKindOnceInLexicalOrder(t *testing.T) {
	dir := inspectTree(t, map[string]string{
		"shapes.proto": inspectShapesProto,
		"entry.proto":  inspectEntryProto,
		"dep.proto":    inspectDepProto,
	})

	stdout, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "entry.proto")[0],
		"-proto", inspectAt(dir, "shapes.proto")[0],
		"-import-path", dir)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}

	want := []string{
		"dep.v1.DepService/DepUnary dep.v1.DepReq -> dep.v1.DepResp unary",
		"entry.v1.EntryService/EntryUnary entry.v1.EntryReq -> entry.v1.EntryResp unary",
		"shapes.v1.Shapes/Bidi shapes.v1.Req -> shapes.v1.Resp bidirectional",
		"shapes.v1.Shapes/ClientStream shapes.v1.Req -> shapes.v1.Resp client-streaming",
		"shapes.v1.Shapes/ServerStream shapes.v1.Req -> shapes.v1.Resp server-streaming",
		"shapes.v1.Shapes/Unary shapes.v1.Req -> shapes.v1.Resp unary",
	}
	got := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(got) != len(want) {
		t.Fatalf("stdout = %q, want %d lines", stdout, len(want))
	}
	for i, line := range want {
		if got[i] != line {
			t.Errorf("line %d = %q, want %q", i, got[i], line)
		}
	}
}

// Ground: contract — the order the files are given in does not change the
// listing.
func TestInspect_ShuffledFileOrderGivesTheSameListing(t *testing.T) {
	dir := inspectTree(t, map[string]string{
		"shapes.proto": inspectShapesProto,
		"entry.proto":  inspectEntryProto,
		"dep.proto":    inspectDepProto,
	})

	first, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "entry.proto")[0],
		"-proto", inspectAt(dir, "shapes.proto")[0],
		"-import-path", dir)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	second, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "shapes.proto")[0],
		"-proto", inspectAt(dir, "entry.proto")[0],
		"-import-path", dir)
	if err != nil {
		t.Fatalf("inspect shuffled: %v", err)
	}
	if first != second {
		t.Errorf("shuffled order changed the listing:\n%s\n---\n%s", first, second)
	}
}

// Ground: boundary — a schema with messages but no services says so instead
// of printing nothing.
func TestInspect_EmptyInventorySaysNoMethodsFound(t *testing.T) {
	dir := inspectTree(t, map[string]string{"empty.proto": `syntax = "proto3";
package empty.v1;
message Nothing { string id = 1; }
`})

	stdout, _, err := runInspect(t.Context(), t, "-proto", inspectAt(dir, "empty.proto")[0], "-import-path", dir)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if strings.TrimSpace(stdout) != "no methods found" {
		t.Errorf("stdout = %q, want \"no methods found\"", stdout)
	}
}

// --- protoset ----------------------------------------------------------------

// inspectProtosetBytes builds a one-file protoset holding a service, as
// protoc --include_imports writes it.
func inspectProtosetBytes(t *testing.T, name string) string {
	t.Helper()

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String(name),
		Package: proto.String("set.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Req"), Field: []*descriptorpb.FieldDescriptorProto{{
				Name: proto.String("id"), Number: proto.Int32(1),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			}}},
			{Name: proto.String("Resp")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("SetService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:       proto.String("Do"),
				InputType:  proto.String(".set.v1.Req"),
				OutputType: proto.String(".set.v1.Resp"),
			}},
		}},
	}
	raw, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}})
	if err != nil {
		t.Fatalf("marshal set: %v", err)
	}
	path := filepath.Join(t.TempDir(), "schema.protoset")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write set: %v", err)
	}

	return path
}

// Ground: contract — a protoset lists its methods like the files do.
func TestInspect_ProtosetListsItsMethods(t *testing.T) {
	set := inspectProtosetBytes(t, "set.proto")

	stdout, _, err := runInspect(t.Context(), t, "-protoset", set)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if want := "set.v1.SetService/Do set.v1.Req -> set.v1.Resp unary"; strings.TrimSpace(stdout) != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// Ground: contract — a set built without --include_imports is refused, naming
// the missing file.
func TestInspect_ProtosetMissingDependencyIsAnError(t *testing.T) {
	dep := &descriptorpb.FileDescriptorProto{
		Name: proto.String("main.proto"), Package: proto.String("main.v1"), Syntax: proto.String("proto3"),
		Dependency: []string{"dep.proto"},
	}
	raw, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{dep}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(t.TempDir(), "partial.protoset")
	if writeErr := os.WriteFile(path, raw, 0o600); writeErr != nil {
		t.Fatalf("write: %v", writeErr)
	}

	stdout, _, err := runInspect(t.Context(), t, "-protoset", path)
	if !errors.Is(err, descriptor.ErrMissingDependency) {
		t.Fatalf("err = %v, want ErrMissingDependency", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// --- reflection --------------------------------------------------------------

// Ground: contract — remote mode lists the advertised services through
// reflection only, leaving the reflection services themselves out, and never
// calls an application method.
func TestInspect_ReflectionListsAdvertisedServicesOnly(t *testing.T) {
	s, address, dial := inspectStand(t, true)
	conn := inspectDial(t, address, dial)

	var stdout, stderr bytes.Buffer
	err := cli.RunInspectWithConn(t.Context(), conn, &stdout, &stderr, []string{"-target", address})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}

	out := stdout.String()
	for _, want := range []string{
		"wallet.v1.WalletService/GetBalance wallet.v1.GetBalanceRequest -> wallet.v1.Balance unary",
		"wallet.v1.WalletService/Transfer wallet.v1.TransferRequest -> wallet.v1.TransferReply unary",
		"grpc.health.v1.Health/Check grpc.health.v1.HealthCheckRequest -> grpc.health.v1.HealthCheckResponse unary",
		"grpc.health.v1.Health/Watch grpc.health.v1.HealthCheckRequest -> grpc.health.v1.HealthCheckResponse server-streaming",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "grpc.reflection.v1.ServerReflection") || strings.Contains(out, "grpc.reflection.v1alpha.ServerReflection") {
		t.Errorf("stdout lists a reflection service:\n%s", out)
	}
	if n := len(s.Arrivals()); n != 0 {
		t.Errorf("the stand saw %d application calls, want 0", n)
	}
}

// Ground: contract — a target without reflection is refused with a diagnostic
// and empty stdout, not a fallback to files.
func TestInspect_ReflectionUnavailableIsAnError(t *testing.T) {
	_, address, dial := inspectStand(t, false)
	conn := inspectDial(t, address, dial)

	var stdout, stderr bytes.Buffer
	err := cli.RunInspectWithConn(t.Context(), conn, &stdout, &stderr, []string{"-target", address})
	if !errors.Is(err, descriptor.ErrReflectionUnsupported) {
		t.Fatalf("err = %v, want ErrReflectionUnsupported", err)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

// silentConn accepts every write and never answers, standing in for a target
// that takes the connection but never replies to reflection.
type silentConn struct{ closed chan struct{} }

func (c *silentConn) Read([]byte) (int, error) {
	<-c.closed

	return 0, io.EOF
}

func (c *silentConn) Write(b []byte) (int, error) { return len(b), nil }
func (c *silentConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}

	return nil
}
func (c *silentConn) LocalAddr() net.Addr              { return silentAddr{} }
func (c *silentConn) RemoteAddr() net.Addr             { return silentAddr{} }
func (c *silentConn) SetDeadline(time.Time) error      { return nil }
func (c *silentConn) SetReadDeadline(time.Time) error  { return nil }
func (c *silentConn) SetWriteDeadline(time.Time) error { return nil }

type silentAddr struct{}

func (silentAddr) Network() string { return "silent" }
func (silentAddr) String() string  { return "silent" }

// Ground: boundary — a lookup that outlives the deadline fails instead of
// hanging; stdout stays empty.
func TestInspect_LookupDeadlineFails(t *testing.T) {
	conn := inspectDial(t, "passthrough:///silent", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return &silentConn{closed: make(chan struct{})}, nil
	}))

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	var stdout, stderr bytes.Buffer
	err := cli.RunInspectWithConn(ctx, conn, &stdout, &stderr, []string{"-target", "passthrough:///silent"})
	if err == nil {
		t.Fatal("err = nil, want a deadline error")
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

// --- method detail -----------------------------------------------------------

const inspectDetailProto = `syntax = "proto3";
package detail.v1;
import "google/protobuf/any.proto";

enum Color {
  option allow_alias = true;
  COLOR_UNSPECIFIED = 0;
  RED = 1;
  CRIMSON = 1;
  BLUE = 2;
}

message Node {
  string label = 3;
  Node child = 1;
  repeated Node siblings = 2;
}

message Shared { string tag = 1; }

message Detail {
  map<string, int32> tally = 5;
  optional string nickname = 2;
  oneof pick { string text = 6; int32 count = 7; }
  Color color = 4;
  string user_name = 8 [json_name = "uname"];
  google.protobuf.Any payload = 9;
  Node root = 10;
  Shared shared_a = 11;
  Shared shared_b = 12;
  string plain = 1;
}

message Ack { Shared ack_shared = 1; }

service DetailService { rpc Show(Detail) returns (Ack); }
`

// Ground: contract — the signature and the reachable definitions carry every
// field attribute the spec names, in the orders it fixes.
func TestInspect_MethodPrintsSignatureAndDefinitions(t *testing.T) {
	dir := inspectTree(t, map[string]string{"detail.proto": inspectDetailProto})

	stdout, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "detail.proto")[0], "-import-path", dir,
		"-method", "detail.v1.DetailService/Show")
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}

	for _, want := range []string{
		"detail.v1.DetailService/Show",
		"detail.v1.Detail -> detail.v1.Ack",
		"unary",
		"message detail.v1.Detail",
		"message detail.v1.Ack",
		"message detail.v1.Node",
		"message detail.v1.Shared",
		"enum detail.v1.Color",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}

	// Fields by number, not declaration order: plain (1) precedes nickname (2).
	plain := strings.Index(stdout, "1 plain")
	nickname := strings.Index(stdout, "2 nickname")
	if plain < 0 || nickname < 0 || plain > nickname {
		t.Errorf("fields not sorted by number:\n%s", stdout)
	}

	// JSON name beside the proto name.
	if !strings.Contains(stdout, "user_name") || !strings.Contains(stdout, "uname") {
		t.Errorf("explicit JSON name missing:\n%s", stdout)
	}

	// Map rendered as key/value types, no synthetic entry message.
	if !strings.Contains(stdout, "map<string, int32>") {
		t.Errorf("map not rendered as key/value types:\n%s", stdout)
	}
	if strings.Contains(stdout, "TallyEntry") {
		t.Errorf("synthetic map entry printed:\n%s", stdout)
	}

	// Explicit presence and the real oneof, but no synthetic optional oneof.
	if !strings.Contains(stdout, "optional") {
		t.Errorf("explicit presence missing:\n%s", stdout)
	}
	if !strings.Contains(stdout, "oneof pick") {
		t.Errorf("real oneof membership missing:\n%s", stdout)
	}
	if strings.Contains(stdout, "_nickname") {
		t.Errorf("synthetic optional oneof printed:\n%s", stdout)
	}

	// Enum values in declaration order, aliases included.
	enumAt := strings.Index(stdout, "enum detail.v1.Color")
	if enumAt < 0 {
		t.Fatalf("enum block missing:\n%s", stdout)
	}
	enumBlock := stdout[enumAt:]
	last := -1
	for _, name := range []string{"COLOR_UNSPECIFIED", "RED", "CRIMSON", "BLUE"} {
		i := strings.Index(enumBlock, name)
		if i < 0 {
			t.Fatalf("enum value %s missing:\n%s", name, enumBlock)
		}
		if i < last {
			t.Errorf("enum value %s out of declaration order:\n%s", name, enumBlock)
		}
		last = i
	}

	// Any stops expansion: no guess at its payload types.
	if strings.Contains(stdout, "type_url") || strings.Contains(stdout, "google.protobuf.Any fields") {
		t.Errorf("Any was expanded:\n%s", stdout)
	}

	// Each type once by full name; cycles and shared types as references.
	if n := strings.Count(stdout, "message detail.v1.Node"); n != 1 {
		t.Errorf("Node defined %d times, want 1:\n%s", n, stdout)
	}
	if n := strings.Count(stdout, "message detail.v1.Shared"); n != 1 {
		t.Errorf("Shared defined %d times, want 1:\n%s", n, stdout)
	}
	if !strings.Contains(stdout, "-> detail.v1.Node") && !strings.Contains(stdout, "see detail.v1.Node") {
		t.Errorf("recursive reference missing:\n%s", stdout)
	}

	// No comments, default literals or custom options from the source.
	if strings.Contains(stdout, "json_name =") || strings.Contains(stdout, "[default") {
		t.Errorf("source options leaked into the output:\n%s", stdout)
	}
}

// Ground: contract — an unknown method is refused with empty stdout.
func TestInspect_UnknownMethodIsAnError(t *testing.T) {
	dir := inspectTree(t, map[string]string{"detail.proto": inspectDetailProto})

	stdout, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "detail.proto")[0], "-import-path", dir,
		"-method", "detail.v1.DetailService/Absent")
	if !errors.Is(err, descriptor.ErrMethodNotFound) {
		t.Fatalf("err = %v, want ErrMethodNotFound", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// Ground: boundary — a malformed method name is refused before any lookup.
func TestInspect_MalformedMethodIsAnError(t *testing.T) {
	dir := inspectTree(t, map[string]string{"detail.proto": inspectDetailProto})

	for _, method := range []string{"Show", "detail.v1.DetailService.Show", "/Show", "detail.v1.DetailService/", ""} {
		stdout, _, err := runInspect(t.Context(), t,
			"-proto", inspectAt(dir, "detail.proto")[0], "-import-path", dir,
			"-method", method)
		if !errors.Is(err, descriptor.ErrMalformedMethod) {
			t.Errorf("method %q: err = %v, want ErrMalformedMethod", method, err)
		}
		if stdout != "" {
			t.Errorf("method %q: stdout = %q, want empty", method, stdout)
		}
	}
}

// Ground: contract — a short name that matches no fully qualified method is
// refused, not guessed.
func TestInspect_AmbiguousShortNameIsRefused(t *testing.T) {
	dir := inspectTree(t, map[string]string{"detail.proto": inspectDetailProto})

	stdout, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "detail.proto")[0], "-import-path", dir,
		"-method", "DetailService/Show")
	if err == nil {
		t.Fatal("err = nil, want a refusal of the short name")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// --- output discipline ---------------------------------------------------------

// errWriter fails every write, standing in for a closed pipe.
type errWriter struct{}

var errInspectWrite = errors.New("write failed")

func (errWriter) Write([]byte) (int, error) { return 0, errInspectWrite }

// Ground: contract — a failing writer is an error, not a silent truncation.
func TestInspect_FailingWriterIsAnError(t *testing.T) {
	dir := inspectTree(t, map[string]string{"shapes.proto": inspectShapesProto})

	var stderr bytes.Buffer
	err := cli.RunInspect(t.Context(), errWriter{}, &stderr,
		[]string{"-proto", inspectAt(dir, "shapes.proto")[0], "-import-path", dir})
	if !errors.Is(err, errInspectWrite) {
		t.Fatalf("err = %v, want the writer's error", err)
	}
}

// Ground: signal — a cancelled context ends the lookup with an error and
// empty stdout, the way an interrupt ends the other commands.
func TestInspect_CancelledContextIsAnError(t *testing.T) {
	s, address, dial := inspectStand(t, true)
	conn := inspectDial(t, address, dial)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var stdout, stderr bytes.Buffer
	err := cli.RunInspectWithConn(ctx, conn, &stdout, &stderr, []string{"-target", address})
	if err == nil {
		t.Fatal("err = nil, want a cancellation error")
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if n := len(s.Arrivals()); n != 0 {
		t.Errorf("the stand saw %d application calls, want 0", n)
	}
}

// Ground: contract — the reference stand's GetBalance signature and fields
// match wallet.proto and examples/wallet.protoset, through reflection and
// through the protoset, with no application call.
func TestInspect_ReferenceStandWalletMatchesTheProtoAndProtoset(t *testing.T) {
	s, address, dial := inspectStand(t, true)
	conn := inspectDial(t, address, dial)

	var stdout, stderr bytes.Buffer
	err := cli.RunInspectWithConn(t.Context(), conn, &stdout, &stderr,
		[]string{"-target", address, "-method", "wallet.v1.WalletService/GetBalance"})
	if err != nil {
		t.Fatalf("inspect via reflection: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"wallet.v1.WalletService/GetBalance",
		"wallet.v1.GetBalanceRequest -> wallet.v1.Balance",
		"1 wallet_id",
		"walletId",
		"string",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("reflection output lacks %q:\n%s", want, out)
		}
	}
	if n := len(s.Arrivals()); n != 0 {
		t.Errorf("the stand saw %d application calls, want 0", n)
	}

	// The same signature from the shipped protoset, with no network at all.
	root := repoRoot(t)
	setOut, _, err := runInspect(t.Context(), t,
		"-protoset", filepath.Join(root, "examples", "wallet.protoset"),
		"-method", "wallet.v1.WalletService/GetBalance")
	if err != nil {
		t.Fatalf("inspect via protoset: %v", err)
	}
	for _, want := range []string{
		"wallet.v1.WalletService/GetBalance",
		"wallet.v1.GetBalanceRequest -> wallet.v1.Balance",
		"1 wallet_id",
		"walletId",
	} {
		if !strings.Contains(setOut, want) {
			t.Errorf("protoset output lacks %q:\n%s", want, setOut)
		}
	}

	// And from the .proto file itself.
	protoOut, _, err := runInspect(t.Context(), t,
		"-proto", filepath.Join(root, "test", "stand", "proto", "wallet", "v1", "wallet.proto"),
		"-import-path", filepath.Join(root, "test", "stand", "proto"),
		"-method", "wallet.v1.WalletService/GetBalance")
	if err != nil {
		t.Fatalf("inspect via proto: %v", err)
	}
	if protoOut != setOut {
		t.Errorf("proto and protoset disagree:\n%s\n---\n%s", protoOut, setOut)
	}
}

// repoRoot walks up from the test's working directory to the module root.
func repoRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test directory")
		}
		dir = parent
	}
}

// Ground: contract — local modes work with no network: the stand is bare and
// the two file commands still answer.
func TestInspect_LocalModesWorkWithoutReflection(t *testing.T) {
	s, address, dial := inspectStand(t, false)
	_ = inspectDial(t, address, dial) // prove the stand is reachable but bare

	root := repoRoot(t)
	for _, args := range [][]string{
		{"-protoset", filepath.Join(root, "examples", "wallet.protoset")},
		{"-proto", filepath.Join(root, "test", "stand", "proto", "wallet", "v1", "wallet.proto"),
			"-import-path", filepath.Join(root, "test", "stand", "proto")},
	} {
		stdout, _, err := runInspect(t.Context(), t, args...)
		if err != nil {
			t.Fatalf("args %v: %v", args, err)
		}
		if !strings.Contains(stdout, "wallet.v1.WalletService/GetBalance") {
			t.Errorf("args %v: stdout lacks GetBalance:\n%s", args, stdout)
		}
	}
	if n := len(s.Arrivals()); n != 0 {
		t.Errorf("the stand saw %d application calls, want 0", n)
	}
}

// Ground: contract — a streaming method is inspectable even though the load
// generator only calls unary ones: discovery makes no support promise.
func TestInspect_StreamingMethodIsInspectable(t *testing.T) {
	dir := inspectTree(t, map[string]string{"shapes.proto": inspectShapesProto})

	stdout, _, err := runInspect(t.Context(), t,
		"-proto", inspectAt(dir, "shapes.proto")[0], "-import-path", dir,
		"-method", "shapes.v1.Shapes/ServerStream")
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if !strings.Contains(stdout, "server-streaming") {
		t.Errorf("stdout lacks the RPC kind:\n%s", stdout)
	}
	if !strings.Contains(stdout, "shapes.v1.Req -> shapes.v1.Resp") {
		t.Errorf("stdout lacks the signature:\n%s", stdout)
	}
}

// Ground: contract — help is not an error and prints usage to stderr.
func TestInspect_HelpIsNotAnError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := cli.RunInspect(t.Context(), &stdout, &stderr, []string{"-h"})
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("err = %v, want nil or flag.ErrHelp", err)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty for help", stdout.String())
	}

	usage := stderr.String()
	for _, name := range []string{"-proto ", "-import-path ", "-method "} {
		if !strings.Contains(usage, name) {
			t.Errorf("help omits %s", name)
		}
	}
	if strings.Contains(usage, "panic") {
		t.Errorf("help contains a panic diagnostic:\n%s", usage)
	}
}

var _ io.Writer = errWriter{}
