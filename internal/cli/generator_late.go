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
	"math"
	"slices"
	"strings"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// reasonGeneratorLate is the invalid_reasons name of a run whose p99 tail the
// generator's lag decided.
const reasonGeneratorLate = "generator_late"

// GeneratorLate says the generator's lag decided the run's p99 tail
// (engine.Report.GeneratorDecidedTail): the wait verdict names the generator
// and a method with enough observations for its p99 to be more than the
// maximum was moved by it, or the generator left calls unsent; or the generator
// left a hundredth of some method's calls unsent (engine.MethodReport.LeftShare)
// whoever the verdict names. Such latencies
// include the delay of this machine, so the run is invalid. A step of a
// breaking-point search is never late in this sense: the search ends on the
// generator with its own cause.
func GeneratorLate(run RunReport) bool {
	return !run.searchStep && run.GeneratorDecidedTail()
}

// The names of the limits in GeneratorLimit and in the JSON.
const (
	limitGOMAXPROCS = "gomaxprocs"
	limitCPUQuota   = "cpu_quota"
	limitCPU        = "cpu"
	limitSchedule   = "schedule"
	limitUnknown    = "unknown"
)

const limitAdvice = "lower the rate, or split it over several machines." // lang:key

// cpuNotMeasuredLine is the verdict's last line when the generator's CPU is not
// known: nothing can be said of what limited it.
const cpuNotMeasuredLine = "The generator's CPU was not measured for a whole second and the report cannot name the limit: lower the rate, or split it over several machines." // lang:key

// GeneratorLimit names the limit of its own the generator hit in a
// generator_late run: gomaxprocs, cpu_quota, cpu, schedule or unknown. ok is
// false when the run is not generator_late. Every limit but unknown needs the
// generator's CPU measured for at least one whole second.
func GeneratorLimit(run RunReport) (limit string, ok bool) {
	limit, _, ok = English.generatorLimitLine(run)

	return limit, ok
}

// generatorLimitLine is GeneratorLimit and the last line of the verdict for
// it. The first match wins: the user lowered GOMAXPROCS and the CPU was busy;
// the cgroup quota is below the CPUs and the CPU was busy; the CPU was busy;
// the CPU was quiet and the schedule not exact; else unknown. A lowered
// GOMAXPROCS with a quiet CPU is no limit: the Ps that were there stood idle.
// A passport quota that is not a positive finite number is no quota (usableQuota);
// the gomaxprocs line names the quota only when it is below the CPUs.
func (l ReportLanguage) generatorLimitLine(run RunReport) (limit, line string, ok bool) {
	if !GeneratorLate(run) {
		return "", "", false
	}

	cpu := run.GeneratorCPU
	if cpu == nil || cpu.Counted == 0 {
		return limitUnknown, l.text(cpuNotMeasuredLine), true
	}

	busy := cpu.BusySeconds > 0

	if p := run.Passport; p != nil {
		reach := p.NumCPU

		// The ceiling is compared as a float: a quota too big for an int is no
		// limit, not a wrapped one.
		quota, hasQuota := usableQuota(p.CPUQuota)
		belowCPUs := hasQuota && math.Ceil(quota) < float64(p.NumCPU)
		if belowCPUs {
			reach = int(math.Ceil(quota))
		}

		if busy && p.GOMAXPROCS < reach {
			quotaWords := ""
			if belowCPUs {
				quotaWords = l.format(", quota %s", quotaCoresText(quota))
			}

			return limitGOMAXPROCS, l.format("The generator ran on GOMAXPROCS %d of %d CPUs%s: raise GOMAXPROCS, %s",
				p.GOMAXPROCS, p.NumCPU, quotaWords, l.text(limitAdvice)), true
		}

		if busy && belowCPUs {
			return limitCPUQuota, l.format("The generator used 90%% or more of its CPU quota (%s of %d CPUs) in %d of %d s: raise the quota, %s",
				quotaCoresText(quota), p.NumCPU, cpu.BusySeconds, cpu.Counted, l.text(limitAdvice)), true
		}
	}

	if busy {
		return limitCPU, l.format("The generator used 90%% or more of the %s available to it in %d of %d s: %s",
			l.coresText(cpu.AvailableCores), cpu.BusySeconds, cpu.Counted, l.text(limitAdvice)), true
	}

	if reasons, fixes := l.scheduleAdvice(run); reasons != "" {
		return limitSchedule, l.format("The generator's CPU was not busy, and the schedule is not exact here (%s): %s, or lower the rate.", reasons, fixes), true
	}

	return limitUnknown, l.format("The generator's CPU was not busy and the report cannot name the limit: %s", l.text(limitAdvice)), true
}

// scheduleAdvice is the reasons the run's schedule was not exact in the words
// of the schedule line, and what to change for them, once for each fix, both
// in the order of the line; "" for an exact schedule.
func (l ReportLanguage) scheduleAdvice(run RunReport) (reasons, fixes string) {
	host := scheduleHost(run.Passport)

	var words, fix []string

	for _, reason := range scheduleOrder {
		if !slices.Contains(run.ScheduleNotExact, reason) {
			continue
		}

		words = append(words, l.scheduleWords(reason, host))

		text := l.text("run from Linux")
		if reason == engine.ScheduleGOMAXPROCS {
			text = l.text("set GOMAXPROCS to 2 or more")
		}
		if !slices.Contains(fix, text) {
			fix = append(fix, text)
		}
	}

	return strings.Join(words, ", "), strings.Join(fix, ", ")
}

// generatorLimitJSON is the generator_limit key: nil when the run is not
// generator_late.
func generatorLimitJSON(run RunReport) *string {
	limit, ok := GeneratorLimit(run)
	if !ok {
		return nil
	}

	return &limit
}

// generatorLateHeading is the verdict sentence of a late generator, up to the
// advice. It names the methods engine.MethodReport.LateByGenerator picks: those
// the lag moved with enough observations and those that lost calls to the
// generator, in the report's order. limitLine is the last line, the limit the
// generator hit (generatorLimitLine).
func (l ReportLanguage) generatorLateHeading(report engine.Report, limitLine string) string {
	var names []string
	for i := range report.Methods {
		if m := &report.Methods[i]; m.LateByGenerator() {
			names = append(names, displayMethod(m.Method))
		}
	}
	if len(names) == 0 {
		// Not reachable from an engine report: a verdict on the generator has a
		// moved method or a method that lost calls. An empty list would read as
		// no one.
		for i := range report.Methods {
			names = append(names, displayMethod(report.Methods[i].Method))
		}
	}

	var b strings.Builder
	b.WriteString(l.format("invalid run: the generator fell behind its schedule and decided the p99 tail of %s: start lag p99 %s, max %s",
		strings.Join(names, ", "), formatQuantile(startLagP99(report)), formatDuration(report.StartLagMax)))
	b.WriteString(l.format(", tail: %d generator / %d stream / %d connection calls",
		report.GeneratorTailCalls, report.StreamTailCalls, report.ConnectionTailCalls))
	if n := report.NotSentGenerator; n > 0 {
		b.WriteString(l.format(", %d calls never sent", n))
	}
	b.WriteString(l.text(".\nThe latencies include this machine's delay and do not measure the target.\n") +
		limitLine)

	return b.String()
}

// generatorShareHeading is the verdict sentence of a run the generator left
// calls unsent in at the share (engine.MethodReport.LeftShare) while the wait
// verdict names another cause: it says what the generator did, not that it
// decided the p99 tail, which tail_wait_cause would contradict. It names the
// methods at the share by their own counts.
func (l ReportLanguage) generatorShareHeading(report engine.Report, limitLine string) string {
	var list []string
	for i := range report.Methods {
		if m := &report.Methods[i]; m.LeftShare() {
			list = append(list, l.format("%s (%d of %d)", displayMethod(m.Method), m.NotSentGenerator, m.Sent+m.NotSent))
		}
	}

	return l.format("invalid run: the generator fell behind its schedule and never sent 1%% or more of the calls of %s: start lag p99 %s, max %s.\n"+
		"The latencies include this machine's delay and do not measure the target.\n%s",
		strings.Join(list, ", "), formatQuantile(startLagP99(report)), formatDuration(report.StartLagMax), limitLine)
}
