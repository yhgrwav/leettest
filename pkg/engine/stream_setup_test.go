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
	"testing"
	"time"
)

type runStreamSelector struct {
	FakeSender
	calls    []Call
	selected Sender
	original Sender
	err      error
}

func (s *runStreamSelector) SelectServerStreams(original Sender, calls []Call) (Sender, error) {
	s.calls, s.original = calls, original
	return s.selected, s.err
}

// Ground: contract - constructing the engine directly must select the same transport as the CLI,
// before the first request. The worker and the observer must see the same selected sender.
func TestEngineSelectsStreamTransportAtConstruction(t *testing.T) {
	stream := &StreamOptions{MaxDuration: time.Second}
	s := &runStreamSelector{selected: &FakeSender{}}
	call := Call{Method: "test/Watch", Stream: stream, Timeout: 2 * time.Second,
		Stages: []Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
	e, err := New(Options{Calls: []Call{call}, Sender: s, MaxInFlight: 8})
	if err != nil {
		t.Fatal(err)
	}
	if s.original != s || len(s.calls) != 1 || s.calls[0].Stream != stream || e.pool.Sender != s.selected || e.opts.Sender != s.selected {
		t.Fatal("stream transport not selected for this run")
	}
}

// Ground: compatibility - an all-unary run must preserve the exact sender supplied
// by the caller, even if a wrapper embeds a sender that can select stream transport.
func TestEngineKeepsUnarySenderWrapper(t *testing.T) {
	s := &runStreamSelector{selected: &FakeSender{}}
	c := Call{Method: "test/Get", Timeout: 2 * time.Second, Stages: []Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
	e, err := New(Options{Calls: []Call{c}, Sender: s, MaxInFlight: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.calls) != 0 || e.pool.Sender != s || e.opts.Sender != s {
		t.Fatal("an all-unary run replaced its caller's sender wrapper")
	}
}

// Ground: contract - a selector error or nil replacement cannot produce an engine,
// and an explicit wrapper is allowed to retain its identity.
func TestEngineStreamSelectorHonorsExplicitChoice(t *testing.T) {
	call := Call{Method: "test/Watch", Stream: &StreamOptions{MaxDuration: time.Second}, Timeout: 2 * time.Second,
		Stages: []Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
	s := &runStreamSelector{}
	if _, err := New(Options{Calls: []Call{call}, Sender: s, MaxInFlight: 8}); !errors.Is(err, ErrNoSender) {
		t.Fatalf("nil selected sender: %v", err)
	}
	want := errors.New("selection forbidden")
	s.err = want
	if _, err := New(Options{Calls: []Call{call}, Sender: s, MaxInFlight: 8}); !errors.Is(err, want) {
		t.Fatalf("selector error: %v", err)
	}
	s.err, s.selected = nil, s
	e, err := New(Options{Calls: []Call{call}, Sender: s, MaxInFlight: 8})
	if err != nil || e.pool.Sender != s || e.opts.Sender != s {
		t.Fatal("explicit wrapper did not retain its Send: ", err)
	}
}

// Ground: contract - invalid library input must be rejected before creating a stream sender.
func TestEngineRejectsInvalidStreamBeforeTransportSelection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		breakCall func(*Call)
	}{
		{"missing duration", func(c *Call) { c.Stream.MaxDuration = 0 }},
		{"duration at timeout", func(c *Call) { c.Stream.MaxDuration = c.Timeout }},
		{"negative stall", func(c *Call) { c.Stream.StallTimeout = -time.Nanosecond }},
		{"scenario", func(c *Call) { c.Scenario = "sequence"; c.Next = []Step{{Method: "test/Other"}} }},
		{"flow", func(c *Call) { c.Gate = func() bool { return true } }},
		{"retained unary body", func(c *Call) { c.KeepResponse = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &runStreamSelector{selected: &FakeSender{}}
			c := Call{Method: "test/Watch", Stream: &StreamOptions{MaxDuration: time.Second}, Timeout: 2 * time.Second, Stages: []Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
			tc.breakCall(&c)
			if _, err := New(Options{Calls: []Call{c}, Sender: s, MaxInFlight: 8}); err == nil || len(s.calls) > 0 {
				t.Fatal("invalid stream reached transport selection")
			}
		})
	}
}
