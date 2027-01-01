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
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	// ErrFlow is a flow that cannot run as written.
	ErrFlow = errors.New("invalid flow")
	// ErrFlowsBreakpoint is flows together with a breakpoint search.
	ErrFlowsBreakpoint = errors.New("flows do not run in a breakpoint search yet")
	// ErrFlowMemory is pools that could hold more than MaxPoolBytes.
	ErrFlowMemory = errors.New("the pools could hold too much memory")
)

// The limits of a pool. A value is at most MaxPoolValueBytes long (a longer one
// is a bad reply, never cut), a pool keeps at most MaxPoolRecords records, and
// all the pools of a run together at most MaxPoolBytes by the worst case.
const (
	DefaultPoolRecords = 10_000
	MaxPoolRecords     = 1_000_000
	MaxPoolValueBytes  = 256
	MaxPoolBytes       = 256 << 20
)

// Flow is a set of parts that run at the same time, each at its own rate, and
// pass values to each other through pools: a part puts what a reply held into a
// pool, another takes a record out of it for its request.
type Flow struct {
	Name  string          `yaml:"name"`
	Pools map[string]Pool `yaml:"pools"`
	Parts []Part          `yaml:"parts"`
}

// Pool is the store of the records of one flow. MaxRecords is how many it
// keeps (0 in the file is DefaultPoolRecords, set by resolving); when it is full
// a record is replaced. Consume gives out each record once; otherwise a record
// may be taken again.
type Pool struct {
	MaxRecords int  `yaml:"max_records"`
	Consume    bool `yaml:"consume"`
}

// Part is one stage of a flow: a call with its own rps and duration, which may
// put values of its reply into pools and take records
// out of pools for its data. Put is pool, then field name, then the path in
// the reply; Take is a name for the record and the pool it comes from, and the
// data reads it as {{take.<name>.<field>}}.
type Part struct {
	Method     string                       `yaml:"method"`
	RPS        Rate                         `yaml:"rps"`
	Duration   time.Duration                `yaml:"duration"`
	StartAfter time.Duration                `yaml:"start_after,omitempty"`
	RawTimeout *time.Duration               `yaml:"timeout"`
	Templates  *bool                        `yaml:"templates"`
	Data       any                          `yaml:"data"`
	Put        map[string]map[string]string `yaml:"put"`
	Take       map[string]string            `yaml:"take"`
}

// FlowRef marks a call that is a part of a flow: where it came from, and what
// it puts and takes. Calls of a flow are made from its parts when the config is
// resolved, and run as any call does.
type FlowRef struct {
	Flow, Part int
	StartAfter time.Duration
	Put        map[string]map[string]string
	Take       map[string]string
}

// PoolFields are the field names of the records of pool, sorted: those the
// parts put into it. Empty when nothing puts into it.
func (f Flow) PoolFields(pool string) []string {
	var fields []string

	for _, part := range f.Parts {
		for name := range part.Put[pool] {
			fields = append(fields, name)
		}

		if len(fields) > 0 {
			break
		}
	}

	sort.Strings(fields)

	return fields
}

// expandFlows makes a call of each part of each flow and fills in the pools'
// default size. It checks nothing: the calls and the flows are validated as
// they are.
func (l *Load) expandFlows() {
	for fi := range l.Flows {
		flow := &l.Flows[fi]

		for name, pool := range flow.Pools {
			if pool.MaxRecords == 0 {
				pool.MaxRecords = DefaultPoolRecords
				flow.Pools[name] = pool
			}
		}

		for pi := range flow.Parts {
			part := &flow.Parts[pi]
			call := Call{
				Method: part.Method, RPS: part.RPS, Duration: part.Duration,
				RawTimeout: part.RawTimeout, Templates: part.Templates, Data: part.Data,
				Flow: &FlowRef{Flow: fi, Part: pi, StartAfter: part.StartAfter, Put: part.Put, Take: part.Take},
			}
			call.ResolveTimeout()
			l.Calls = append(l.Calls, call)
		}
	}
}

// validateFlows checks what is the flows' own: names, pools, what is put and
// taken, and the memory the pools may use. The rate, the duration and the
// method of a part are checked as those of any call.
func (l Load) validateFlows() []error {
	if len(l.Flows) == 0 {
		return nil
	}

	var errs []error

	if l.Breakpoint != nil {
		errs = append(errs, ErrFlowsBreakpoint)
	}

	var worst uint64

	seen := map[string]bool{}

	for fi, flow := range l.Flows {
		at := fmt.Sprintf("load.flows[%d]", fi)

		switch {
		case !validFlowName(flow.Name):
			errs = append(errs, fmt.Errorf("%w: %s: name %q must be letters, digits, - and _", ErrFlow, at, flow.Name))
		case seen[flow.Name]:
			errs = append(errs, fmt.Errorf("%w: %s: the name %q is used twice", ErrFlow, at, flow.Name))
		}

		seen[flow.Name] = true

		if len(flow.Parts) == 0 {
			errs = append(errs, fmt.Errorf("%w: %s: no parts", ErrFlow, at))
		}

		poolErrs, bytes := flow.validatePools(at)
		errs = append(errs, poolErrs...)
		worst += bytes

		for pi, part := range flow.Parts {
			where := fmt.Sprintf("%s.parts[%d]", at, pi)
			if !part.startFits(l.Ramp) {
				errs = append(errs, fmt.Errorf("%w: %s.start_after must be nonnegative and fit with ramp and duration", ErrFlow, where))
			}
			errs = append(errs, flow.validatePart(where, part)...)
		}
	}

	if worst > MaxPoolBytes {
		errs = append(errs, fmt.Errorf("%w: up to %d MiB, over the limit of %d MiB: lower max_records or put fewer values",
			ErrFlowMemory, worst>>20, uint64(MaxPoolBytes)>>20))
	}

	return errs
}

// startFits avoids wrapping when adding the active duration and the common ramp to an offset.
func (p Part) startFits(ramp time.Duration) bool {
	if p.StartAfter <= 0 {
		return p.StartAfter == 0
	}
	left := math.MaxInt64 - p.StartAfter
	duration := max(p.Duration, 0)
	return duration <= left && ramp <= left-duration
}

func validFlowName(name string) bool {
	if name == "" {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]
		if c != '-' && c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}

	return true
}

// validatePools checks the pools of a flow and returns the most memory they may
// hold: records, times values, times the longest value.
func (f Flow) validatePools(at string) (errs []error, worst uint64) {
	names := make([]string, 0, len(f.Pools))
	for name := range f.Pools {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		pool := f.Pools[name]
		where := fmt.Sprintf("%s.pools.%s", at, name)

		if !ValidExtractName(name) {
			errs = append(errs, fmt.Errorf("%w: %s: the name must be a letter or underscore and then letters, digits and underscores", ErrFlow, where))
		}

		if pool.MaxRecords < 0 || pool.MaxRecords > MaxPoolRecords {
			errs = append(errs, fmt.Errorf("%w: %s: max_records %d is not from 1 to %d", ErrFlow, where, pool.MaxRecords, MaxPoolRecords))

			continue
		}

		records := pool.MaxRecords
		if records == 0 {
			records = DefaultPoolRecords
		}

		fields := f.PoolFields(name)
		worst += uint64(records) * uint64(len(fields)) * MaxPoolValueBytes

		if len(fields) == 0 {
			errs = append(errs, fmt.Errorf("%w: %s: no part puts anything into it", ErrFlow, where))

			continue
		}

		for pi, part := range f.Parts {
			if got := slices.Sorted(maps.Keys(part.Put[name])); len(got) > 0 && !slices.Equal(got, fields) {
				errs = append(errs, fmt.Errorf("%w: %s.parts[%d].put.%s: the fields are %v, but another part puts %v: a record has the same fields wherever it comes from",
					ErrFlow, at, pi, name, got, fields))
			}
		}

		if !f.taken(name) {
			errs = append(errs, fmt.Errorf("%w: %s: nothing takes from it", ErrFlow, where))
		}
	}

	return errs, worst
}

// taken says some part takes from the pool.
func (f Flow) taken(pool string) bool {
	for _, part := range f.Parts {
		for _, from := range part.Take {
			if from == pool {
				return true
			}
		}
	}

	return false
}

func (f Flow) validatePart(at string, p Part) []error {
	var errs []error

	for pool, fields := range p.Put {
		if _, ok := f.Pools[pool]; !ok {
			errs = append(errs, fmt.Errorf("%w: %s.put: the pool %q is not declared in pools", ErrFlow, at, pool))

			continue
		}

		if len(fields) == 0 {
			errs = append(errs, fmt.Errorf("%w: %s.put.%s: name at least one field", ErrFlow, at, pool))
		}

		for name, path := range fields {
			if !ValidExtractName(name) || strings.TrimSpace(path) == "" {
				errs = append(errs, fmt.Errorf("%w: %s.put.%s.%s: a field is a name (letters, digits, _) and the path of a field of the reply", ErrFlow, at, pool, name))
			}
		}
	}

	aliases := map[string]int{}
	for _, pool := range p.Take {
		aliases[pool]++
	}

	for pool, n := range aliases {
		size := f.Pools[pool].MaxRecords
		if size == 0 {
			size = DefaultPoolRecords
		}

		if n > size {
			errs = append(errs, fmt.Errorf("%w: %s.take: %d names take different records from the pool %q, which keeps %d", ErrFlow, at, n, pool, size))
		}
	}

	var scan templateScan
	scan.walk("data", p.Data)

	for alias, pool := range p.Take {
		switch {
		case !ValidExtractName(alias):
			errs = append(errs, fmt.Errorf("%w: %s.take.%s: the name must be a letter or underscore and then letters, digits and underscores", ErrFlow, at, alias))
		case !f.hasPool(pool):
			errs = append(errs, fmt.Errorf("%w: %s.take.%s: the pool %q is not declared in pools", ErrFlow, at, alias, pool))
		case !readsAlias(scan.reads, alias):
			errs = append(errs, fmt.Errorf("%w: %s.take.%s: data never reads {{take.%s.<field>}}", ErrFlow, at, alias, alias))
		}
	}

	for name := range scan.reads {
		alias, field, isTake := strings.Cut(name, ".")
		if !isTake {
			continue
		}

		pool, declared := p.Take[alias]
		if !declared {
			errs = append(errs, fmt.Errorf("%w: %s: {{take.%s.%s}} but take has no %q", ErrFlow, at, alias, field, alias))

			continue
		}

		if !slices.Contains(f.PoolFields(pool), field) {
			errs = append(errs, fmt.Errorf("%w: %s: {{take.%s.%s}}: records of %q have the fields %v", ErrFlow, at, alias, field, pool, f.PoolFields(pool)))
		}
	}

	if len(p.Take) > 0 && (p.Templates == nil || !*p.Templates) {
		errs = append(errs, fmt.Errorf("%w: %s: take needs templates: true", ErrFlow, at))
	}

	return errs
}

func (f Flow) hasPool(name string) bool {
	_, ok := f.Pools[name]

	return ok
}

func readsAlias(reads map[string]bool, alias string) bool {
	for name := range reads {
		if strings.HasPrefix(name, alias+".") {
			return true
		}
	}

	return false
}
