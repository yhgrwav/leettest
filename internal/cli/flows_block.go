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

import "io"

// printFlowBlocks prints one block per flow after the scenario blocks: for each
// of its pools what went through it. The parts of a flow are rows of the method
// table; a pool is what they share, so its counts say what the rows cannot: how
// many ticks of a part that takes found no record and sent nothing.
func printFlowBlocks(w io.Writer, run RunReport) {
	for _, flow := range run.Flows {
		reportf(w, "\nflow %s\n", flow.Name)

		for _, p := range flow.Pools {
			reportf(w, "  pool %s: %d put, %d taken, %d replaced, %d ticks skipped (no record), most held %d of %d\n",
				p.Name, p.Put, p.Taken, p.Displaced, p.Empty, p.Peak, p.Max)

			if p.starved() {
				reportf(w, "  invalid run: nothing was ever put into pool %s, so the parts that take from it sent nothing\n", p.Name)
				reportf(w, "  Check that the producing step succeeds and its put reads a field present in the reply.\n")
			}
		}

		for _, part := range flow.Starved {
			reportf(w, "  invalid run: part %d (%s) found too few records at every tick and sent nothing\n", part.Part, part.Method)
			reportf(w, "  Compare the number of records this part needs with the number its producers put into the pools it reads.\n")
		}
	}
}

// starved says nothing was ever put into the pool while parts asked it for
// records: what they were to send never went out.
func (p PoolReport) starved() bool { return p.Put == 0 && p.Empty > 0 }

// FlowsStarved says a pool of the run was asked for records and never given
// one, or a part never found enough of them: its numbers describe nothing.
func FlowsStarved(run RunReport) bool {
	for _, flow := range run.Flows {
		if len(flow.Starved) > 0 {
			return true
		}

		for _, p := range flow.Pools {
			if p.starved() {
				return true
			}
		}
	}

	return false
}
