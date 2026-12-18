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

	"github.com/charmbracelet/lipgloss"
)

// alignColumns lays out tab-separated lines as text/tabwriter does with a
// padding of 2 and spaces, measuring each cell by its width on screen: a
// Chinese character takes two columns, which tabwriter counts as one. A cell
// is text ended by a tab; what follows a line's last tab is not padded. A
// column is aligned over each run of neighbouring lines that have it.
func alignColumns(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	cells := make([][]string, len(lines))
	for i, line := range lines {
		cells[i] = strings.Split(line, "\t")
	}

	// width[i][j] is the width cell j of line i is padded to.
	width := make([][]int, len(lines))
	for i := range cells {
		width[i] = make([]int, len(cells[i])-1)
	}
	for j := 0; ; j++ {
		found := false
		for start := 0; start < len(cells); {
			if len(cells[start])-1 <= j {
				start++
				continue
			}
			found = true
			end, widest := start, 0
			for end < len(cells) && len(cells[end])-1 > j {
				widest = max(widest, lipgloss.Width(cells[end][j]))
				end++
			}
			for i := start; i < end; i++ {
				width[i][j] = widest + 2
			}
			start = end
		}
		if !found {
			break
		}
	}

	var b strings.Builder
	for i, line := range cells {
		for j, cell := range line {
			b.WriteString(cell)
			if j < len(width[i]) {
				b.WriteString(strings.Repeat(" ", width[i][j]-lipgloss.Width(cell)))
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}
