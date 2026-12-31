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

package config

import (
	"math"

	"github.com/yhgrwav/leettest/pkg/threshold"
)

func readStreamRules(v any, plan passPlan) (*threshold.StreamRules, error) {
	if plan.stream == nil {
		return nil, passErr("pass.streaming needs a call with stream settings")
	}
	raw, ok := v.(map[string]any)
	if !ok || len(raw) == 0 {
		return nil, passErr("pass.streaming needs a mapping with at least one limit")
	}
	rules := new(threshold.StreamRules)
	for _, name := range sortedKeys(raw) {
		key := threshold.Key("streaming." + name)
		value := raw[name]
		switch key {
		case threshold.FirstMessageP99, threshold.StreamDurationP99, threshold.GapP50, threshold.GapP95, threshold.GapP99:
			duration, err := plan.latencyLimit(key, value)
			if err != nil {
				return nil, err
			}
			switch key {
			case threshold.FirstMessageP99:
				rules.FirstMessageP99 = duration
			case threshold.StreamDurationP99:
				rules.DurationP99 = duration
			case threshold.GapP50:
				rules.GapP50 = duration
			case threshold.GapP95:
				rules.GapP95 = duration
			case threshold.GapP99:
				rules.GapP99 = duration
			}
		case threshold.UnexpectedBreaks, threshold.Stalled:
			n, valid := streamCount(value)
			if !valid {
				return nil, passErr("pass.%s needs a nonnegative whole count", key)
			}
			if key == threshold.Stalled {
				if plan.stream.StallTimeout == nil {
					return nil, passErr("pass.%s needs stream.stall_timeout", key)
				}
				rules.MaxStalled = &n
			} else {
				rules.MaxUnexpectedBreaks = &n
			}
		case threshold.MessagesPerSecond:
			n, valid := streamRate(value)
			if !valid {
				return nil, passErr("pass.%s needs a finite nonnegative rate", key)
			}
			rules.MinMessagesPerSecond = &n
		default:
			return nil, passErr("pass.%s is not a streaming limit", key)
		}
	}
	return rules, nil
}

func streamCount(raw any) (int, bool) {
	switch x := raw.(type) {
	case int:
		return x, x >= 0
	case int64:
		if x >= 0 && uint64(x) <= uint64(math.MaxInt) {
			return int(x), true
		}
	case uint64:
		if x <= uint64(math.MaxInt) {
			return int(x), true
		}
	}
	return 0, false
}

func streamRate(v any) (float64, bool) {
	if x, ok := v.(float64); ok {
		return x, x >= 0 && !math.IsNaN(x) && !math.IsInf(x, 0)
	}
	n, ok := streamCount(v)
	return float64(n), ok
}
