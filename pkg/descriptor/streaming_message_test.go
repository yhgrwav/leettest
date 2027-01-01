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

package descriptor_test

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/yhgrwav/leettest/pkg/descriptor"
)

const streamProto = `syntax = "proto3";
package st.v1;
message Req {}
message Resp {}
service Svc {
  rpc Unary(Req) returns (Resp);
  rpc Client(Req) returns (stream Resp);
  rpc Server(stream Req) returns (Resp);
  rpc Bidi(stream Req) returns (stream Resp);
}
`

func streamMessage(method, kind string) string {
	return fmt.Sprintf("%s is a %s method: streaming calls are not supported yet; "+
		"only unary methods can be loaded (see https://github.com/yhgrwav/leettest/blob/main/docs/en/limitations.md)",
		method, kind)
}

// Ground: contract — every resolver names the method, its kind and the docs page, byte-identically.
func TestStreamingRefusal_NamesMethodKindAndDocsPage(t *testing.T) {
	dir := tree(t, map[string]string{"st.proto": streamProto})
	protoR := compile(t, dir, []string{"st.proto"}, []string{"."})

	file := &descriptorpb.FileDescriptorProto{
		Name: new("st.proto"), Package: new("st.v1"), Syntax: new("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: new("Req")}, {Name: new("Resp")}},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: new("Svc"),
			Method: []*descriptorpb.MethodDescriptorProto{
				{Name: new("Unary"), InputType: new(".st.v1.Req"), OutputType: new(".st.v1.Resp")},
				{Name: new("Client"), InputType: new(".st.v1.Req"), OutputType: new(".st.v1.Resp"), ServerStreaming: new(true)},
				{Name: new("Server"), InputType: new(".st.v1.Req"), OutputType: new(".st.v1.Resp"), ClientStreaming: new(true)},
				{Name: new("Bidi"), InputType: new(".st.v1.Req"), OutputType: new(".st.v1.Resp"), ClientStreaming: new(true), ServerStreaming: new(true)},
			},
		}},
	}
	setR, err := descriptor.NewProtosetResolver(protoset(t, file))
	if err != nil {
		t.Fatalf("read the set: %v", err)
	}

	for _, c := range []struct{ method, kind string }{
		{"st.v1.Svc/Server", "client-streaming"},
		{"st.v1.Svc/Bidi", "bidirectional-streaming"},
	} {
		want := streamMessage(c.method, c.kind)
		for name, r := range map[string]descriptor.Resolver{"proto": protoR, "protoset": setR} {
			_, err := r.Resolve(t.Context(), c.method)
			if !errors.Is(err, descriptor.ErrStreamingUnsupported) {
				t.Errorf("%s %s: err = %v, want ErrStreamingUnsupported", name, c.method, err)
			}
			if err == nil || err.Error() != want {
				t.Errorf("%s %s: message = %v, want %q", name, c.method, err, want)
			}
		}
	}

	for _, r := range []descriptor.Resolver{protoR, setR} {
		for method, stream := range map[string]bool{"st.v1.Svc/Unary": false, "st.v1.Svc/Client": true} {
			m, err := r.Resolve(t.Context(), method)
			if err != nil || m.ServerStreaming != stream {
				t.Errorf("%s: %v, %v; want ServerStreaming %t", method, m, err, stream)
			}
		}
	}
}

// Ground: contract — reflection refuses with the same sentence as the files.
func TestReflectionStreamingRefusal_MatchesTheFiles(t *testing.T) {
	r := descriptor.NewReflectionResolver(dialTarget(t, true))

	const bidi = "grpc.reflection.v1.ServerReflection/ServerReflectionInfo"
	_, err := r.Resolve(t.Context(), bidi)
	if !errors.Is(err, descriptor.ErrStreamingUnsupported) {
		t.Fatalf("err = %v, want ErrStreamingUnsupported", err)
	}
	if want := streamMessage(bidi, "bidirectional-streaming"); err.Error() != want {
		t.Errorf("message = %q, want %q", err, want)
	}
}
