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

import "slices"

// ErrorSample is one masked failure example of a row. Nothing of the call's
// own text survives into it: both fields hold values from fixed sets.
type ErrorSample struct {
	// Status is grpc-go's name of the call's code, as CodeCount.Code spells it;
	// empty when the call carried none or one outside the gRPC codes.
	Status string
	// Message is one of the fixed outputs of maskErrorSample.
	Message string
}

// maxErrorSamples is how many distinct examples a row keeps per category, so
// the storage is bounded by rows x categories x this.
const maxErrorSamples = 3

// maskedMessage replaces every message outside the allowed vocabulary.
const maskedMessage = "[masked]"

// maskErrorSample reduces a status message to one of three constants. A switch
// on a string compares lengths before bytes, so an oversized message is not
// walked, and the result never points into the input.
func maskErrorSample(message string) string {
	switch message {
	case "quota exceeded":
		return "quota exceeded"
	case "invalid argument":
		return "invalid argument"
	default:
		return maskedMessage
	}
}

// sampleStatus returns the constant for a gRPC code name, empty for anything
// else: a sender's own string never reaches the report.
func sampleStatus(code string) string {
	known := [...]string{
		"OK", "Canceled", "Unknown", "InvalidArgument", "DeadlineExceeded", "NotFound",
		"AlreadyExists", "PermissionDenied", "ResourceExhausted", "FailedPrecondition",
		"Aborted", "OutOfRange", "Unimplemented", "Internal", "Unavailable", "DataLoss",
		"Unauthenticated",
	}
	if i := slices.Index(known[:], code); i >= 0 {
		return known[i]
	}

	return ""
}

// errorSamples holds the first distinct masked pairs of one row per category,
// in acceptance order. Stats uses it under its lock.
type errorSamples map[Category][]ErrorSample

// offer masks the failed call r and keeps the pair if it is new and its
// category has room. A full category does not even read the message.
func (k errorSamples) offer(r Result, message func(error) string) {
	kept := k[r.Category]
	if len(kept) >= maxErrorSamples {
		return
	}

	pair := ErrorSample{Status: sampleStatus(r.Code), Message: maskErrorSample(message(r.Err))}
	if !slices.Contains(kept, pair) {
		k[r.Category] = append(kept, pair)
	}
}

// cloned copies the examples out for a report; nil when there are none.
func (k errorSamples) cloned() map[Category][]ErrorSample {
	if len(k) == 0 {
		return nil
	}

	out := make(map[Category][]ErrorSample, len(k))
	for category, pairs := range k {
		out[category] = slices.Clone(pairs)
	}

	return out
}
