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

// Command leettest runs a load test described by a YAML config against a
// gRPC target, prints a report and exits non-zero when the run fails.
package main

import (
	"errors"

	"github.com/yhgrwav/leettest/pkg/config"
)

func checkRecoveryFlags(r *config.Recovery, flags runFlags) error {
	if r == nil {
		return nil
	}
	switch {
	case flags.fake:
		return errors.New("load.recovery is not available with -fake; no real measured calls")
	case flags.dryRun:
		return errors.New("load.recovery is not available with -dry-run; no timed run")
	case flags.repeat > 1:
		return errors.New("load.recovery is not available with -repeat greater than 1; recovery belongs to one run")
	}
	return nil
}
