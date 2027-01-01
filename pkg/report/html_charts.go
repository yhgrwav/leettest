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

package report

import (
	"fmt"
	"strconv"
	"strings"
)

const chartSamples = 128
const chartMethods = 8

type chartSample struct {
	x, y  int64 // y=-1 marks a missing measurement, not a measured zero
	lower bool
}

type chartAxes struct{ x, y string }

func nonnegative(row map[string]any, key string) (int64, bool) {
	v, err := strconv.ParseInt(num(row[key]), 10, 64)
	return v, err == nil && v >= 0
}

func windowCharts(methods []any) string {
	var out strings.Builder
	drawn := 0
	for _, item := range methods {
		row, _ := item.(map[string]any)
		windows := arr(row, "windows")
		if len(windows) == 0 {
			continue
		}
		if drawn == chartMethods {
			out.WriteString("<p>Additional window charts omitted: the page shows at most eight methods.</p>\n")
			break
		}
		drawn++
		name := "Window p99: " + methodLabel(str(row, "method"))
		if len(windows) > chartSamples {
			out.WriteString(omitFigure(name))
			continue
		}
		ps := make([]chartSample, 0, len(windows))
		for _, raw := range windows {
			w, _ := raw.(map[string]any)
			x, ok := nonnegative(w, "start_us")
			if !ok {
				continue
			}
			y, ok := nonnegative(w, "p99_us")
			if !ok {
				y = -1
			}
			lower, _ := w["p99_bound"].(bool)
			ps = append(ps, chartSample{x, y, lower})
		}
		out.WriteString(scatter(name, "Time since warm-up ended", chartAxes{"µs", "µs"}, ps))
	}
	return out.String()
}

func searchChart(bp map[string]any) string {
	rows := arr(bp, "runs")
	if len(rows) == 0 {
		return ""
	}
	heading, source := searchMetric(bp)
	name := heading + " against sent rate"
	if len(rows) > chartSamples {
		return omitFigure(name)
	}
	unit := "calls/s"
	if source == "scenarios" {
		unit = "iterations/s"
	}
	ps := make([]chartSample, 0, len(rows))
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		x, ok := nonnegative(row, "sent_rps")
		if !ok {
			continue
		}
		d, lower, ok := sampleLatency(obj(row, "report"), source)
		y := int64(-1)
		if ok {
			y = int64(d)
		}
		ps = append(ps, chartSample{x, y, lower})
	}
	return scatter(name, "Sent rate", chartAxes{unit, "ns"}, ps)
}

func omitFigure(name string) string {
	return "<h3>" + esc(name) + "</h3><p>Chart omitted: more than 128 recorded entries. No samples were selected.</p>\n"
}

// Only the drawing uses floating point. The text equivalent keeps each saved
// integer, including distinct times that coincide on the pixel grid.
func scatter(name, xLabel string, axes chartAxes, ps []chartSample) string {
	var out strings.Builder
	out.WriteString("<figure><figcaption>" + esc(name) + "</figcaption>")
	var xmax, ymax int64
	known := false
	for _, p := range ps {
		xmax = max(xmax, p.x)
		if p.y >= 0 {
			ymax = max(ymax, p.y)
			known = true
		}
	}
	if !known {
		out.WriteString("<p>No plottable samples.</p></figure>\n")
		return out.String()
	}

	fmt.Fprintf(&out, "<p>%s: 0 to %d %s; p99: 0 to %d %s. Dots are measured values; triangles are lower bounds. Check the run verdict before interpreting them.</p>\n",
		xLabel, xmax, axes.x, ymax, axes.y)
	out.WriteString("<svg class=\"plot\" viewBox=\"0 0 640 160\" role=\"img\" aria-label=\"Latency scatter plot\"><title>Latency scatter plot</title>" +
		"<line x1=\"12\" y1=\"148\" x2=\"628\" y2=\"148\"/><line x1=\"12\" y1=\"148\" x2=\"12\" y2=\"12\"/>")
	var labels strings.Builder
	for _, p := range ps {
		if p.y < 0 {
			continue
		}
		x := 12 + float64(p.x)/float64(max(1, xmax))*616
		y := 148 - float64(p.y)/float64(max(1, ymax))*136
		prefix := ""
		if p.lower {
			prefix = "at least "
			fmt.Fprintf(&out, "<polygon points=\"%.2f,%.2f %.2f,%.2f %.2f,%.2f\"/>", x, y-4, x-4, y+3, x+4, y+3)
		} else {
			fmt.Fprintf(&out, "<circle cx=\"%.2f\" cy=\"%.2f\" r=\"3\"/>", x, y)
		}
		fmt.Fprintf(&labels, "<li>%d %s: %s%d %s</li>", p.x, axes.x, prefix, p.y, axes.y)
	}
	out.WriteString("</svg><details><summary>Recorded coordinates</summary><ul>" + labels.String() + "</ul></details></figure>\n")
	return out.String()
}
