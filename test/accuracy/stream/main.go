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

// Command stream compares whole-RPC latency on a known, finite server stream.
// Each invocation starts at most one load generator against its own loopback stand.
package main

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/grpc"
	health "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/yhgrwav/leettest/test/stand"
)

const rate = 20
const runSeconds = 10
const ghzVersion = "v0.121.0"

func main() {
	mode := flag.String("mode", "", "ghz, leettest, or compare")
	bin := flag.String("bin", "", "path to the selected tool's binary")
	out := flag.String("out", "", "evidence directory for one pair; existing measurements are never replaced")
	flag.Parse()
	if err := run(*mode, *bin, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(mode, bin, out string) error {
	if out == "" {
		return errors.New("-out is required")
	}
	switch mode {
	case "compare":
		l, err := load(out, "leettest")
		if err != nil {
			return err
		}
		g, err := load(out, "ghz")
		if err != nil {
			return err
		}
		fmt.Println("tool       calls   first p50   whole p50   whole p90   whole p99")
		fmt.Printf("leettest %7d %11s %11s %11s %11s\n", l.calls, l.first, l.duration[0], l.duration[1], l.duration[2])
		fmt.Printf("ghz      %7d %11s %11s %11s %11s\n", g.calls, "n/a", g.duration[0], g.duration[1], g.duration[2])
		return compare(l, g)
	case "leettest", "ghz":
		if bin == "" {
			return errors.New("-bin is required for measurement")
		}
	default:
		return errors.New("select -mode ghz, leettest, or compare")
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	bi, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("binary identity: %w", err)
	}
	if mode == "ghz" && (bi.Main.Path != "github.com/bojand/ghz" || bi.Main.Version != ghzVersion) {
		return fmt.Errorf("need github.com/bojand/ghz %s; got %s %s", ghzVersion, bi.Main.Path, bi.Main.Version)
	}
	if mode == "leettest" && bi.Path != "github.com/yhgrwav/leettest/cmd/leettest" {
		return fmt.Errorf("not the LeetTest CLI: %s", bi.Path)
	}
	dir := filepath.Join(out, mode)
	if opErr := os.MkdirAll(out, 0o700); opErr != nil {
		return opErr
	}
	if opErr := os.Mkdir(dir, 0o700); opErr != nil {
		return opErr
	}
	identity := fmt.Sprintf("path: %s\nmodule: %s %s\ngo: %s\n", bi.Path, bi.Main.Path, bi.Main.Version, bi.GoVersion)
	for _, item := range bi.Settings {
		switch item.Key {
		case "GOOS", "GOARCH", "vcs.revision", "vcs.modified":
			identity += item.Key + ": " + item.Value + "\n"
		}
	}
	if opErr := os.WriteFile(filepath.Join(dir, "binary.txt"), []byte(identity), 0o600); opErr != nil {
		return opErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	lis, err := new(net.ListenConfig).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	const serve = health.HealthCheckResponse_SERVING
	s := stand.StartWatchOn(lis, stand.WatchPlan{Messages: []stand.WatchMessage{
		{After: 20 * time.Millisecond, Status: serve}, {After: 8 * time.Millisecond}, {After: 8 * time.Millisecond, Status: serve},
	}, EndDelay: 28 * time.Millisecond}, grpc.WaitForHandlers(true))
	defer s.Stop()
	_, port, err := net.SplitHostPort(s.Target())
	if err != nil {
		return err
	}
	cfg := filepath.Join(dir, "config.yaml")
	var args []string
	if mode == "leettest" {
		config := fmt.Sprintf("app:\n  target: {ip: 127.0.0.1, port: %s}\n  tls: false\n  connections: 1\nload:\n  calls:\n    - method: %s\n      rps: %d\n      duration: %ds\n      timeout: 3s\n      stream: {max_duration: 2s}\n", port, strings.TrimPrefix(method, "/"), rate, runSeconds)
		if opErr := os.WriteFile(cfg, []byte(config), 0o600); opErr != nil {
			return opErr
		}
		args = []string{"-c", cfg, "-output", "json"}
	} else {
		args = []string{"--insecure", "--call", strings.TrimPrefix(method, "/"), "-d", "{}", "--rps", fmt.Sprint(rate), "-z", fmt.Sprintf("%ds", runSeconds), "--duration-stop", "wait", "-t", "3s", "--connections", "1", "-c", "4", "-O", "json", s.Target()}
	}
	report, err := os.OpenFile(filepath.Join(dir, "report.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer report.Close()
	log, err := os.OpenFile(filepath.Join(dir, "stderr.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // the operator selects the binary, its Go identity is checked, and the target is loopback
	cmd.Stdout, cmd.Stderr = report, log
	runErr := cmd.Run()
	s.Stop() // waits for active handlers before reading their independent counters
	raw, err := json.MarshalIndent(s.WatchStats(), "", "  ")
	if err != nil {
		return err
	}
	if opErr := os.WriteFile(filepath.Join(dir, "stand.json"), raw, 0o600); opErr != nil {
		return opErr
	}
	if runErr != nil {
		return fmt.Errorf("%s: %w (raw output in %s)", mode, runErr, dir)
	}
	if _, err = load(out, mode); err != nil {
		return fmt.Errorf("%s: %w", mode, err)
	}
	return nil
}

// Evidence comes from a fixed 200-call loopback scenario, not an arbitrary load test.
const maxEvidenceSize = 16 << 20

func readEvidence(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular evidence file")
	}
	if info.Size() > maxEvidenceSize {
		return nil, errors.New("evidence file exceeds 16 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Also bound the read if a regular file grows after Stat.
	raw, err := io.ReadAll(io.LimitReader(f, maxEvidenceSize+1))
	if len(raw) > maxEvidenceSize {
		return nil, errors.New("evidence file exceeds 16 MiB")
	}
	return raw, err
}

func load(out, mode string) (numbers, error) {
	dir := filepath.Join(out, mode)
	raw, err := readEvidence(filepath.Join(dir, "stand.json"))
	if err != nil {
		return numbers{}, err
	}
	// All positive counters are checked by checkOracle. The active count is
	// expected to be zero: distinguish an actual observation from a missing one.
	var wire struct {
		stand.WatchStats
		Active *int
	}
	if opErr := json.Unmarshal(raw, &wire); opErr != nil {
		return numbers{}, opErr
	}
	if wire.Active == nil {
		return numbers{}, errors.New("missing or null stand Active counter")
	}
	obs := wire.WatchStats
	obs.Active = *wire.Active
	raw, err = readEvidence(filepath.Join(dir, "report.json"))
	if err != nil {
		return numbers{}, err
	}
	if mode == "ghz" {
		return ghzNumbers(raw, obs)
	}
	return leetNumbers(raw, obs)
}
