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

// Package metrics keeps latency distributions: HDR histograms that hold a
// measured value apart from an observation cut short by a timeout or the end of
// the run (censored, known only as a lower bound), and the percentiles read
// from them. Counts, throughput, error breakdowns and the run report are in
// pkg/engine.
package metrics
