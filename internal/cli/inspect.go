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
	"context"
	"io"

	"google.golang.org/grpc"
)

// RunInspect implements `leettest inspect`: it lists a schema's methods or
// prints one method's signature and reachable type definitions. It never
// calls an application method, starts the load engine or writes config.
func RunInspect(_ context.Context, _, _ io.Writer, _ []string) error {
	return nil
}

// RunInspectWithConn is RunInspect over an already-open connection, so tests
// can point reflection at an in-process server.
func RunInspectWithConn(_ context.Context, _ *grpc.ClientConn, _, _ io.Writer, _ []string) error {
	return nil
}