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

package stand

import (
	"context"

	replyv1 "github.com/yhgrwav/leettest/test/stand/proto/reply/v1"
)

// replyOracle echoes the configured request, so the test knows the exact
// response independently of the generator's classification of it.
type replyOracle struct {
	replyv1.UnimplementedReplyServiceServer
	s *Stand
}

func (r replyOracle) Echo(ctx context.Context, sample *replyv1.Sample) (*replyv1.Sample, error) {
	if err := r.s.serve(ctx); err != nil {
		return nil, err
	}
	return sample, nil
}
