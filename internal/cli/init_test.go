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
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yhgrwav/leettest/pkg/config"
)

func initMethods(context.Context, string, bool) ([]string, error) {
	return []string{"wallet.v1.WalletService/GetBalance", "wallet.v1.WalletService/Transfer"}, nil
}

func runInitScript(t *testing.T, script string, list func(context.Context, string, bool) ([]string, error)) (res InitResult, out, path string, err error) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "leettest.yaml")
	var sb strings.Builder
	res, err = RunInit(t.Context(), strings.NewReader(script), &sb, InitOptions{Path: path, ListMethods: list})

	return res, sb.String(), path, err
}

const enters = "\n\n\n\n\n\n\n\n\n\n"

// Ground: contract — Enter-Enter-Enter is the promise of init; the file is what the user keeps.
func TestInitDefaultsWriteAValidCommentedConfig(t *testing.T) {
	res, out, path, err := runInitScript(t, enters, initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if res.Quit || !res.RunNow || res.Path != path {
		t.Errorf("result = %+v, want RunNow at %s", res, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("file not written: %v\n%s", err, out)
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatalf("written config does not parse: %v\n%s", err, raw)
	}
	if cfg.Load.Breakpoint == nil || cfg.Load.Calls[0].Method != "wallet.v1.WalletService/GetBalance" {
		t.Errorf("want a search of the first method, got %+v", cfg.Load)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.Contains(line, "#") {
			t.Errorf("line without a comment: %q", line)
		}
	}
	if !strings.Contains(out, "config is valid") {
		t.Errorf("output does not say the config was checked:\n%s", out)
	}
}

// Ground: contract — a number picks from a list.
func TestInitNumberPicksMethodAndFixedGoal(t *testing.T) {
	// address, tls, method 2, goal 2 (fixed), rps, duration, p99, errors, run 2 (show command)
	_, out, path, err := runInitScript(t, "\n\n2\n2\n\n\n\n\n2\n", initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(path)
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, raw)
	}
	if cfg.Load.Breakpoint != nil || cfg.Load.Calls[0].Method != "wallet.v1.WalletService/Transfer" || cfg.Load.Calls[0].RPS == 0 {
		t.Errorf("want a fixed load of Transfer, got %+v", cfg.Load.Calls[0])
	}
	if !strings.Contains(out, "leettest -c "+path) {
		t.Errorf("the command is not shown:\n%s", out)
	}
}

// Ground: contract — "Just show me the command" must not run anything.
func TestInitShowCommandIsNotRunNow(t *testing.T) {
	res, _, _, err := runInitScript(t, strings.Repeat("\n", 9)+"2\n", initMethods)
	if err != nil || res.RunNow || res.Quit {
		t.Errorf("res = %+v err = %v, want written, RunNow false", res, err)
	}
}

// Ground: contract — ? explains and asks again.
func TestInitQuestionMarkExplainsAndAsksAgain(t *testing.T) {
	_, out, path, err := runInitScript(t, "?\n"+enters, initMethods)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !strings.Contains(out, "Host and port the load is sent to") {
		t.Errorf("no help sentence:\n%s", out)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("file not written after ?: %v", err)
	}
}

// Ground: contract — a quit leaves nothing behind.
func TestInitQuitAndEOFWriteNothing(t *testing.T) {
	for _, script := range []string{"\n\nq\ny\n", "q\n", "\n"} {
		res, _, path, err := runInitScript(t, script, initMethods)
		if err != nil || !res.Quit {
			t.Errorf("%q: res = %+v err = %v, want Quit", script, res, err)
		}
		if _, statErr := os.Stat(path); statErr == nil {
			t.Errorf("%q: a file was written after a quit", script)
		}
	}
}

// Ground: contract — reflection failure is explained, the name typed by hand.
func TestInitFallsBackToTypedMethodAndSaysWhy(t *testing.T) {
	fail := func(context.Context, string, bool) ([]string, error) { return nil, errors.New("connection refused") }
	_, out, path, err := runInitScript(t, "\n\nx.Y/Z\n"+strings.Repeat("\n", 7), fail)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "connection refused") || !strings.Contains(out, "by hand") {
		t.Errorf("fallback not explained:\n%s", out)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "x.Y/Z") {
		t.Errorf("typed method missing:\n%s", raw)
	}
}

// Ground: boundary — a bad answer is refused with a reason, never guessed.
func TestInitRefusesBadAnswerAndAsksAgain(t *testing.T) {
	// address, tls, method, goal, p99 "abc" then "300ms", rest default
	_, out, path, err := runInitScript(t, "\n\n\n\nabc\n300ms\n\n\n\n\n\n", initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "300ms") || strings.Contains(string(raw), "abc") {
		t.Errorf("want 300ms in the file:\n%s", raw)
	}
	if !strings.Contains(out, "abc") {
		t.Errorf("the refusal does not name the answer:\n%s", out)
	}
}

// Ground: contract — init never overwrites a user's file.
func TestInitRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leettest.yaml")
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	_, err := RunInit(t.Context(), strings.NewReader(enters), &out, InitOptions{Path: path, ListMethods: initMethods})
	if err == nil {
		t.Fatal("want an error for an existing file")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "mine" {
		t.Errorf("file overwritten: %q", raw)
	}
}

func TestInitConfigIsCommentedAndParses(t *testing.T) {
	text := InitConfig(map[string]string{
		"address": "[::1]:50051", "tls": "yes", "method": "a.B/C", "goal": "search",
		"p99": "200ms", "errors": "1%", "from": "100", "to": "2000", "factor": "1.25",
	})
	cfg, err := config.Parse([]byte(text))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, text)
	}
	if !cfg.App.UseTLS || string(cfg.App.Address) != "[::1]:50051" {
		t.Errorf("tls/address lost: %+v", cfg.App)
	}
}

// Ground: contract — the sentence goes to developers; it must say only what the search measured.
func TestForwardSentence(t *testing.T) {
	n := func(v int) *int { return &v }
	tests := []struct {
		outcome    string
		held, brok *int
		want       string
	}{
		{"broke", n(487), n(610), "Your service held 487 rps and stopped coping at 610 rps."},
		{"broke_at_first", nil, n(100), "Your service stopped coping at the first step, 100 rps."},
		{"held_all", n(2000), nil, "Your service held every step up to 2000 rps; its limit is above that."},
		{"invalid", nil, nil, ""},
		{"stopped", n(100), nil, ""},
		{"run_limit", n(100), n(200), ""},
	}
	for _, tt := range tests {
		got := ForwardSentence(tt.outcome, tt.held, tt.brok)
		if tt.want == "" && got != "" || tt.want != "" && !strings.HasPrefix(got, tt.want) {
			t.Errorf("%s: got %q, want prefix %q", tt.outcome, got, tt.want)
		}
		if tt.want != "" && !strings.Contains(got, "client side") {
			t.Errorf("%s: no client-side caveat: %q", tt.outcome, got)
		}
	}
}

func key(p *initPrompt, msgs ...tea.Msg) {
	for _, m := range msgs {
		p.Update(m)
	}
}

func runes(s string) tea.Msg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func testPrompt(q initQuestion) *initPrompt {
	return newInitPrompt(q, newStyles(ThemeFor("aurora", ModeDark)))
}

// Ground: contract — arrows choose, Enter takes, ? explains, q quits.
func TestInitPromptChoiceKeys(t *testing.T) {
	q := initQuestion{id: "x", title: "T", help: "plain help", def: "a",
		choices: []initChoice{{value: "a", label: "A"}, {value: "b", label: "B"}, {value: "c", label: "C"}}}

	p := testPrompt(q)
	key(p, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyEnter})
	if !p.done || p.answer() != "b" {
		t.Errorf("done=%v answer=%q, want b (down x3 clamps at c, up -> b)", p.done, p.answer())
	}

	p = testPrompt(q)
	key(p, tea.KeyMsg{Type: tea.KeyEnter})
	if p.answer() != "a" {
		t.Errorf("Enter alone = %q, want the default a", p.answer())
	}

	p = testPrompt(q)
	key(p, runes("3"), tea.KeyMsg{Type: tea.KeyEnter})
	if p.answer() != "c" {
		t.Errorf("typed 3 = %q, want c", p.answer())
	}

	p = testPrompt(q)
	key(p, runes("?"))
	if p.done || !strings.Contains(p.View(), "plain help") {
		t.Errorf("? must show help and keep asking:\n%s", p.View())
	}

	p = testPrompt(q)
	key(p, runes("q"))
	if !p.quit {
		t.Error("q must quit on a list")
	}
}

// Ground: contract — in a text field q is a letter, Esc quits, ? on an empty field explains.
func TestInitPromptTextKeys(t *testing.T) {
	q := initQuestion{id: "address", title: "T", help: "host help", def: "127.0.0.1:50051"}

	p := testPrompt(q)
	key(p, tea.KeyMsg{Type: tea.KeyEnter})
	if p.answer() != "127.0.0.1:50051" {
		t.Errorf("Enter alone = %q, want the default", p.answer())
	}

	p = testPrompt(q)
	key(p, runes("q"), runes("x"), tea.KeyMsg{Type: tea.KeyBackspace}, runes("y"), tea.KeyMsg{Type: tea.KeyEnter})
	if p.quit || p.answer() != "qy" {
		t.Errorf("answer = %q quit = %v, want qy", p.answer(), p.quit)
	}

	p = testPrompt(q)
	key(p, runes("?"))
	if !strings.Contains(p.View(), "host help") || p.text != "" {
		t.Errorf("? on an empty field must show help and stay empty:\n%s", p.View())
	}

	p = testPrompt(q)
	key(p, tea.KeyMsg{Type: tea.KeyEsc})
	if !p.quit {
		t.Error("Esc must quit")
	}
}

var estimateMin = regexp.MustCompile(`about (\d+) min`)

// Ground: contract — the estimate and the run times come from core, not from copies in init.
func TestInitEstimateAndTimesComeFromCore(t *testing.T) {
	_, out, path, err := runInitScript(t, enters, initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(path)
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	call := cfg.Load.Calls[0]
	if call.Timeout != config.DefaultTimeout {
		t.Errorf("timeout %v, want core's default %v", call.Timeout, config.DefaultTimeout)
	}
	worst, err := cfg.Load.Breakpoint.Plan(call.Timeout, 0).Worst()
	if err != nil {
		t.Fatal(err)
	}
	m := estimateMin.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no 'about N min' estimate:\n%s", out)
	}
	want := int((worst + time.Minute - 1) / time.Minute)
	if got, _ := strconv.Atoi(m[1]); got != want {
		t.Errorf("estimate %s min, core's longest search is %v = %d min", m[1], worst, want)
	}
}

// Ground: boundary — what is typed must never reach the yaml unchecked.
func TestInitRefusesInputThatWouldBreakTheYAML(t *testing.T) {
	badAddr := []string{"host name:50051", "a#b:1", `"x":1`, "a'b:5", "127.0.0.1:50051 # x", "a:b:1", "h\nost:1", "-:1", "[::1:5", "host:0"}
	for _, s := range badAddr {
		if checkAddress(s) == nil {
			t.Errorf("address %q accepted", s)
		}
	}
	for _, s := range []string{"127.0.0.1:50051", "[::1]:50051", "my-host.example.com:443", "localhost:1"} {
		if err := checkAddress(s); err != nil {
			t.Errorf("address %q refused: %v", s, err)
		}
	}
	badMethod := []string{"a.B/C # x", "a.B/C\nx: y", `a."B/C`, "a.B/C d", "a.B/C:", "a.B/C'", "a.B/{x}"}
	for _, s := range badMethod {
		if checkMethod(s) == nil {
			t.Errorf("method %q accepted", s)
		}
	}
	for _, s := range []string{"wallet.v1.WalletService/GetBalance", "a.B/C_1"} {
		if err := checkMethod(s); err != nil {
			t.Errorf("method %q refused: %v", s, err)
		}
	}

	// through the whole flow: a bad answer, then the default, still gives a valid file
	_, out, path, err := runInitScript(t, "a#b:1\nhost name:1\n\n\n\n\n\n\n\n\n\n\n\n", initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(path)
	if _, err := config.Parse(raw); err != nil || strings.Contains(string(raw), "a#b") {
		t.Errorf("file not valid or holds the bad input: %v\n%s", err, raw)
	}
}

var stepHeader = regexp.MustCompile(`step (\d+) of (\d+)`)

func checkSteps(t *testing.T, name, out string, screens int) {
	t.Helper()
	all := stepHeader.FindAllStringSubmatch(out, -1)
	if len(all) != screens {
		t.Errorf("%s: %d headers, %d screens", name, len(all), screens)
		return
	}
	for i, m := range all {
		if n, _ := strconv.Atoi(m[1]); n != i+1 {
			t.Errorf("%s: header %d says step %s", name, i+1, m[1])
		}
	}
	if last := all[len(all)-1]; last[1] != last[2] {
		t.Errorf("%s: the last screen says step %s of %s", name, last[1], last[2])
	}
}

// Ground: contract — "step N of M" counts the screens that are really asked, fallback paths included.
func TestInitStepCounterMatchesScreens(t *testing.T) {
	fail := func(context.Context, string, bool) ([]string, error) { return nil, errors.New("connection refused") }

	_, out, _, _ := runInitScript(t, enters, initMethods)
	checkSteps(t, "search", out, 10)

	// goal 2 = fixed: rps, duration instead of from, to, factor
	_, out, _, _ = runInitScript(t, "\n\n\n2\n\n\n\n\n\n", initMethods)
	checkSteps(t, "fixed", out, 9)

	// reflection off: the method is a text screen in place of the list
	_, out, _, _ = runInitScript(t, "\n\nx.Y/Z\n"+strings.Repeat("\n", 8), fail)
	checkSteps(t, "reflection off", out, 10)

	// "type a name by hand" from the list is one more screen (answer 3 = the by-hand line)
	_, out, _, _ = runInitScript(t, "\n\n3\nx.Y/Z\n"+strings.Repeat("\n", 8), initMethods)
	checkSteps(t, "by hand", out, 11)
}

// Ground: contract — q after something was entered asks before it throws the answers away.
func TestInitQuitAsksOnceSomethingWasEntered(t *testing.T) {
	// q, "n" keeps going; the rest are defaults
	res, out, path, err := runInitScript(t, "\n\nq\nn\n"+enters, initMethods)
	if err != nil || res.Quit {
		t.Fatalf("res = %+v err = %v, want to go on after n", res, err)
	}
	if !strings.Contains(out, "Quit without writing? y/N") {
		t.Errorf("no confirmation:\n%s", out)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Errorf("file not written after n: %v", statErr)
	}

	res, _, path, err = runInitScript(t, "\n\nq\ny\n", initMethods)
	if err != nil || !res.Quit {
		t.Errorf("res = %+v err = %v, want Quit after y", res, err)
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Error("file written after q, y")
	}

	// nothing entered yet: q leaves at once
	res, _, _, _ = runInitScript(t, "q\n", initMethods)
	if !res.Quit {
		t.Error("q on the first screen must quit without asking")
	}

	// the terminal screen
	q := initQuestion{id: "x", title: "T", def: "a", step: 3,
		choices: []initChoice{{value: "a", label: "A"}, {value: "b", label: "B"}}}
	p := testPrompt(q)
	key(p, runes("q"))
	if p.quit || !strings.Contains(p.View(), "Quit without writing? y/N") {
		t.Fatalf("q must ask first:\n%s", p.View())
	}
	key(p, runes("n"))
	if p.quit || strings.Contains(p.View(), "Quit without writing") {
		t.Error("n must go back to the list")
	}
	key(p, runes("q"), runes("y"))
	if !p.quit {
		t.Error("q then y must quit")
	}
	q.step = 1
	p = testPrompt(q)
	key(p, runes("q"))
	if !p.quit {
		t.Error("q on the first screen must quit at once")
	}
}
