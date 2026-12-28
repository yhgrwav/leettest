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

import "strings"

// BinaryMetadataMask stands in a dry run for the value of a "-bin" header. The
// raw map is what the config holds before it is decoded, so there is nothing
// here worth printing: the bytes may be a secret, and they are not printable.
const BinaryMetadataMask = "<binary>"

// IsBinaryMetadataKey reports whether a metadata key carries decoded bytes, so
// that its value stays out of what the terminal shows. The suffix is judged
// after lowercasing, which is how gRPC reads a header name; a caller that has
// already lowercased its keys gets the same answer either way.
func IsBinaryMetadataKey(key string) bool {
	return strings.HasSuffix(strings.ToLower(key), "-bin")
}
