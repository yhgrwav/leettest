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
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// errorText stands for a transport's status message: the error's whole text.
func errorText(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func sampled(message func(error) string, warmup time.Duration) (*Stats, time.Time) {
	stats := NewStats()
	stats.errorMessage = message
	start := time.Now()
	stats.Start(start, warmup)

	return stats, start
}

func failCall(stats *Stats, at time.Time, method string, category Category, code, message string) {
	stats.Record(Result{Method: method, ScheduledAt: at, Outcome: Outcome{
		SentAt: at, DoneAt: at.Add(time.Millisecond), Category: category, Code: code, Err: errors.New(message),
	}})
}

func samplesOf(t *testing.T, report Report, method string) map[Category][]ErrorSample {
	t.Helper()
	for i := range report.Methods {
		if m := &report.Methods[i]; m.Method == method {
			return m.ErrorSamples
		}
	}
	t.Fatalf("no row %q", method)

	return nil
}

// The first three distinct masked pairs of a row and category, in order; a
// repeat takes no slot, and rows and categories share none.
func TestErrorSamples_KeepsTheFirstDistinctPairsPerRowAndCategory(t *testing.T) {
	stats, start := sampled(errorText, 0)

	failCall(stats, start, "a", CategoryOverload, "ResourceExhausted", "quota exceeded")
	failCall(stats, start, "a", CategoryOverload, "ResourceExhausted", "quota exceeded")
	failCall(stats, start, "a", CategoryOverload, "ResourceExhausted", "one")
	// Masks to the pair above: a duplicate.
	failCall(stats, start, "a", CategoryOverload, "ResourceExhausted", "two")
	failCall(stats, start, "a", CategoryOverload, "Unavailable", "one")
	// The fourth distinct pair.
	failCall(stats, start, "a", CategoryOverload, "Unavailable", "quota exceeded")
	failCall(stats, start, "a", CategoryClientFault, "InvalidArgument", "invalid argument")
	failCall(stats, start, "b", CategoryOverload, "Unavailable", "quota exceeded")
	failCall(stats, start, "ok", CategorySuccess, "OK", "quota exceeded")

	report := stats.Report()
	want := map[Category][]ErrorSample{
		CategoryOverload: {
			{"ResourceExhausted", "quota exceeded"}, {"ResourceExhausted", "[masked]"}, {"Unavailable", "[masked]"},
		},
		CategoryClientFault: {{"InvalidArgument", "invalid argument"}},
	}
	if got := samplesOf(t, report, "a"); !reflect.DeepEqual(got, want) {
		t.Errorf("row a: %v, want %v", got, want)
	}
	other := map[Category][]ErrorSample{CategoryOverload: {{"Unavailable", "quota exceeded"}}}
	if got := samplesOf(t, report, "b"); !reflect.DeepEqual(got, other) {
		t.Errorf("row b: %v, want %v", got, other)
	}
	if got := samplesOf(t, report, "ok"); got != nil {
		t.Errorf("a successful row has examples: %v", got)
	}
}

// Every category a row counts as failed is collected, and no other call.
func TestErrorSamples_CollectsExactlyTheFailedTotal(t *testing.T) {
	stats, start := sampled(errorText, time.Second)
	measured := start.Add(2 * time.Second)

	failCall(stats, start, "warm", CategoryServerFault, "Internal", "x")
	failCall(stats, measured, "aborted", CategoryAborted, "", "x")
	stats.Record(Result{Method: "unsent", ScheduledAt: measured, Outcome: Outcome{
		NotSent: true, NotSentOn: BlockedOnGenerator, DoneAt: measured, Category: CategoryTimeout, Err: errors.New("x"),
	}})
	all := []Category{
		CategoryUnknown, CategoryClientFault, CategoryServerFault, CategoryTimeout, CategoryOverload,
		CategoryUnreachable, CategoryCutOff, CategoryClientError, CategoryBadResponse,
	}
	for _, category := range all {
		failCall(stats, measured, "a", category, "Unknown", "x")
	}

	report := stats.Report()
	for _, method := range []string{"warm", "aborted", "unsent"} {
		if got := samplesOf(t, report, method); got != nil {
			t.Errorf("row %s has examples: %v", method, got)
		}
	}
	got := samplesOf(t, report, "a")
	for _, category := range all {
		if len(got[category]) != 1 {
			t.Errorf("%s: %v, want one example", category, got[category])
		}
	}
}

// Only the exact literals survive, and a status outside the gRPC codes is no
// status: neither field can carry the other side's words.
func TestErrorSamples_KeepsNothingOfTheCallsOwnText(t *testing.T) {
	for _, message := range []string{
		"", "marker", "quota exceeded marker", "quota exceeded\n", "quota exceeded\x1b[2J",
		"quota exceede\u0501", "Quota exceeded", "invalid argument ", strings.Repeat("x", 1<<20) + "quota exceeded",
	} {
		if got := maskErrorSample(message); got != "[masked]" {
			t.Errorf("a message of %d bytes came out as %q", len(message), got)
		}
	}
	for _, code := range []string{"", "Code(99)", "marker", "RESOURCE_EXHAUSTED"} {
		stats, start := sampled(errorText, 0)
		failCall(stats, start, "a", CategoryUnknown, code, "marker")
		want := []ErrorSample{{Status: "", Message: "[masked]"}}
		if got := samplesOf(t, stats.Report(), "a")[CategoryUnknown]; !reflect.DeepEqual(got, want) {
			t.Errorf("code %q: %v", code, got)
		}
	}
}

// Off keeps nothing; a full category does not read further messages.
func TestErrorSamples_OffAndFull(t *testing.T) {
	stats, start := sampled(nil, 0)
	failCall(stats, start, "a", CategoryServerFault, "Internal", "x")
	if got := samplesOf(t, stats.Report(), "a"); got != nil {
		t.Errorf("off, yet kept %v", got)
	}

	read := 0
	stats, start = sampled(func(error) string { read++; return "" }, 0)
	for _, code := range []string{"Internal", "Unknown", "DataLoss", "Aborted", "Unavailable"} {
		failCall(stats, start, "a", CategoryServerFault, code, "x")
	}
	if read != maxErrorSamples {
		t.Errorf("read %d messages, want %d", read, maxErrorSamples)
	}
}

// Under the race detector: a saturated group stays at the cap.
func TestErrorSamples_ConcurrentFailuresStayAtTheCap(t *testing.T) {
	stats, start := sampled(errorText, 0)
	codes := []string{"Internal", "Unknown", "DataLoss", "Aborted", "Unavailable"}

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			failCall(stats, start, "a", CategoryServerFault, codes[i%len(codes)], "x")
			_ = stats.Report()
		}()
	}
	wg.Wait()

	if got := samplesOf(t, stats.Report(), "a")[CategoryServerFault]; len(got) != maxErrorSamples {
		t.Errorf("kept %v", got)
	}
}

// The record path of a failed call, without examples and with them: "off" is
// compared with the same benchmark on the baseline, "full" is a row whose
// category has no room left, "one" a row that sees one message again and again.
func BenchmarkRecordFailure(b *testing.B) {
	for name, tc := range map[string]struct {
		message func(error) string
		codes   []string
	}{
		"off":  {nil, []string{"Internal"}},
		"one":  {errorText, []string{"Internal"}},
		"full": {errorText, []string{"Internal", "Unknown", "DataLoss"}},
	} {
		b.Run(name, func(b *testing.B) {
			stats, start := sampled(tc.message, 0)
			results := make([]Result, len(tc.codes))
			for i, code := range tc.codes {
				results[i] = Result{Method: "a", ScheduledAt: start, Outcome: Outcome{
					SentAt: start, DoneAt: start.Add(time.Millisecond), Category: CategoryServerFault, Code: code, Err: errors.New("x"),
				}}
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				stats.Record(results[i%len(results)])
			}
		})
	}
}
