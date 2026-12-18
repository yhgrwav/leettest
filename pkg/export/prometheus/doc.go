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

// Package prometheus renders a run's counters in the Prometheus text
// exposition format 0.0.4 and serves them on /metrics. It is written by hand,
// on the standard library alone, and knows nothing of the engine, the config
// or the CLI: the caller hands it a View.
//
// Every series says what the generator saw on its own side; none claims to
// describe the target's resources.
package prometheus
