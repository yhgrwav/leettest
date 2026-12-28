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

import "testing"

// A replacement made by a DNS refresh dials under the same name as the pool it
// joins, so an app.authority override survives the replacement.
func TestPoolName_OverrideOutranksTheTarget(t *testing.T) {
	s := &Sender{opts: Options{Target: "orders.internal:443"}}
	if got := s.poolName(false); got != "orders.internal:443" {
		t.Errorf("without an override: %q", got)
	}

	s.opts.Authority = "route.example.test"
	if got := s.poolName(false); got != "route.example.test" {
		t.Errorf("with an override: %q", got)
	}
}
