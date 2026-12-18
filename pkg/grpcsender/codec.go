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

package grpcsender

import (
	"errors"
	"fmt"
)

// ErrResponseTooLarge is the outcome error of a call whose reply arrived and
// was over Options.MaxResponseBytes: the client refused it, whatever status
// the target sent after it.
var ErrResponseTooLarge = errors.New("response larger than the configured limit")

// codecName is unique to this package so it cannot collide with a codec
// registered elsewhere in the process.
const codecName = "leettest-raw"

// discarded stands in for a response nobody asked to keep. Handing it to the
// codec instead of a byte slice means the body is never copied: at a few
// thousand requests a second that copy would be the only allocation on the
// path, and it would buy nothing.
type discarded struct{}

// rawCodec moves bytes without touching them. The payload was encoded once
// before the run started, and responses stay undecoded until something needs
// their fields.
//
// limit, when above 0, is the largest reply a call decoding into a *reply
// accepts. The check is ours rather than grpc-go's: grpc-go words a reply
// over its limit like a request over the target's, and whether the target's
// status had arrived by then is a race. See Sender.Connect.
type rawCodec struct {
	limit int
}

// reply is what a call decodes into when the sender checks the reply's size.
// body is nil when the reply is not kept.
type reply struct {
	body *[]byte
	// size is the last reply's length and over says it was past the limit.
	// Both are set by every Unmarshal, so an object used again cannot carry a
	// refusal over from the call before.
	size int
	over bool
}

func (rawCodec) Marshal(v any) ([]byte, error) {
	b, ok := v.(*[]byte)
	if !ok {
		return nil, fmt.Errorf("%s: cannot marshal %T, want *[]byte", codecName, v)
	}

	return *b, nil
}

func (c rawCodec) Unmarshal(data []byte, v any) error {
	switch dst := v.(type) {
	case *reply:
		dst.size, dst.over = len(data), c.limit > 0 && len(data) > c.limit
		if dst.over {
			return ErrResponseTooLarge
		}
		if dst.body != nil {
			*dst.body = append((*dst.body)[:0], data...)
		}

		return nil
	case *discarded:
		return nil
	case *[]byte:
		*dst = append((*dst)[:0], data...)

		return nil
	default:
		return fmt.Errorf("%s: cannot unmarshal into %T, want *[]byte", codecName, v)
	}
}

func (rawCodec) Name() string { return codecName }
