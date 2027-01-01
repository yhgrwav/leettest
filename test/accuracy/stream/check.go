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

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/test/stand"
)

const method = "/grpc.health.v1.Health/Watch"
const tolerance = 2 * time.Millisecond

type numbers struct {
	calls    int
	first    time.Duration    // ghz has no such observation
	duration [3]time.Duration // whole-stream p50, p90 and p99
}

func checkOracle(obs stand.WatchStats) error {
	// Each successful stream in the scripted workload sends two two-byte
	// SERVING responses and one zero-byte UNKNOWN response before its OK trailer.
	if obs.Started < rate*runSeconds-1 || obs.Started > rate*runSeconds+1 || obs.Active != 0 || obs.Sent != obs.Started*3 || obs.Bytes != int64(obs.Started)*4 {
		return fmt.Errorf("incomplete stand observations: %+v", obs)
	}
	return nil
}

// JSONReport uses non-pointer counters and lower-bound flags and accepts
// legacy microseconds when ns is absent. New streaming evidence must actually
// report these fields. Keep this strict presence check local to the accuracy
// tool; regular report readers still accept their existing formats.
func requireExplicitMeasurementFields(raw []byte) error {
	type quantile struct {
		NS         *int64 `json:"ns"`
		LowerBound *bool  `json:"lower_bound"`
	}
	var r struct {
		Methods []struct {
			Failed    *int `json:"failed"`
			Aborted   *int `json:"aborted"`
			NotSent   *int `json:"not_sent"`
			Streaming struct {
				Censored struct {
					Count *int `json:"count"`
				} `json:"censored"`
				FirstMessage struct {
					P50 quantile `json:"p50"`
				} `json:"first_message"`
				Duration struct {
					P50 quantile `json:"p50"`
					P90 quantile `json:"p90"`
					P99 quantile `json:"p99"`
				} `json:"duration"`
			} `json:"streaming"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if len(r.Methods) != 1 {
		return errors.New("expected exactly one method for the stream counter check")
	}
	m := r.Methods[0]
	switch {
	case m.Failed == nil:
		return errors.New("missing or null methods[0].failed")
	case m.Aborted == nil:
		return errors.New("missing or null methods[0].aborted")
	case m.NotSent == nil:
		return errors.New("missing or null methods[0].not_sent")
	case m.Streaming.Censored.Count == nil:
		return errors.New("missing or null methods[0].streaming.censored.count")
	}
	for _, q := range []struct {
		path  string
		value quantile
	}{
		{"first_message.p50", m.Streaming.FirstMessage.P50},
		{"duration.p50", m.Streaming.Duration.P50},
		{"duration.p90", m.Streaming.Duration.P90},
		{"duration.p99", m.Streaming.Duration.P99},
	} {
		if q.value.NS == nil {
			return fmt.Errorf("missing or null methods[0].streaming.%s.ns", q.path)
		}
		if q.value.LowerBound == nil {
			return fmt.Errorf("missing or null methods[0].streaming.%s.lower_bound", q.path)
		}
	}
	return nil
}

func leetNumbers(raw []byte, obs stand.WatchStats) (numbers, error) {
	var r cli.JSONReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return numbers{}, err
	}
	if err := checkOracle(obs); err != nil {
		return numbers{}, err
	}
	if r.SchemaVersion != 1 || r.Mode != "run" || r.Outcome != "complete" || !r.Schedule.Exact || len(r.InvalidReasons) != 0 || len(r.Methods) != 1 {
		return numbers{}, fmt.Errorf("no complete, exactly scheduled single-method report: outcome=%q invalid=%v schedule=%+v", r.Outcome, r.InvalidReasons, r.Schedule)
	}
	if err := requireExplicitMeasurementFields(raw); err != nil {
		return numbers{}, err
	}
	m := r.Methods[0]
	if m.Method != method || m.Sent != obs.Started || m.NotSent != 0 || m.Aborted != 0 || m.Failed != 0 || m.Streaming == nil {
		return numbers{}, fmt.Errorf("method=%q sent=%d failed=%d aborted=%d not_sent=%d; stand starts=%d", m.Method, m.Sent, m.Failed, m.Aborted, m.NotSent, obs.Started)
	}
	s := m.Streaming
	if s.MessagesReceived != uint64(obs.Sent) || s.BytesReceived != uint64(obs.Bytes) || s.FirstMessage.Count != int64(obs.Started) || s.Duration.Count != int64(obs.Started) || s.Gaps.Count != int64(obs.Sent-obs.Started) || s.Censored.Count != 0 {
		return numbers{}, fmt.Errorf("stream reports %d messages, %d bytes, %d first, %d complete, %d gaps and %d censored; stand %+v", s.MessagesReceived, s.BytesReceived, s.FirstMessage.Count, s.Duration.Count, s.Gaps.Count, s.Censored.Count, obs)
	}
	f, d := s.FirstMessage.P50, s.Duration
	if f == nil || f.NS <= 0 || f.LowerBound || d.P50 == nil || d.P90 == nil || d.P99 == nil || d.P50.LowerBound || d.P90.LowerBound || d.P99.LowerBound || d.P50.NS <= f.NS || d.P90.NS < d.P50.NS || d.P99.NS < d.P90.NS {
		return numbers{}, errors.New("missing, censored or inconsistent duration quantile")
	}
	return numbers{calls: m.Sent, first: time.Duration(f.NS), duration: [3]time.Duration{time.Duration(d.P50.NS), time.Duration(d.P90.NS), time.Duration(d.P99.NS)}}, nil
}

func ghzNumbers(raw []byte, obs stand.WatchStats) (numbers, error) {
	var r struct {
		Count        int
		Statuses     map[string]int `json:"statusCodeDistribution"`
		Errors       map[string]int `json:"errorDistribution"`
		Distribution []struct {
			Percentage int
			Latency    time.Duration
		} `json:"latencyDistribution"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return numbers{}, err
	}
	if err := checkOracle(obs); err != nil {
		return numbers{}, err
	}
	// ghz v0.121.0 serializes an empty map on a successful run.
	if r.Errors == nil {
		return numbers{}, errors.New("missing or null ghz errorDistribution")
	}
	if r.Count != obs.Started || r.Statuses["OK"] != r.Count || len(r.Statuses) != 1 || len(r.Errors) != 0 {
		return numbers{}, fmt.Errorf("ghz count=%d OK=%d status groups=%d error groups=%d; stand starts=%d", r.Count, r.Statuses["OK"], len(r.Statuses), len(r.Errors), obs.Started)
	}
	n := numbers{calls: r.Count}
	for i, p := range []int{50, 90, 99} {
		for _, q := range r.Distribution {
			if q.Percentage == p {
				n.duration[i] = q.Latency
				break
			}
		}
		if n.duration[i] <= 0 || i > 0 && n.duration[i] < n.duration[i-1] {
			return numbers{}, fmt.Errorf("missing or inconsistent ghz p%d", p)
		}
	}
	return n, nil
}

func compare(l, g numbers) error {
	var misses []error
	for i, p := range []int{50, 90, 99} {
		if (l.duration[i] - g.duration[i]).Abs() > tolerance {
			misses = append(misses, fmt.Errorf("whole-stream p%d: leettest %s vs ghz %s (tolerance %s)", p, l.duration[i], g.duration[i], tolerance))
		}
	}
	return errors.Join(misses...)
}
