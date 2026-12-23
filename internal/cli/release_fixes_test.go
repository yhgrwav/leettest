package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract — one call in the 252 us before a stop is not 3968 calls a second.
func TestASliverOfAWindowPrintsNoInventedRate(t *testing.T) {
	fast := []time.Duration{10 * time.Millisecond}
	_, rows := overTime(t, printedRun(windowedRun(0, []engine.Window{
		windowOf(0, time.Second, 50, 0, fast, nil),
		windowOf(time.Second, time.Second, 50, 0, fast, nil),
		windowOf(2*time.Second, 252*time.Microsecond, 1, 0, fast, nil),
	})))
	for _, r := range rows {
		if r[1] == "3968" {
			t.Errorf("row %v claims 3968 calls a second in a run planned at 50", r)
		}
	}
}

// Ground: contract — a p99 above the maximum is a number that cannot be.
func TestStartLagP99IsNotAboveTheMax(t *testing.T) {
	const lag = 299_417 * time.Nanosecond
	l := metrics.NewLatencies()
	l.Record(lag)
	note := reportLanguageEnglish().startLagNote(engine.Report{StartLagP99: l.Snapshot().Percentile(0.99), StartLagMax: lag})
	if strings.Contains(note[0], "p99 300us, max 299us") {
		t.Errorf("note = %q: p99 above max", note[0])
	}
}

func reportLanguageEnglish() ReportLanguage {
	l, err := ParseReportLanguage("en")
	if err != nil {
		panic(err)
	}

	return l
}

// Ground: signal — the target's text reaches the terminal without its escape codes.
func TestInitShowsNoEscapeCodesOfTheTarget(t *testing.T) {
	_, out, _, _ := runInitScript(t, "\n\n", func(context.Context, string, bool) ([]string, error) {
		return nil, errors.New("\x1b[31mBAD\x1b]0;title\x07")
	})
	if strings.ContainsAny(out, "\x1b\x07") {
		t.Errorf("raw control characters of the target in %q", out)
	}
}

// Ground: contract — the command in the file's first line runs that file.
func TestInitNamesItsOwnFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my.yaml")
	if _, err := RunInit(context.Background(), strings.NewReader(strings.Repeat("\n", 20)), &strings.Builder{},
		InitOptions{Path: path, ListMethods: initMethods}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(raw), "\n"); strings.Contains(first, "leettest.yaml") {
		t.Errorf("first line of my.yaml = %q", first)
	}
}

// Ground: signal — a stop while init waits for a line ends it; it does not wait for input that never comes.
func TestInitEndsWhenItIsStoppedWhileWaitingForAnAnswer(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	done := make(chan InitResult, 1)
	go func() {
		res, _ := RunInit(ctx, pr, &strings.Builder{}, InitOptions{Path: filepath.Join(t.TempDir(), "x.yaml"), ListMethods: initMethods})
		done <- res
	}()

	select {
	case res := <-done:
		if !res.Quit {
			t.Errorf("result = %+v, want Quit", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("init still waits for a line after the stop")
	}
}

// Ground: contract — answers the run would refuse are asked again, not written as "valid".
func TestInitAsksAgainForARateTheInFlightCapCannotCarry(t *testing.T) {
	script := "\n\n\n2\n\n\n5000\n\n" + "\n\n100\n\n" + "\n"
	_, out, path, err := runInitScript(t, script, initMethods)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "do not fit together") {
		t.Errorf("no word about the refused answers in %q", out)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "rps: 100") || strings.Contains(string(raw), "rps: 5000") {
		t.Errorf("file = %q, %v: want the second answer", raw, err)
	}
}
