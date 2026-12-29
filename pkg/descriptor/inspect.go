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

package descriptor

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jhump/protoreflect/grpcreflect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// reflectionServices are the reflection services themselves: a schema listing
// leaves them out, they describe the lookup, not the application.
var reflectionServices = []string{
	"grpc.reflection.v1.ServerReflection",
	"grpc.reflection.v1alpha.ServerReflection",
}

// Files returns every file the resolver holds — the entry files and everything
// they import — sorted by path. It reads memory only and makes no support
// promise about streaming: Resolve keeps rejecting streaming methods for the
// load generator, while a schema inspection may list them.
func (r *FileResolver) Files() []protoreflect.FileDescriptor {
	var files []protoreflect.FileDescriptor
	r.reg.RangeFiles(func(f protoreflect.FileDescriptor) bool {
		files = append(files, f)

		return true
	})
	slices.SortFunc(files, func(a, b protoreflect.FileDescriptor) int {
		if a.Path() < b.Path() {
			return -1
		}
		if a.Path() > b.Path() {
			return 1
		}

		return 0
	})

	return files
}

// FindMethod finds package.Service/Method among the files, streaming included.
// It reads memory only; an unknown name lists what the files do have.
func (r *FileResolver) FindMethod(method string) (protoreflect.MethodDescriptor, error) {
	service, name, err := splitMethod(method)
	if err != nil {
		return nil, err
	}

	var md protoreflect.MethodDescriptor
	if d, err := r.reg.FindDescriptorByName(protoreflect.FullName(service)); err == nil {
		if sd, ok := d.(protoreflect.ServiceDescriptor); ok {
			md = sd.Methods().ByName(protoreflect.Name(name))
		}
	}
	if md == nil {
		return nil, fmt.Errorf("%w: %s; the files have %s", ErrMethodNotFound, method, r.found())
	}

	return md, nil
}

// InspectedMethod is one method a schema inspection lists: its fully qualified
// name, input and output types, and RPC kind. Unlike Method it carries no
// support promise — streaming methods are listed too.
type InspectedMethod struct {
	Name   string
	Input  string
	Output string
	Kind   string
}

// ListAllEntries returns every method the target advertises through
// reflection, streaming included, sorted by fully qualified name. The
// reflection services themselves are left out. It asks the server, so it
// belongs in startup, not on the hot path.
func (r *ReflectionResolver) ListAllEntries(ctx context.Context) ([]InspectedMethod, error) {
	client := grpcreflect.NewClientAuto(ctx, r.conn)
	defer client.Reset()

	services, err := client.ListServices()
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return nil, ErrReflectionUnsupported
		}

		return nil, fmt.Errorf("list services: %w", err)
	}

	var entries []InspectedMethod
	for _, service := range services {
		if slices.Contains(reflectionServices, service) {
			continue
		}

		sd, err := client.ResolveService(service)
		if err != nil {
			return nil, resolveError(err, service)
		}

		for _, md := range sd.GetMethods() {
			unwrapped := md.UnwrapMethod()
			entries = append(entries, InspectedMethod{
				Name:   service + "/" + md.GetName(),
				Input:  string(unwrapped.Input().FullName()),
				Output: string(unwrapped.Output().FullName()),
				Kind:   inspectedKind(unwrapped),
			})
		}
	}

	slices.SortFunc(entries, func(a, b InspectedMethod) int { return strings.Compare(a.Name, b.Name) })

	return entries, nil
}

// inspectedKind names the RPC kind from the two streaming flags.
func inspectedKind(md protoreflect.MethodDescriptor) string {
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

// FindMethod finds one method on the target through reflection, streaming
// included. It asks the server for the service's file and its dependencies,
// then reads the descriptors in memory.
func (r *ReflectionResolver) FindMethod(ctx context.Context, method string) (protoreflect.MethodDescriptor, error) {
	service, name, err := splitMethod(method)
	if err != nil {
		return nil, err
	}

	client := grpcreflect.NewClientAuto(ctx, r.conn)
	defer client.Reset()

	sd, err := client.ResolveService(service)
	if err != nil {
		return nil, resolveError(err, service)
	}

	md := sd.FindMethodByName(name)
	if md == nil {
		return nil, fmt.Errorf("%w: %s", ErrMethodNotFound, method)
	}

	return md.UnwrapMethod(), nil
}
