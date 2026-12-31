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

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// CallsFromConfig turns the calls of a config into engine calls. A call with a
// dataset gets one empty payload per record and a counter of its own, made
// here once for the process: every run of a search goes on with it. The
// records go in later, in AttachMethods. A config that names a dataset whose
// records were never read (one from config.Parse) is an error here, never a
// call that sends empty messages under the file's name.
func CallsFromConfig(cfg *config.MasterConfig) ([]engine.Call, error) {
	calls := make([]engine.Call, 0, len(cfg.Load.Calls))

	var errs []error

	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		built := engine.Call{
			// gRPC sends /pkg.Service/Method; the config writes it without the slash.
			Method:  "/" + call.Method,
			Timeout: call.Timeout,
			Stages: []engine.Stage{{
				StartRPS:  int(call.RPS),
				TargetRPS: int(call.RPS),
				Duration:  call.Duration,
			}},
		}
		if cs := call.Stream; cs != nil {
			stream := &engine.StreamOptions{MaxDuration: cs.MaxDuration}
			if cs.MaxMessages != nil {
				stream.MaxMessages = *cs.MaxMessages
			}
			if cs.StallTimeout != nil {
				stream.StallTimeout = *cs.StallTimeout
			}
			built.Stream = stream
		}
		if call.Stages != nil {
			stages, err := profileStages(*call.Stages)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", call.Method, err))

				continue
			}
			built.Stages, built.Profile = stages, true
		}
		if len(call.Steps) > 0 {
			// The call is step 1; the steps carry no stages: the iteration is the
			// unit of the schedule, so the ramp and the warm-up stay on the call.
			// Their bodies (Payload, or Build for a templated step) come from
			// AttachMethods; without it a step sends the empty message.
			built.Scenario = call.Scenario
			steps, err := stepsFromConfig(call)
			if err != nil {
				errs = append(errs, err)

				continue
			}

			built.Next = steps
		}
		if cfg.Load.Ramp > 0 {
			// The ramp comes before the call's duration: it does not shorten it.
			built.Stages = append([]engine.Stage{{
				StartRPS:  0,
				TargetRPS: int(call.RPS),
				Duration:  cfg.Load.Ramp,
			}}, built.Stages...)
		}

		if call.Dataset != "" {
			if len(call.Records) == 0 {
				errs = append(errs, fmt.Errorf("%s: dataset %s: not read; load the config with LoadFile",
					call.Method, call.Dataset))

				continue
			}

			built.Payloads = make([][]byte, len(call.Records))
			counter, err := datasetCounter(call.DatasetOrder, call.DatasetSeed, call.DatasetWeights, len(call.Records))
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", call.Method, err))

				continue
			}
			built.Dataset = &engine.DatasetRef{File: call.Dataset, SHA256: call.DatasetSHA256, Counter: counter, Once: call.DatasetReuse != nil && !*call.DatasetReuse}
		}

		if call.TemplatesOn() {
			// Counts and builds nothing: the body needs a schema, which AttachMethods
			// brings and replaces this with; under -fake there is none.
			built.Template = engine.NewTemplate(call.AllTemplatePlaceholders(), 0, nil)
		}

		calls = append(calls, built)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return calls, nil
}

// profileStages compiles a call's stages; a config that was not validated and
// lacks a field is an error.
func profileStages(written []config.LoadStage) ([]engine.Stage, error) {
	stages := make([]engine.Stage, len(written))
	for k, s := range written {
		if s.Duration == nil || s.From == nil || s.To == nil {
			return nil, fmt.Errorf("%w: stages[%d] needs duration, from and to", config.ErrStages, k)
		}
		stages[k] = engine.Stage{StartRPS: int(*s.From), TargetRPS: int(*s.To), Duration: *s.Duration}
	}

	return stages, nil
}

// ExcludedWindow is the time from the start of a run that its statistics leave
// out: the ramp and then the warm-up. It is the engine's Warmup option and
// the live view's, never the report's echo of load.warmup.
func ExcludedWindow(cfg *config.MasterConfig) time.Duration {
	return cfg.Load.Ramp + cfg.Load.Warmup
}

// datasetCounter is the counter of a dataset call: the file's order, a random
// one, or a record picked for every request. An order or a pick that draws
// without a seed in the config draws one here, once per call, so that the report
// can name it.
func datasetCounter(order *string, seed *int64, weights *[]int64, records int) (*engine.RecordCounter, error) {
	if order == nil || *order == config.DatasetOrderFile {
		return engine.NewRecordCounter(), nil
	}

	var at uint64
	if seed != nil {
		at = uint64(*seed) //nolint:gosec // config validation keeps dataset_seed in 0 to 2^53-1 (ErrDatasetSeed)
	} else {
		var raw [8]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return nil, fmt.Errorf("draw a seed: %w", err)
		}
		at = binary.LittleEndian.Uint64(raw[:]) & engine.MaxShuffleSeed
	}

	switch *order {
	case config.DatasetOrderZipf:
		return engine.NewZipfCounter(records, at), nil
	case config.DatasetOrderWeighted:
		// Without this check a counter with no table would walk the file.
		if weights == nil || len(*weights) != records {
			return nil, config.ErrDatasetWeights
		}

		return engine.NewWeightedCounter(records, at, *weights), nil
	}

	return engine.NewShuffledCounter(records, at), nil
}

// stepsFromConfig is the steps of a call as engine steps. A step with a dataset
// gets one empty payload per record and a counter of its own, as a call does;
// its records go in later, in AttachMethods. A dataset whose records were never
// read is an error, as the call's is.
func stepsFromConfig(call *config.Call) ([]engine.Step, error) {
	steps := make([]engine.Step, len(call.Steps))

	var errs []error

	for k := range call.Steps {
		step := &call.Steps[k]
		steps[k] = engine.Step{Method: "/" + step.Method, Timeout: step.Timeout}

		if step.Dataset == "" {
			continue
		}
		if len(step.Records) == 0 {
			errs = append(errs, fmt.Errorf("%s: steps[%d]: dataset %s: not read; load the config with LoadFile",
				call.Method, k, step.Dataset))

			continue
		}

		counter, err := datasetCounter(step.DatasetOrder, step.DatasetSeed, nil, len(step.Records))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: steps[%d]: %w", call.Method, k, err))

			continue
		}

		steps[k].Payloads = make([][]byte, len(step.Records))
		steps[k].Dataset = &engine.DatasetRef{File: step.Dataset, SHA256: step.DatasetSHA256, Counter: counter}
	}

	return steps, errors.Join(errs...)
}

// displayMethod shows a method the way the config names it: the engine carries
// the gRPC path, which differs only by the leading slash.
func displayMethod(method string) string {
	return strings.TrimPrefix(method, "/")
}

// ServiceLabel is what the header calls the run: the name the config gives it;
// otherwise the one service all its methods belong to, by its short name;
// otherwise the config file's name, which is the collection name by default.
func ServiceLabel(cfg *config.MasterConfig, configPath string) string {
	if cfg.Name != nil {
		return *cfg.Name
	}

	service := ""

	for i := range cfg.Load.Calls {
		full, _, _ := strings.Cut(cfg.Load.Calls[i].Method, "/")
		if service != "" && full != service {
			base := filepath.Base(configPath)
			if label := strings.TrimSuffix(base, filepath.Ext(base)); label != "" {
				return label
			}

			return base
		}
		service = full
	}

	return service[strings.LastIndex(service, ".")+1:]
}
