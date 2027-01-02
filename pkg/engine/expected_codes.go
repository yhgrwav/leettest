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

package engine

import "errors"

// ExpectedStatusCode maps the bounded configuration vocabulary to a transport code.
// Transport/infrastructure failures are never candidates for an expected refusal.
func ExpectedStatusCode(name string) string {
	switch name {
	case "OK":
		return "OK"
	case "INVALID_ARGUMENT":
		return "InvalidArgument"
	case "NOT_FOUND":
		return "NotFound"
	case "ALREADY_EXISTS":
		return "AlreadyExists"
	case "PERMISSION_DENIED":
		return "PermissionDenied"
	case "UNAUTHENTICATED":
		return "Unauthenticated"
	case "FAILED_PRECONDITION":
		return "FailedPrecondition"
	case "ABORTED":
		return "Aborted"
	case "OUT_OF_RANGE":
		return "OutOfRange"
	case "UNIMPLEMENTED":
		return "Unimplemented"
	case "RESOURCE_EXHAUSTED":
		return "ResourceExhausted"
	default:
		return ""
	}
}

// CheckExpectedStatuses verifies a configured list without quoting untrusted input.
func CheckExpectedStatuses(names []string) error {
	if len(names) == 0 || len(names) > 11 {
		return errors.New("expected_statuses needs a non-empty list of at most 11 distinct application statuses")
	}
	seen := map[string]bool{}
	for _, n := range names {
		if ExpectedStatusCode(n) == "" || seen[n] {
			return errors.New("expected_statuses needs distinct canonical application status names")
		}
		seen[n] = true
	}
	return nil
}
