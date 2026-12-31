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
	"context"
	"errors"
	"fmt"
	"sort"
	"sync/atomic"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// Flows are the pools of a run, made once by AttachFlows and read by the
// report. Nil when the config has no flows.
type Flows struct {
	list []flowPools
}

type flowPools struct {
	name   string
	pools  []*pool
	takers []*taker
	leaves map[string][]protoreflect.FieldDescriptor
}

// PoolReport is what a pool did over the process: records put, taken, replaced
// by newer ones when it was full, and the takes that found too few records (the
// ticks skipped); Peak is the most it held at once.
type PoolReport struct {
	Name                               string
	Max                                int
	Consume                            bool
	Put, Taken, Displaced, Empty, Peak int
}

// FlowReport is the pools of one flow, in name order. Starved are the parts
// whose every tick found too few records: they sent nothing.
type FlowReport struct {
	Name    string
	Pools   []PoolReport
	Starved []StarvedPart
}

// StarvedPart is a part by its place in the flow and its method.
type StarvedPart struct {
	Part   int
	Method string
}

// taker counts the ticks of a part that takes: those that found their records
// and those skipped for lack of them.
type taker struct {
	part          StarvedPart
	went, skipped atomic.Int64
}

// Report is the counters of every pool; nil for no flows.
func (f *Flows) Report() []FlowReport {
	if f == nil {
		return nil
	}

	out := make([]FlowReport, len(f.list))

	for i, flow := range f.list {
		out[i].Name = flow.name

		for _, p := range flow.pools {
			s := p.snapshot()
			out[i].Pools = append(out[i].Pools, PoolReport{
				Name: p.name, Max: p.max, Consume: p.consume,
				Put: s.put, Taken: s.taken, Displaced: s.displaced, Empty: s.empty, Peak: s.peak,
			})
		}

		for _, t := range flow.takers {
			if t.went.Load() == 0 && t.skipped.Load() > 0 {
				out[i].Starved = append(out[i].Starved, t.part)
			}
		}
	}

	return out
}

func (f *flowPools) pool(name string) *pool {
	for _, p := range f.pools {
		if p.name == name {
			return p
		}
	}

	return nil
}

// AttachFlows makes the pools of the config's flows and gives each call that is
// a part of a flow what it needs: a Put that keeps what its reply held, a Gate
// that takes records for the request, a body made from them. calls and methods
// are those AttachMethods got and returned, in the same order; it fills in the
// methods of the flow calls. Every path of a put, every field a data reads and
// every type that must fit is checked here, before the load.
func AttachFlows(
	ctx context.Context, resolver descriptor.Resolver, cfg *config.MasterConfig,
	calls []engine.Call, methods []*descriptor.Method,
) (*Flows, error) {
	if len(cfg.Load.Flows) == 0 {
		return nil, nil //nolint:nilnil // no flows is no pools, and not a failure
	}

	flows := &Flows{list: make([]flowPools, len(cfg.Load.Flows))}

	for fi, flow := range cfg.Load.Flows {
		names := make([]string, 0, len(flow.Pools))
		for name := range flow.Pools {
			names = append(names, name)
		}

		sort.Strings(names)

		flows.list[fi] = flowPools{name: flow.Name, leaves: map[string][]protoreflect.FieldDescriptor{}}

		for _, name := range names {
			conf := flow.Pools[name]
			flows.list[fi].pools = append(flows.list[fi].pools, newPool(name, flow.PoolFields(name), conf.MaxRecords, conf.Consume))
		}
	}

	var errs []error

	resolved := make([]*descriptor.Method, len(cfg.Load.Calls))

	// Producers first: a consumer needs the type of each field they put.
	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		if call.Flow == nil {
			continue
		}

		method, err := resolver.Resolve(ctx, call.Method)
		if err != nil {
			errs = append(errs, fmt.Errorf("flow %q, part %d (%s): %w", flows.list[call.Flow.Flow].name, call.Flow.Part, call.Method, err))

			continue
		}

		if method.ServerStreaming {
			errs = append(errs, fmt.Errorf("flow %q, part %d (%s): server-streaming requires a standalone call with stream.max_duration", flows.list[call.Flow.Flow].name, call.Flow.Part, call.Method))
			continue
		}
		resolved[i], methods[i] = method, method

		if len(call.Flow.Put) > 0 {
			errs = append(errs, attachPut(&flows.list[call.Flow.Flow], i, call, method, &calls[i])...)
		}
	}

	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		if call.Flow == nil || resolved[i] == nil {
			continue
		}

		errs = append(errs, attachBody(&flows.list[call.Flow.Flow], i, call, resolved[i], &calls[i])...)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return flows, nil
}

// attachPut makes the Put of a call: for each pool it puts into, the values of
// the paths its reply is read at, as one record.
func attachPut(flow *flowPools, i int, call *config.Call, method *descriptor.Method, built *engine.Call) []error {
	var (
		errs []error
		puts []putInto
	)

	poolNames := make([]string, 0, len(call.Flow.Put))
	for name := range call.Flow.Put {
		poolNames = append(poolNames, name)
	}

	sort.Strings(poolNames)

	for _, name := range poolNames {
		p := flow.pool(name)
		at := fmt.Sprintf("flow %q, part %d (%s), put.%s", flow.name, call.Flow.Part, call.Method, name)
		into := map[string]extractPlace{}

		run, extractErrs := extractSources(method, at, call.Flow.Put[name], into)
		errs = append(errs, extractErrs...)

		if run == nil || len(extractErrs) > 0 {
			continue
		}

		leaves := make([]protoreflect.FieldDescriptor, len(p.fields))
		for k, field := range p.fields {
			leaves[k] = into[field].leaf
		}

		if known := flow.leaves[name]; known != nil {
			for k, field := range p.fields {
				if known[k].Kind() != leaves[k].Kind() {
					errs = append(errs, fmt.Errorf("%w: %s: field %s is %s here and %s in another part: a record has one type for each field",
						config.ErrFlow, at, field, leaves[k].Kind(), known[k].Kind()))
				}
			}
		} else {
			flow.leaves[name] = leaves
		}

		puts = append(puts, putInto{pool: p, width: len(p.fields), run: run})
	}

	if len(errs) > 0 || len(puts) == 0 {
		return errs
	}

	built.KeepResponse = true
	built.Put = func(resp []byte) error { return putAll(puts, resp) }

	return errs
}

// putInto is what a part puts into one pool: run reads the width values of a
// record out of the reply.
type putInto struct {
	pool  *pool
	width int
	run   func(resp []byte, vals []string) error
}

// putAll puts a record into each pool, or, when the reply lacks a value of any
// of them or has one too long, into none.
func putAll(puts []putInto, resp []byte) error {
	records := make([][]string, len(puts))

	for i, put := range puts {
		records[i] = make([]string, put.width)
		if err := put.run(resp, records[i]); err != nil {
			return err
		}
		if err := put.pool.check(records[i], config.MaxPoolValueBytes); err != nil {
			return err
		}
	}

	for i, put := range puts {
		put.pool.store(records[i])
	}

	return nil
}

// takeGroup is the records one pool gives a part: one for each name that takes
// from it, written at the places of vals the names read.
type takeGroup struct {
	pool    *pool
	offsets []int
}

// attachBody makes the body of a part: a template that reads the records its
// Gate took, a plain template, or a fixed body.
func attachBody(flow *flowPools, i int, call *config.Call, method *descriptor.Method, built *engine.Call) []error {
	at := fmt.Sprintf("flow %q, part %d (%s)", flow.name, call.Flow.Part, call.Method)

	if len(call.Flow.Take) == 0 {
		return attachPlainBody(call, method, built)
	}

	aliases := make([]string, 0, len(call.Flow.Take))
	for alias := range call.Flow.Take {
		aliases = append(aliases, alias)
	}

	sort.Strings(aliases)

	var (
		errs    []error
		sources = map[string]extractPlace{}
		groups  []takeGroup
		width   int
	)

	byPool := map[string]int{}

	for _, alias := range aliases {
		name := call.Flow.Take[alias]
		p := flow.pool(name)
		leaves := flow.leaves[name]

		if leaves == nil {
			// The producers of this pool did not compile: said already.
			return errs
		}

		for k, field := range p.fields {
			sources[alias+"."+field] = extractPlace{leaf: leaves[k], index: width + k, path: name + "." + field}
		}

		g, seen := byPool[name]
		if !seen {
			g = len(groups)
			byPool[name] = g
			groups = append(groups, takeGroup{pool: p})
		}

		groups[g].offsets = append(groups[g].offsets, width)
		width += len(p.fields)
	}

	builder, limit, err := compileTemplate(method, at, call.Data, sources)
	if err != nil {
		return append(errs, err)
	}

	// Gate and the body are called one after the other by the one goroutine that
	// hands this call out, so the values the Gate wrote are the body's.
	vals := make([]string, width)
	for k := range vals {
		vals[k] = "0"
	}

	ticks := &taker{part: StarvedPart{Part: call.Flow.Part, Method: call.Method}}
	flow.takers = append(flow.takers, ticks)

	built.Gate = func() bool {
		if !takeAll(groups, vals) {
			ticks.skipped.Add(1)

			return false
		}

		ticks.went.Add(1)

		return true
	}
	built.Template = engine.NewTemplate(call.AllTemplatePlaceholders(), limit, func(seq uint64) []byte {
		return builder.buildWith(seq, vals)
	})

	return errs
}

// attachPlainBody is the body of a part that takes nothing: as a call's own.
func attachPlainBody(call *config.Call, method *descriptor.Method, built *engine.Call) []error {
	if call.Data == nil {
		return nil
	}

	if call.TemplatesOn() {
		tpl, err := buildTemplate(method, call)
		if err != nil {
			return []error{err}
		}

		built.Template = tpl

		return nil
	}

	body, err := requestBody(method.UnmarshalOptions(), method.Input, call.Data)
	if err != nil {
		return []error{fmt.Errorf("%w: %s: %w", ErrRequestData, call.Method, err)}
	}

	built.Payload = body

	return nil
}

// takeAll takes the records of every group into vals. If one pool is short,
// nothing is taken: what the others gave is returned, so a skipped tick costs a
// consuming pool no record.
func takeAll(groups []takeGroup, vals []string) bool {
	taken := make([][]record, 0, len(groups))

	for _, g := range groups {
		recs, ok := g.pool.take(len(g.offsets))
		if !ok {
			for k, got := range taken {
				groups[k].pool.giveBack(got)
			}

			return false
		}

		taken = append(taken, recs)

		for a, rec := range recs {
			copy(vals[g.offsets[a]:], rec.vals)
		}
	}

	return true
}
