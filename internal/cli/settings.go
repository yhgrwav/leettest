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
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/goccy/go-yaml"

	"github.com/yhgrwav/leettest/pkg/config"
)

const settingsDir = "leettest"

// Settings holds what the tool remembers between runs.
type Settings struct {
	// Lang is no longer read; it stays so a file that has it round-trips.
	Lang    string `yaml:"lang,omitempty"`
	Mode    string `yaml:"mode"`
	Palette string `yaml:"palette"`

	ReportLanguage ReportLanguage `yaml:"report_language,omitempty"`

	path                   string
	reportLanguageOverride ReportLanguage
}

// SetReportLanguageOverride applies a CLI choice for this run only.
func (s *Settings) SetReportLanguageOverride(language ReportLanguage) {
	s.reportLanguageOverride = language
}

// EffectiveReportLanguage returns the selected language, defaulting to English.
func (s *Settings) EffectiveReportLanguage() ReportLanguage {
	if s == nil {
		return English
	}
	if s.reportLanguageOverride != "" {
		return s.reportLanguageOverride
	}
	if s.ReportLanguage.localized() {
		return s.ReportLanguage
	}
	return English
}

// LoadSettings reads the stored settings, returning defaults when there are none.
func LoadSettings() (*Settings, error) {
	path, err := settingsPath()
	if err != nil {
		return nil, err
	}

	settings := &Settings{path: path}

	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return nil, err
	}

	if raw, err = config.UTF8Text(raw, path); err != nil {
		return nil, err
	}

	if err := yaml.Unmarshal(raw, settings); err != nil {
		return nil, err
	}

	settings.path = path

	return settings, nil
}

// Configured reports whether the tool has already been set up. A file from
// before English only may carry just lang.
func (s *Settings) Configured() bool {
	return s.Mode != "" || s.Lang != ""
}

// Deprecations are the warnings for keys the settings file still carries but
// the tool no longer reads, one line each, for stderr.
func (s Settings) Deprecations() []string {
	if s.Lang == "" {
		return nil
	}

	return []string{fmt.Sprintf("warning: settings key lang (%q) is ignored, the interface is English only; remove it from the settings file", s.Lang)}
}

// Save writes the settings back to disk.
func (s *Settings) Save() error {
	if s.path == "" {
		path, err := settingsPath()
		if err != nil {
			return err
		}
		s.path = path
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil { //nolint:gosec // the directory holds only the mode and palette, nothing secret
		return err
	}

	raw, err := yaml.Marshal(s)
	if err != nil {
		return err
	}

	return os.WriteFile(s.path, raw, 0o600)
}

// Path returns the file the settings live in.
func (s *Settings) Path() string {
	return s.path
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, settingsDir, "settings.yaml"), nil
}
