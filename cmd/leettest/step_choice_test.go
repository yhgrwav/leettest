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
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — repeat pins seeds once per step, including an explicit zero.
func TestStepChoiceRepeatSeeds(t *testing.T) {
	cfg := &config.MasterConfig{Load: config.Load{Calls: []config.Call{{Steps: []config.Step{
		{DatasetOrder: new("weighted")},
		{DatasetOrder: new("zipf")},
		{DatasetOrder: new("zipf"), DatasetSeed: new(int64(0))},
		{DatasetOrder: new("file")},
	}}}}}
	if err := pinSeeds(cfg); err != nil {
		t.Fatal(err)
	}
	steps := cfg.Load.Calls[0].Steps
	if steps[0].DatasetSeed == nil || steps[1].DatasetSeed == nil || steps[2].DatasetSeed == nil || *steps[2].DatasetSeed != 0 || steps[3].DatasetSeed != nil {
		t.Fatal("unexpected seed values")
	}
	for _, s := range steps[:2] {
		if *s.DatasetSeed < 0 || *s.DatasetSeed > config.MaxDatasetSeed {
			t.Fatal("out of range seed")
		}
	}
	one, two := *steps[0].DatasetSeed, *steps[1].DatasetSeed
	if err := pinSeeds(cfg); err != nil {
		t.Fatal(err)
	}
	if *steps[0].DatasetSeed != one || *steps[1].DatasetSeed != two {
		t.Fatal("repeat changed a pinned seed")
	}
}
