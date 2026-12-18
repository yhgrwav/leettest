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
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/internal/cli"
)

// Ground: contract — the plain CLI uses every supported report language and rejects invalid ones before reading the config.
func TestPlainReportLanguage(t *testing.T) {
	isolateReportSettings(t)
	config := writeConfig(t, "127.0.0.1:50051", "test.Service/Call", "")
	for lang, heading := range map[string]string{
		"en":    "run finished:",
		"ru":    "прогон завершён:",
		"de":    "Lauf beendet:",
		"zh-CN": "运行结束：",
	} {
		t.Run(lang, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			if err := run(context.Background(), nil, nil, []string{"-c", config, "-fake", "-plain", "--lang", lang}, &out, &diagnostics); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), heading) {
				t.Errorf("missing %q in %s", heading, out.String())
			}
		})
	}
	for _, unsupported := range []string{"fr", ""} {
		var out, diagnostics bytes.Buffer
		err := run(context.Background(), nil, nil, []string{"-c", "missing.yaml", "--lang", unsupported}, &out, &diagnostics)
		if err == nil || !strings.Contains(err.Error(), "en, ru, de, zh-CN") {
			t.Errorf("--lang %q: got %v", unsupported, err)
		}
	}
}

func isolateReportSettings(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
}

// Ground: contract — a headless search uses the saved language unless overridden for this run.
func TestPlainBreakpointReportLanguage(t *testing.T) {
	isolateReportSettings(t)
	settings := cli.Settings{Mode: "dark", ReportLanguage: cli.Russian}
	if err := settings.Save(); err != nil {
		t.Fatal(err)
	}
	cfg := writeSearch(t, closedPort(t), checkMethod)
	for _, test := range []struct {
		name    string
		flags   []string
		heading string
	}{
		{"saved", nil, "точка отказа: "},
		{"override", []string{"--lang", "de"}, "Bruchpunkt: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			args := append([]string{"-c", cfg, "-fake", "-plain"}, test.flags...)
			if err := run(t.Context(), nil, nil, args, &out, &diagnostics); err != nil {
				t.Fatalf("run: %v\n%s", err, diagnostics.String())
			}
			if !strings.Contains(out.String(), test.heading+strings.TrimPrefix(checkMethod, "/")) {
				t.Errorf("missing localized report heading %q in %s", test.heading, out.String())
			}
		})
	}
}
