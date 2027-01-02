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
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jhump/protoreflect/grpcreflect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	ErrReflectionUnsupported = errors.New("server reflection is not enabled on the target")
	ErrMethodNotFound        = errors.New("method not found on the target")
	ErrStreamingUnsupported  = errors.New("only unary methods are supported")
	ErrMalformedMethod       = errors.New(`method must look like "package.Service/Method"`)
)

// Method is one unary method found by a Resolver. Path is its gRPC path,
// "/package.Service/Method".
type Method struct {
	Path   string
	Input  protoreflect.MessageDescriptor
	Output protoreflect.MessageDescriptor
	// Types finds the message types a payload may name, such as the @type of an
	// Any. Nil means protojson's default, the process's global registry.
	Types Types
}

// UnmarshalOptions are the protojson options a payload for the method is read
// with: the method's own types where it has them, so an Any names a type of
// the same files the method came from.
func (m *Method) UnmarshalOptions() protojson.UnmarshalOptions {
	if m.Types == nil {
		return protojson.UnmarshalOptions{}
	}

	return protojson.UnmarshalOptions{Resolver: m.Types}
}

// Resolver finds methods by name, "package.Service/Method". ReflectionResolver
// asks the target; FileResolver reads .proto files or a protoset.
type Resolver interface {
	Resolve(ctx context.Context, method string) (*Method, error)
	ResolveAll(ctx context.Context, methods []string) (map[string]*Method, error)
}

// ReflectionResolver is a Resolver that asks the target through gRPC server
// reflection.
type ReflectionResolver struct {
	conn grpc.ClientConnInterface
}

// NewReflectionResolver returns a ReflectionResolver that reflects over cc.
func NewReflectionResolver(cc grpc.ClientConnInterface) *ReflectionResolver {
	return &ReflectionResolver{conn: cc}
}

// Resolve finds one method, "package.Service/Method", on the target. It talks
// to the server, so it belongs in startup, not on the hot path.
func (r *ReflectionResolver) Resolve(ctx context.Context, method string) (*Method, error) {
	resolved, err := r.ResolveAll(ctx, []string{method})
	if err != nil {
		return nil, err
	}

	return resolved[method], nil
}

// ResolveAll finds every method asked for, keyed by the name given, or fails on
// the first that is not there. One reflection stream serves every method, so
// methods of the same service cost a single round trip and a single registry.
func (r *ReflectionResolver) ResolveAll(ctx context.Context, methods []string) (map[string]*Method, error) {
	client := grpcreflect.NewClientAuto(ctx, r.conn)
	defer client.Reset()

	resolved := make(map[string]*Method, len(methods))
	for _, method := range methods {
		if _, done := resolved[method]; done {
			continue
		}

		m, err := resolveOne(client, method)
		if err != nil {
			return nil, err
		}

		resolved[method] = m
	}

	return resolved, nil
}

func resolveOne(client *grpcreflect.Client, method string) (*Method, error) {
	service, name, err := splitMethod(method)
	if err != nil {
		return nil, err
	}

	sd, err := client.ResolveService(service)
	if err != nil {
		return nil, resolveError(err, service)
	}

	md := sd.FindMethodByName(name)
	if md == nil {
		return nil, fmt.Errorf("%w: %s", ErrMethodNotFound, method)
	}

	if md.IsClientStreaming() || md.IsServerStreaming() {
		return nil, streamingError(method, md.IsClientStreaming(), md.IsServerStreaming())
	}

	unwrapped := md.UnwrapMethod()

	return &Method{
		Path:   "/" + method,
		Input:  unwrapped.Input(),
		Output: unwrapped.Output(),
	}, nil
}

// streamingError names the method and its kind before any load starts. The
// sentence is not localized: the link always points to the English page.
func streamingError(method string, client, server bool) error {
	kind := "server-streaming"
	switch {
	case client && server:
		kind = "bidirectional-streaming"
	case client:
		kind = "client-streaming"
	}

	return &streamingRefusal{method: method, kind: kind}
}

// streamingRefusal carries the sentence the CLI prints and wraps the sentinel
// callers match with errors.Is.
type streamingRefusal struct {
	method, kind string
}

func (e *streamingRefusal) Error() string {
	return fmt.Sprintf("%s is a %s method: streaming calls are not supported yet; "+
		"only unary methods can be loaded (see https://github.com/yhgrwav/leettest/blob/main/docs/en/limitations.md)",
		e.method, e.kind)
}

func (e *streamingRefusal) Unwrap() error { return ErrStreamingUnsupported }

func splitMethod(method string) (service, name string, err error) {
	service, name, found := strings.Cut(method, "/")
	if !found || service == "" || name == "" || strings.Contains(name, "/") {
		return "", "", fmt.Errorf("%w: got %q", ErrMalformedMethod, method)
	}

	if !strings.Contains(service, ".") {
		return "", "", fmt.Errorf("%w: service %q has no package", ErrMalformedMethod, method)
	}

	return service, name, nil
}

// A reflection failure may carry remote text or structured details. Keep its
// code for diagnostics and its cause for errors.Is, but format neither payload.
type reflectionFailure struct {
	cause    error
	category string
}

func (e *reflectionFailure) Error() string { return "server reflection failed: " + e.category }
func (e *reflectionFailure) Unwrap() error { return e.cause }

// Only a failure that originally carried a gRPC status should report one.
type reflectionStatusFailure struct {
	reflectionFailure
	code codes.Code
}

func (e *reflectionStatusFailure) GRPCStatus() *status.Status {
	return status.New(e.code, "server reflection failed")
}

// service, if present, must come from the caller, not from a reflection listing.
func resolveError(err error, service string) error {
	st, hasStatus := status.FromError(err)
	switch {
	case st.Code() == codes.Unimplemented:
		return ErrReflectionUnsupported
	case grpcreflect.IsElementNotFoundError(err):
		if service == "" {
			return ErrMethodNotFound
		}
		return fmt.Errorf("%w: service %s", ErrMethodNotFound, service)
	default:
		failure := reflectionFailure{cause: err, category: st.Code().String()}
		if hasStatus {
			return &reflectionStatusFailure{reflectionFailure: failure, code: st.Code()}
		}
		// Plain context errors have no gRPC status, but their known causes
		// are more useful to the user than the generic Unknown fallback.
		switch {
		case errors.Is(err, context.Canceled):
			failure.category = "context canceled"
		case errors.Is(err, context.DeadlineExceeded):
			failure.category = "context deadline exceeded"
		}
		return &failure
	}
}

// ListMethods returns the unary methods the target serves, "package.Service/Method",
// sorted. Streaming methods are left out, the reflection service with them.
func (r *ReflectionResolver) ListMethods(ctx context.Context) ([]string, error) {
	client := grpcreflect.NewClientAuto(ctx, r.conn)
	defer client.Reset()

	services, err := client.ListServices()
	if err != nil {
		return nil, resolveError(err, "")
	}

	var methods []string
	for _, service := range services {
		sd, err := client.ResolveService(service)
		if err != nil {
			return nil, resolveError(err, "")
		}

		for _, md := range sd.GetMethods() {
			if !md.IsClientStreaming() && !md.IsServerStreaming() {
				methods = append(methods, service+"/"+md.GetName())
			}
		}
	}

	slices.Sort(methods)

	return methods, nil
}
