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
		name     string
		err      error
		code     codes.Code
		category string
	}{
		{"refused", status.Error(codes.PermissionDenied, detail), codes.PermissionDenied, "PermissionDenied"},
		{"wrapped", fmt.Errorf("%s: %w", detail, status.Error(codes.Unauthenticated, detail)), codes.Unauthenticated, "Unauthenticated"},
		{"structured", withDetails.Err(), codes.ResourceExhausted, "ResourceExhausted"},
		{"plain", errors.New(detail), codes.Unknown, "Unknown"},
		{"canceled", context.Canceled, codes.Unknown, "context canceled"},
		{"wrapped canceled", fmt.Errorf("%s: %w", detail, context.Canceled), codes.Unknown, "context canceled"},
		{"deadline", context.DeadlineExceeded, codes.Unknown, "context deadline exceeded"},
		{"wrapped deadline", fmt.Errorf("%s: %w", detail, context.DeadlineExceeded), codes.Unknown, "context deadline exceeded"},
		{"status canceled", status.Error(codes.Canceled, detail), codes.Canceled, "Canceled"},
		{"status deadline", status.Error(codes.DeadlineExceeded, detail), codes.DeadlineExceeded, "DeadlineExceeded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diagnostic := resolveError(tc.err, "example.Service")
			if strings.Contains(diagnostic.Error(), detail) || !strings.Contains(diagnostic.Error(), tc.category) {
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
			if errors.Is(diagnostic, context.Canceled) != errors.Is(tc.err, context.Canceled) || errors.Is(diagnostic, context.DeadlineExceeded) != errors.Is(tc.err, context.DeadlineExceeded) {
				t.Error("context cause classification changed")
			}
		})
	}
}
