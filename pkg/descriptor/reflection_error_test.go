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
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Ground: contract - remote prose is not part of a diagnostic; its cause and
// status code remain available to a caller making a programmatic decision.
func TestReflectionDiagnostic(t *testing.T) {
	const detail = "temporary diagnostic text"
	withDetails, err := status.New(codes.ResourceExhausted, detail).WithDetails(wrapperspb.String(detail))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{"refused", status.Error(codes.PermissionDenied, detail), codes.PermissionDenied},
		{"wrapped", fmt.Errorf("%s: %w", detail, status.Error(codes.Unauthenticated, detail)), codes.Unauthenticated},
		{"structured", withDetails.Err(), codes.ResourceExhausted},
		{"plain", errors.New(detail), codes.Unknown},
		{"canceled", fmt.Errorf("%s: %w", detail, context.Canceled), codes.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diagnostic := resolveError(tc.err, "example.Service")
			if strings.Contains(diagnostic.Error(), detail) || !strings.Contains(diagnostic.Error(), tc.code.String()) {
				t.Error("reflection diagnostic must identify only the safe cause category")
			}
			st, hasStatus := status.FromError(diagnostic)
			_, hadStatus := status.FromError(tc.err)
			if hasStatus != hadStatus || st.Code() != tc.code || strings.Contains(st.Message(), detail) || len(st.Details()) != 0 {
				t.Error("converted status must retain the code, without remote details")
			}
			if !errors.Is(diagnostic, tc.err) {
				t.Error("reflection diagnostic lost the original cause")
			}
		})
	}
}
