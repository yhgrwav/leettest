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

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/descriptor"
)

// runInit is `leettest init`: the questions, then, if asked, the run of the file it wrote.
// The run is the ordinary one with the same arguments a user would type.
func runInit(ctx context.Context, stops, aborts <-chan struct{}, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("leettest init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("o", "leettest.yaml", "the config file to write; it must not exist")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("init: unexpected argument %q: the only flag is -o", flags.Arg(0))
	}

	opts := cli.InitOptions{Path: *path, ListMethods: listMethods, Terminal: stdinIsTerminal() && stderrIsTerminal(stderr)}
	if opts.Terminal {
		if settings, err := cli.LoadSettings(); err == nil {
			theme := cli.ThemeFor(settings.Palette, cli.Mode(settings.Mode))
			opts.Theme = &theme
		}
	}

	// Until the run starts a press of Ctrl+C or a SIGTERM ends the questions; left unread it
	// would wait and then stop the run the user chose.
	askCtx, cancel := context.WithCancel(ctx)
	asked := make(chan struct{})
	go func() {
		select {
		case <-stops:
			cancel()
		case <-aborts:
			cancel()
		case <-asked:
		}
	}()
	res, err := cli.RunInit(askCtx, stdin, stdout, opts)
	close(asked)
	interrupted := askCtx.Err() != nil
	cancel()
	if interrupted {
		return nil //nolint:nilerr // a stop is a quit like q: no file, no error
	}
	if err != nil || res.Quit || !res.RunNow {
		return err
	}

	return runAfterInit(ctx, stops, aborts, res.Path, stdout, stderr)
}

// runAfterInit runs the file and opens its report with the sentence for the developers. The
// report itself is the one a plain run prints, held back only to put the sentence before it.
func runAfterInit(ctx context.Context, stops, aborts <-chan struct{}, path string, stdout, stderr io.Writer) error {
	dir, err := os.MkdirTemp("", "leettest-init")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	jsonPath := filepath.Join(dir, "report.json")

	var report bytes.Buffer
	runErr := run(ctx, stops, aborts, []string{"-c", path, "-json-file", jsonPath}, &report, stderr)

	if raw, err := os.ReadFile(jsonPath); err == nil {
		var doc struct {
			Breakpoint *struct {
				Outcome  string `json:"outcome"`
				HeldRPS  *int   `json:"held_rps"`
				BrokeRPS *int   `json:"broke_rps"`
			} `json:"breakpoint"`
		}
		if json.Unmarshal(raw, &doc) == nil && doc.Breakpoint != nil {
			if s := cli.ForwardSentence(doc.Breakpoint.Outcome, doc.Breakpoint.HeldRPS, doc.Breakpoint.BrokeRPS); s != "" {
				fmt.Fprintf(stdout, "%s\n\n", s)
			}
		}
	}
	_, _ = stdout.Write(report.Bytes())

	return runErr
}

// listMethods asks the target through reflection, within a few seconds: a wrong address must
// not hold the questions up.
func listMethods(ctx context.Context, address string, useTLS bool) ([]string, error) {
	creds := insecure.NewCredentials()
	if useTLS {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	return descriptor.NewReflectionResolver(conn).ListMethods(ctx)
}
