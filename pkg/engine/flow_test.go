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
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

// gated is a call whose Gate lets every other tick through, and the seqs its
// template built.
func gated(rps, count int, seqs *[]uint64) Call {
	tick := 0

	return Call{
		Method: "a.B/Take", Stages: []Stage{atRate(rps, count)}, Timeout: time.Second,
		Template: NewTemplate(nil, 0, func(seq uint64) []byte {
			*seqs = append(*seqs, seq)

			return []byte{byte(seq)}
		}),
		Gate: func() bool {
			tick++

			return tick%2 == 1
		},
	}
}

// Ground: contract — a tick the Gate refuses sends nothing and uses no seq, in
// the dispatcher the run uses and in the scheduler a library caller may use.
func TestGate_RefusedTicksSendNothingAndUseNoSeq(t *testing.T) {
	var seqs []uint64

	got := handOut(t, gated(1000, 10, &seqs))["a.B/Take"]

	if len(got) != 5 {
		t.Errorf("dispatcher handed out %d requests, want 5 of 10 ticks", len(got))
	}
	if want := []uint64{1, 2, 3, 4, 5}; !slices.Equal(seqs, want) {
		t.Errorf("dispatcher built seqs %v, want %v: a refused tick must not use one", seqs, want)
	}

	seqs = nil

	reqs, err := collect(t.Context(), t, NewScheduler(gated(1000, 10, &seqs)))
	if err != nil {
		t.Fatalf("scheduler: %v", err)
	}

	if len(reqs) != 5 || !slices.Equal(seqs, []uint64{1, 2, 3, 4, 5}) {
		t.Errorf("scheduler handed out %d requests built from %v, want 5 from 1..5", len(reqs), seqs)
	}
}

// Ground: contract — the ticks after a refused one keep their moments: the
// plan's clock does not stop for a tick that was skipped.
func TestGate_RefusedTickKeepsTheScheduleOfTheOthers(t *testing.T) {
	var seqs []uint64

	reqs, err := collect(t.Context(), t, NewScheduler(gated(100, 6, &seqs)))
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	for i, req := range reqs {
		if gap := req.ScheduledAt.Sub(reqs[0].ScheduledAt); gap != time.Duration(i)*20*time.Millisecond {
			t.Errorf("request %d is at +%s, want +%s: every other tick of 10ms", i, gap, time.Duration(i)*20*time.Millisecond)
		}
	}
}

// replyingSender answers with reply when the request asks to keep it, and with
// category otherwise.
type replyingSender struct {
	category Category
	reply    []byte
}

func (s replyingSender) Send(_ context.Context, req Request) (Outcome, error) {
	out := Outcome{Category: s.category, Code: "OK", CodeFromTarget: true, SentAt: time.Now(), DoneAt: time.Now()}
	if req.KeepResponse {
		out.Response = s.reply
	}

	return out, nil
}

func putCall(put func([]byte) error) Call {
	return Call{
		Method: "a.B/Make", Stages: []Stage{atRate(100, 10)}, Timeout: 100 * time.Millisecond,
		KeepResponse: true, Put: put,
	}
}

// Ground: contract — Put sees the reply of each successful request and only of
// those; a reply it refuses makes the call a bad_response with the target's
// code, and the reply itself goes no further than Put.
func TestPut_SeesRepliesOfSuccessesAndRefusalIsABadResponse(t *testing.T) {
	var (
		mu   sync.Mutex
		seen [][]byte
	)

	put := func(resp []byte) error {
		mu.Lock()
		seen = append(seen, resp)
		mu.Unlock()

		return nil
	}

	report := runEngine(t, putCall(put), 0, replyingSender{category: CategorySuccess, reply: []byte("w-1")})

	if len(seen) != 10 || string(seen[0]) != "w-1" {
		t.Errorf("Put saw %d replies (first %q), want 10 of w-1", len(seen), firstOf(seen))
	}
	if n := report.Methods[0].BadResponse.Count; n != 0 {
		t.Errorf("bad responses = %d, want 0", n)
	}

	seen = nil

	runEngine(t, putCall(put), 0, replyingSender{category: CategoryServerFault, reply: []byte("w-1")})

	if len(seen) != 0 {
		t.Errorf("Put saw %d replies of failed calls, want none", len(seen))
	}

	refused := runEngine(t, putCall(func([]byte) error { return errNoValue }), 0, replyingSender{category: CategorySuccess, reply: []byte("w-1")})
	m := refused.Methods[0]

	if m.BadResponse.Count != 10 {
		t.Errorf("bad responses = %d, want 10: Put refused every reply", m.BadResponse.Count)
	}
	if m.Sent-m.Failed != 0 {
		t.Errorf("successes = %d, want 0", m.Sent-m.Failed)
	}
}

func firstOf(list [][]byte) string {
	if len(list) == 0 {
		return ""
	}

	return string(list[0])
}
