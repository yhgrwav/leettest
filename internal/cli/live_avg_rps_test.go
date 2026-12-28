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
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// liveAvgSnapshot is the spec's second frame: 100 requests went out in the
// first measured second and 300 more in the second, so the average since
// start is 400 / 2 = 200 while the target sums to 500. The last second alone
// would read 300; the target would read 500. Both are wrong readings of the
// average field.
func liveAvgSnapshot() engine.Snapshot {
	return engine.Snapshot{
		Elapsed: 2 * time.Second, Total: 10 * time.Second, Sent: 400, RPS: 200,
		P50: exact(10), P90: exact(20), P99: exact(95),
		Methods: []engine.MethodSnapshot{
			{Method: "pkg.Svc/One", Sent: 240, RPS: 120, TargetRPS: 300},
			{Method: "pkg.Svc/Two", Sent: 160, RPS: 80, TargetRPS: 200},
		},
	}
}

// avgPanel is a run panel drawing one snapshot, histories pushed the way
// refresh pushes them: every point is the average at its moment.
func avgPanel(t *testing.T, s engine.Snapshot) *runPanel {
	t.Helper()

	p := newRunPanel(0)
	p.text, p.styles, p.width = NewText(), newStyles(ThemeFor("aurora", ModeDark)), 80
	p.snapshot = s
	p.overall.push(s.RPS, s.P50, s.P90, s.P99)
	for _, method := range s.Methods {
		h := &history{}
		h.push(method.RPS, method.P50, method.P90, method.P99)
		p.perMethod[method.Method] = h
	}

	return &p
}

// assertAvgField checks one labelled reading of the live view: the stat line
// carries "label value" (or the gauge's padded label before it), and no
// forbidden number stands in that field's place. The chart's scale may name
// other numbers; only the labelled field is checked.
func assertAvgField(t *testing.T, screen, label, value string, forbidden ...string) {
	t.Helper()

	padded := padRight(label, sparkLabelWidth)
	found := false
	for _, line := range strings.Split(screen, "\n") {
		// The stat line carries "label value"; the gauge and the spark carry
		// the padded label before their bar, the reading after it.
		if i := strings.Index(line, label+" "); i >= 0 && !strings.Contains(line, padded) {
			found = true
			rest := line[i+len(label)+1:]
			if !strings.HasPrefix(rest, value) {
				t.Errorf("the %s field reads %q, want %s", label, rest, value)
			}
			for _, bad := range forbidden {
				if strings.HasPrefix(rest, bad) {
					t.Errorf("%s stands in the %s field's place: %q", bad, label, line)
				}
			}
		}
		if strings.Contains(line, padded) {
			found = true
			// The reading is after the bar; IndexAny counts bytes, so cut on
			// runes to keep multibyte block glyphs out of the reading.
			runes := []rune(line)
			cut := 0
			for i, r := range runes {
				if strings.ContainsRune("░█▒▓.", r) {
					cut = i + 1
				}
			}
			reading := strings.TrimSpace(string(runes[cut:]))
			if !strings.HasPrefix(reading, value) {
				t.Errorf("the %s chart reads %q, want %s", label, reading, value)
			}
			for _, bad := range forbidden {
				if strings.HasPrefix(reading, bad) {
					t.Errorf("%s stands in the %s chart's place: %q", bad, label, line)
				}
			}
		}
	}
	if !found {
		t.Errorf("no %q reading in\n%s", label, screen)
	}
}

// Ground: contract — the plain line names the average since start: sent 400
// with avg rps 200 at a target of 500, never the last second's 300 nor the
// target itself.
func TestLiveAvg_PlainLineNamesTheAverageSinceStart(t *testing.T) {
	line := plainLine(liveAvgSnapshot())

	if !strings.Contains(line, "sent 400") {
		t.Errorf("no sent count in %q", line)
	}
	if !strings.Contains(line, "avg rps 200") {
		t.Errorf("want the average since start labelled avg rps: %q", line)
	}
	if strings.Contains(line, "rps 300") || strings.Contains(line, "rps 500") {
		t.Errorf("the last second or the target stands in the average's place: %q", line)
	}
}

// Ground: contract — a warmup second before the measured ones changes
// nothing: the warmup line shows the warmup sends without any rps, and the
// first measured line already carries the average label.
func TestLiveAvg_PlainWarmupLineHasNoRateAndMeasuredLineIsLabelled(t *testing.T) {
	warm := engine.Snapshot{Elapsed: time.Second, Warmup: 2 * time.Second, WarmupSent: 50, InFlight: 3}
	line := plainLine(warm)
	if !strings.Contains(line, "warming up: 50 sent") {
		t.Errorf("warmup sends missing from %q", line)
	}
	if strings.Contains(line, "rps") {
		t.Errorf("the warmup line shows a rate: %q", line)
	}

	s := liveAvgSnapshot()
	s.Warmup = 2 * time.Second
	s.Elapsed = 4 * time.Second // two warmup seconds, then the same two measured ones
	if line := plainLine(s); !strings.Contains(line, "avg rps 200") {
		t.Errorf("after warmup the average is not labelled: %q", line)
	}
}

// Ground: contract — the summary's stat line, gauge and spark all denote the
// average since start, whole run: 200 at a target of 500, each chart point
// the average at its snapshot moment.
func TestLiveAvg_SummaryStatGaugeAndSparkDenoteTheAverage(t *testing.T) {
	p := avgPanel(t, liveAvgSnapshot())
	body := p.summary(contentWidth(80))

	assertAvgField(t, body, "avg rps", "200", "300", "500")
	if strings.Contains(body, "rate ") || strings.HasPrefix(strings.TrimSpace(body), "rate") {
		t.Errorf("the spark still calls the average a rate:\n%s", body)
	}
	// The gauge keeps the target beside the average only as its scale: the
	// reading itself is the average.
	if !strings.Contains(body, "200") {
		t.Errorf("the gauge lost the average:\n%s", body)
	}
}

// Ground: contract — the method panel reads its own window: 120 sent over a
// 2s method plan inside a 4s common window is 60, not the common window's
// 30; the target stays beside it as the plan's rate.
func TestLiveAvg_MethodPanelUsesItsOwnWindow(t *testing.T) {
	s := engine.Snapshot{
		Elapsed: 4 * time.Second, Total: 10 * time.Second, Sent: 400, RPS: 100,
		Methods: []engine.MethodSnapshot{
			{Method: "pkg.Svc/One", Sent: 120, RPS: 60, TargetRPS: 100},
		},
	}
	p := avgPanel(t, s)
	body := p.method(contentWidth(80), 0)

	assertAvgField(t, body, "avg rps", "60", "30", "100")
	if !strings.Contains(body, "60 / 100") {
		t.Errorf("the gauge must keep the target beside the average: \n%s", body)
	}
}

// Ground: contract — the search's overall panel is the same summary: the
// average label reaches it too, while the header's planned step rate keeps
// its own meaning.
func TestLiveAvg_SearchOverallPanelInheritsTheAverageLabel(t *testing.T) {
	m := testSearchModel(t)
	send(m, searchRunMsg{eng: stepEngine(t, 500), run: breakpoint.Run{RPS: 500, Kind: breakpoint.RateStep, Step: 1, Steps: 6}})
	m.base.snapshot = liveAvgSnapshot()
	m.base.overall.push(200, exact(10), exact(20), exact(95))

	screen := m.View()
	if !strings.Contains(screen, "avg rps") {
		t.Errorf("the search's overall panel does not name the average:\n%s", screen)
	}
	if !strings.Contains(screen, "500 rps") {
		t.Errorf("the header lost its planned step rate:\n%s", screen)
	}
}

// Ground: contract — on a narrow frame the label and its value go together:
// when the line cannot hold them, the whole avg rps field drops, never a
// clipped "avg" or a value without its label. Where it fits, it stays whole.
func TestLiveAvg_NarrowFrameDropsTheWholeAverageField(t *testing.T) {
	for _, width := range []int{minWidth, 62, 80, 120} {
		p := avgPanel(t, liveAvgSnapshot())
		p.snapshot.Sent, p.snapshot.InFlight = 1_000_000, 1_000_000

		body := p.summary(contentWidth(width))
		line := statLineWith(t, body, p.text.InFlight())
		if strings.Contains(line, "rps") && !strings.Contains(line, "avg rps ") {
			t.Errorf("width %d: the value stayed without its label: %q", width, line)
		}
		if strings.Contains(line, "avg") && !strings.Contains(line, "avg rps ") {
			t.Errorf("width %d: a clipped average label survived the drop: %q", width, line)
		}
		if w := lipgloss.Width(line); w > contentWidth(width) {
			t.Errorf("width %d: the stat line is %d wide, the frame leaves %d: %q", width, w, contentWidth(width), line)
		}
	}
}

// Ground: contract — a zero sending window reads zero, never NaN or Inf, and
// the label stays on it.
func TestLiveAvg_ZeroWindowReadsZeroWithoutNaN(t *testing.T) {
	s := engine.Snapshot{Elapsed: time.Second, Total: 10 * time.Second}
	if line := plainLine(s); !strings.Contains(line, "avg rps 0") {
		t.Errorf("zero window not labelled zero: %q", line)
	}

	p := avgPanel(t, s)
	for name, body := range map[string]string{"summary": p.summary(76), "method": p.method(76, 0)} {
		if strings.Contains(body, "NaN") || strings.Contains(body, "Inf") {
			t.Errorf("%s shows NaN/Inf on a zero window:\n%s", name, body)
		}
	}
	if body := p.summary(76); !strings.Contains(body, "avg rps 0") {
		t.Errorf("the summary lost the zero average:\n%s", body)
	}
}

// Ground: contract — the average label fits the spark and gauge label column
// in every supported screen language: the screen is English only, and the
// column is ten cells wide. The label is read off the drawn chart row, so no
// new interface method is needed to check it.
func TestLiveAvg_AverageLabelFitsTheChartColumn(t *testing.T) {
	p := avgPanel(t, liveAvgSnapshot())
	body := p.summary(contentWidth(80))

	var label string
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, " - ") && strings.ContainsAny(line, "░█▒▓.") {
			label = strings.TrimSpace(line[:strings.IndexAny(line, "░█▒▓.")])
			break
		}
	}
	if label == "" {
		t.Fatalf("no spark row found in\n%s", body)
	}
	if w := lipgloss.Width(label); w > sparkLabelWidth {
		t.Errorf("label %q is %d wide, the column holds %d", label, w, sparkLabelWidth)
	}
	if !strings.Contains(label, "avg") {
		t.Errorf("the chart does not name the average: %q", label)
	}
}
