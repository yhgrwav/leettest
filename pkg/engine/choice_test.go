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

import (
	"slices"
	"testing"
	"time"
)

// choiceOrder is the first count records a counter hands out, moved as the
// dispatcher moves it.
func choiceOrder(counter *RecordCounter, n, count int) []int {
	call := Call{Payloads: recordsOf(n), Dataset: &DatasetRef{Counter: counter}}

	out := make([]int, 0, count)
	for range count {
		out = append(out, int(call.payload()[0]))
		call.handedOut()
	}

	return out
}

// Ground: contract — weights [3,0,1] over three records: ticket 0 picks the
// first record, ticket 3 the last, and index 1 stands on no ticket at all.
func TestWeightedCounter_TicketsAreTheWeightsAddedUp(t *testing.T) {
	counter := NewWeightedCounter(3, goldenSeed, []int64{3, 0, 1})
	if counter.choice == nil {
		t.Fatal("no table: the counter would hand out the file's order")
	}

	if got := counter.choice.pick(0); got != 0 {
		t.Errorf("ticket 0 = record %d, want 0", got)
	}
	if got := counter.choice.pick(2); got != 0 {
		t.Errorf("ticket 2 = record %d, want 0: the lower bound belongs to its record", got)
	}
	if got := counter.choice.pick(3); got != 2 {
		t.Errorf("ticket 3 = record %d, want 2: the record of weight 0 is unreachable", got)
	}
	if counter.choice.total != 4 {
		t.Errorf("tickets = %d, want 4: ticket 3 is the last one drawn", counter.choice.total)
	}
}

// Ground: contract — every ticket falls on exactly one record, so the shares are
// weight/sum; here each of three tickets of [1,2,1] lands where the cuts say.
func TestWeightedCounter_EveryTicketHasOneRecord(t *testing.T) {
	weights := []int64{1, 2, 1, 0, 3}
	counter := NewWeightedCounter(len(weights), goldenSeed, weights)

	counts := make([]int, len(weights))
	for ticket := range counter.choice.total {
		counts[counter.choice.pick(ticket)]++
	}
	for i, w := range weights {
		if int64(counts[i]) != w {
			t.Errorf("record %d took %d of %d tickets, want %d", i, counts[i], counter.choice.total, w)
		}
	}
}

// Ground: contract — equal positive weights pick uniformly, and a record is
// never used up: the same one can come again on the next request.
func TestWeightedCounter_EqualWeightsPickEveryRecord(t *testing.T) {
	got := choiceOrder(NewWeightedCounter(4, goldenSeed, []int64{5, 5, 5, 5}), 4, 400)

	seen := map[int]bool{}
	for _, r := range got {
		seen[r] = true
	}
	if len(seen) != 4 {
		t.Errorf("400 draws over four equal weights saw records %v, want all of 0..3", seen)
	}
	if slices.Equal(got, []int{0, 1, 2, 3, 0, 1, 2, 3}) {
		t.Errorf("equal weights walked the file: %v", got[:8])
	}
}

// Ground: contract — a single eligible record wins in weighted mode whatever
// the other weights are.
func TestWeightedCounter_OneEligibleRecordAlwaysWins(t *testing.T) {
	if got := choiceOrder(NewWeightedCounter(3, goldenSeed, []int64{0, 7, 0}), 3, 20); !allSame(got, 1) {
		t.Errorf("draws = %v, want record 1 every time", got)
	}
}

// Ground: contract — zipf ranks the file's order: rank 1 is record 0, and with
// three records the shares are 6/11, 3/11, 2/11, so the cuts stand after
// tickets 5, 8 and 10 of 0..10.
func TestZipfCounter_ThreeRecordsCutAtSixEleventhsAndThreeElevenths(t *testing.T) {
	counter := NewZipfCounter(3, goldenSeed)

	if got := counter.choice.pick(0); got != 0 {
		t.Errorf("ticket 0 = record %d, want 0", got)
	}
	if got := counter.choice.pick(5); got != 0 {
		t.Errorf("ticket 5 = record %d, want 0: just below the first cut", got)
	}
	if got := counter.choice.pick(6); got != 1 {
		t.Errorf("ticket 6 = record %d, want 1: just above the first cut", got)
	}
	if got := counter.choice.pick(8); got != 1 {
		t.Errorf("ticket 8 = record %d, want 1: just below the second cut", got)
	}
	if got := counter.choice.pick(9); got != 2 {
		t.Errorf("ticket 9 = record %d, want 2: just above the second cut", got)
	}
	if got := counter.choice.pick(10); got != 2 {
		t.Errorf("ticket 10 = record %d, want 2: the last ticket", got)
	}
}

// Ground: contract — zipf has exactly the shares (1/i)/Σ(1/j) for a small file,
// and for a large one keeps every record at least one ticket, in falling order.
func TestZipfCounter_Shares(t *testing.T) {
	four := NewZipfCounter(4, goldenSeed).choice
	if want := []uint64{12, 18, 22, 25}; !slices.Equal(four.cuts, want) {
		t.Errorf("cuts of four records = %v, want %v", four.cuts, want)
	}

	big := NewZipfCounter(100_000, goldenSeed).choice
	if first, second := big.cuts[0], big.cuts[1]-big.cuts[0]; first/2 != second {
		t.Errorf("tickets of ranks 1 and 2 = %d and %d, want half", first, second)
	}
	if last := big.cuts[len(big.cuts)-1] - big.cuts[len(big.cuts)-2]; last == 0 {
		t.Error("the last rank has no ticket")
	}
}

// Ground: contract — a single record always wins in zipf mode too.
func TestZipfCounter_OneRecordAlwaysWins(t *testing.T) {
	if got := choiceOrder(NewZipfCounter(1, goldenSeed), 1, 20); !allSame(got, 0) {
		t.Errorf("draws = %v, want record 0 every time", got)
	}
}

// Ground: contract — the earlier a record stands in the file, the more often it
// is picked; nothing sorts the file by how often it came up.
func TestZipfCounter_FallsWithRank(t *testing.T) {
	draws := 60_000
	got := choiceOrder(NewZipfCounter(4, goldenSeed), 4, draws)

	counts := make([]int, 4)
	for _, r := range got {
		counts[r]++
	}
	for i := 1; i < len(counts); i++ {
		if counts[i-1] <= counts[i] {
			t.Fatalf("counts = %v, want each record picked less than the one before it", counts)
		}
	}
}

// Ground: contract — the same mode, weights, seed and number of requests give
// the same records; another seed gives another sequence.
func TestChoiceCounter_SameSeedSameSequence(t *testing.T) {
	first := choiceOrder(NewWeightedCounter(5, goldenSeed, []int64{1, 2, 3, 4, 5}), 5, 30)
	second := choiceOrder(NewWeightedCounter(5, goldenSeed, []int64{1, 2, 3, 4, 5}), 5, 30)
	if !slices.Equal(first, second) {
		t.Errorf("two runs with seed %d: %v and %v, want the same", goldenSeed, first, second)
	}
	other := choiceOrder(NewWeightedCounter(5, 7, []int64{1, 2, 3, 4, 5}), 5, 30)
	if slices.Equal(first, other) {
		t.Errorf("seeds %d and 7 gave the same draws %v", goldenSeed, first)
	}

	zipped := choiceOrder(NewZipfCounter(5, goldenSeed), 5, 30)
	if !slices.Equal(zipped, choiceOrder(NewZipfCounter(5, goldenSeed), 5, 30)) {
		t.Errorf("zipf seed %d did not repeat its sequence", goldenSeed)
	}
	// The picking stream is not the shuffling one: a seed must mean one sequence.
	shuffled := choiceOrder(NewShuffledCounter(5, goldenSeed), 5, 30)
	if slices.Equal(zipped, shuffled) {
		t.Errorf("seed %d drew the same sequence in zipf and random order", goldenSeed)
	}
}

// Ground: contract — building a request uses up no record in either mode, and
// reading the row of a step takes no draw either.
func TestChoiceCounter_BuildingDoesNotUseUpADraw(t *testing.T) {
	for name, counter := range map[string]*RecordCounter{
		"weighted": NewWeightedCounter(3, goldenSeed, []int64{1, 1, 1}),
		"zipf":     NewZipfCounter(3, goldenSeed),
	} {
		t.Run(name, func(t *testing.T) {
			call := Call{Payloads: recordsOf(3), Dataset: &DatasetRef{Counter: counter}}

			first, second := int(call.payload()[0]), int(call.payload()[0])
			if first != second {
				t.Errorf("records = %d and %d, want the same one twice", first, second)
			}
			if n := counter.Handed(); n != 0 {
				t.Errorf("handed out = %d, want 0", n)
			}
			if row := counter.row(3); row != first {
				t.Errorf("row = %d, want the record the payload took (%d)", row, first)
			}
			if row := counter.row(3); row != first {
				t.Errorf("row = %d after reading it again, want %d", row, first)
			}
		})
	}
}

// Ground: contract — the sequence is the call's position, shared by every run
// that carries it: a second run goes on drawing, it does not start over.
func TestChoiceCounter_ContinuesAcrossRuns(t *testing.T) {
	n, draws := 4, 24
	counter := NewZipfCounter(n, goldenSeed)
	call := datasetCall(n, counter, atRate(100, 12))

	first, second := answering(), answering()
	runEngine(t, call, 0, first)
	call.Stages = []Stage{atRate(100, 12)}
	runEngine(t, call, 0, second)

	got := append(first.records(), second.records()...)
	if len(got) != draws {
		t.Fatalf("records over two runs = %d, want %d", len(got), draws)
	}
	if want := choiceOrder(NewZipfCounter(n, goldenSeed), n, draws); !slices.Equal(got, want) {
		t.Errorf("two runs differ from one long sequence:\n got %v\nwant %v", got, want)
	}
}

// Ground: contract — warm-up requests are draws of the same sequence: the
// sequence crosses the stage boundary without restarting.
func TestChoiceCounter_OrderSurvivesWarmup(t *testing.T) {
	n, draws := 4, 20
	sender := answering()
	runEngine(t, datasetCall(n, NewZipfCounter(n, goldenSeed), atRate(100, draws)), 50*time.Millisecond, sender)

	if got := choiceOrder(NewZipfCounter(n, goldenSeed), n, len(sender.records())); !slices.Equal(sender.records(), got) {
		t.Errorf("records sent = %v, want the sequence from the first draw %v", sender.records(), got)
	}
}

// Ground: contract — separate calls over the same file keep their own position.
func TestChoiceCounter_CallsAreIndependent(t *testing.T) {
	one, two := NewZipfCounter(6, goldenSeed), NewZipfCounter(6, goldenSeed)
	choiceOrder(one, 6, 3)
	if slices.Equal(choiceOrder(one, 6, 3), choiceOrder(two, 6, 3)) {
		t.Errorf("a call that drew three records went on with the sequence of one that drew none")
	}
}

// Ground: contract — the report names the mode and the seed, gives the draws,
// and counts Used and UsedMax record by record: the number of draws says nothing
// about how much of the file went out.
func TestChoiceReport_NamesModeAndSeed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		n      int
		seed   uint64
		make   func(n int, seed uint64) *RecordCounter
		choice string
	}{
		{"weighted", 3, goldenSeed, func(n int, seed uint64) *RecordCounter {
			return NewWeightedCounter(n, seed, []int64{3, 0, 1})
		}, "weighted"},
		{"zipf", 3, maxSeedForTest, NewZipfCounter, "zipf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := runEngine(t, datasetCall(tc.n, tc.make(tc.n, tc.seed), atRate(100, 7)), 0, answering())

			got := report.Methods[0].Dataset
			times := map[int]int{}
			most := 0
			for _, r := range choiceOrder(tc.make(tc.n, tc.seed), tc.n, 7) {
				times[r]++
				most = max(most, times[r])
			}
			want := &DatasetReport{File: "data/users.jsonl", Records: tc.n, Used: len(times), UsedMax: most,
				Choice: tc.choice, Seed: tc.seed, Draws: 7}
			if got == nil || *got != *want {
				t.Errorf("dataset report = %+v, want %+v", got, want)
			}
			if got != nil && got.Random {
				t.Errorf("dataset report says random order for %s", tc.choice)
			}
		})
	}
}

const maxSeedForTest = MaxShuffleSeed

func allSame(got []int, want int) bool {
	for _, r := range got {
		if r != want {
			return false
		}
	}

	return true
}

// The send path of one request: build it and count it, file order against draws.
func BenchmarkHandedOut(b *testing.B) {
	for _, bc := range []struct {
		name    string
		counter *RecordCounter
	}{
		{"file", NewRecordCounter()},
		{"zipf", NewZipfCounter(1000, goldenSeed)},
	} {
		b.Run(bc.name, func(b *testing.B) {
			call := Call{Payloads: recordsOf(1000), Dataset: &DatasetRef{Counter: bc.counter}}
			for b.Loop() {
				_ = call.payload()
				call.handedOut()
			}
		})
	}
}

// Ground: boundary — zero-weight records own no tickets, and the sum may reach
// 2^53-1 exactly. Check interval endpoints directly, without random sampling.
func FuzzWeightedChooserIntervals(f *testing.F) {
	const maxWeight int64 = 1<<53 - 1
	for _, seed := range [][3]int64{
		{0, 0, 0}, {-1, 2, 0}, {maxWeight + 1, 0, 0},
		{maxWeight, 1, 0}, {1, 0, maxWeight - 1}, {0, maxWeight, 0},
		{1, 2, 3}, {2, 0, 5},
	} {
		f.Add(seed[0], seed[1], seed[2], uint64(13))
	}

	f.Fuzz(func(t *testing.T, a, b, c int64, offset uint64) {
		weights := []int64{a, b, c}
		table := newWeightedChooser(len(weights), weights)

		var total int64
		for _, w := range weights {
			if w < 0 || w > maxWeight {
				if table != nil {
					t.Fatalf("accepted out-of-range weight in %v", weights)
				}
				return
			}
			total += w // Three in-range weights fit in int64, even if their sum is invalid.
		}
		if total == 0 || total > maxWeight {
			if table != nil {
				t.Fatalf("accepted total %d for %v", total, weights)
			}
			return
		}
		if table == nil || table.total != uint64(total) {
			t.Fatalf("missing table or wrong ticket count for %v, want %d", weights, total)
		}

		var first uint64
		for row, weight := range weights {
			if weight == 0 {
				continue
			}
			width := uint64(weight) // in [1, maxWeight]
			for _, ticket := range [...]uint64{first, first + width - 1, first + offset%width} {
				if got := table.pick(ticket); got != row {
					t.Fatalf("weights %v: ticket %d picked row %d, want %d", weights, ticket, got, row)
				}
			}
			first += width
		}
	})
}
