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
	"io"

	tea "github.com/charmbracelet/bubbletea"
)

// InitOptions are what `leettest init` needs from its caller.
type InitOptions struct {
	// Path is the config file to write; it must not exist.
	Path string
	// Theme colours the screens; nil prints plain text.
	Theme *Theme
	// Terminal selects the arrow-key screens; false reads one answer per line.
	Terminal bool
	// ListMethods asks the target for its methods; its error text is shown to the user.
	ListMethods func(ctx context.Context, address string, tls bool) ([]string, error)
}

// InitResult is how init ended.
type InitResult struct {
	Path   string
	RunNow bool
	// Quit is true when the user quit: no file was written.
	Quit bool
}

type initChoice struct{ value, label, note string }

type initQuestion struct {
	id, title, help, def string
	step                 int
	choices              []initChoice
	check                func(string) error
}

// initPrompt is one question on a terminal, as a bubbletea model.
type initPrompt struct {
	q          initQuestion
	st         styles
	cursor     int
	text       string
	help, quit bool
	done       bool
}

func newInitPrompt(q initQuestion, st styles) *initPrompt { return &initPrompt{q: q, st: st} }

func (p *initPrompt) Init() tea.Cmd                       { return nil }
func (p *initPrompt) Update(tea.Msg) (tea.Model, tea.Cmd) { return p, nil }
func (p *initPrompt) View() string                        { return "" }
func (p *initPrompt) answer() string                      { return "" }

// RunInit asks the questions, writes and checks the config, and says what to do next.
func RunInit(ctx context.Context, in io.Reader, out io.Writer, o InitOptions) (InitResult, error) {
	return InitResult{}, nil
}

// InitConfig is the commented config text for the answers.
func InitConfig(a map[string]string) string { return "" }

// ForwardSentence is the one sentence about a breaking-point search that can be sent to the
// developers; empty when the search reached no verdict.
func ForwardSentence(outcome string, held, broke *int) string { return "" }
