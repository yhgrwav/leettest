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

package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
)

var ErrReadConfig = errors.New("cannot read config")

// LoadFile reads the config file, applies defaults and validates the result.
func LoadFile(path string) (*MasterConfig, error) {
	cfg, _, err := loadScenario(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)

	if err := cfg.App.resolveProto(dir); err != nil {
		return nil, err
	}

	if err := cfg.readDatasets(dir); err != nil {
		return nil, err
	}

	return cfg, nil
}

// LoadReflectionApp parses and validates a scenario but reads no referenced
// schema, dataset, or output. A config choosing a local schema may not
// silently select an online reflection endpoint.
func LoadReflectionApp(path string) (*App, error) {
	cfg, raw, err := loadScenario(path)
	if err != nil {
		return nil, err
	}
	if cfg.App.Proto != nil || cfg.App.RawProtoset != nil {
		return nil, ErrProtoSource
	}
	normalized, err := UTF8Text(raw, path)
	if err != nil {
		return nil, err
	}
	if err := refuseLocalSelectors(normalized); err != nil {
		return nil, err
	}
	return &cfg.App, nil
}

// The typed decoder treats explicit null as absent. Inspect must distinguish
// the two even for merged keys. Use the same bytes as the validated scenario,
// not a second file read, and leave all other commands' behavior unchanged.
func refuseLocalSelectors(raw []byte) (err error) {
	// Match decode's guard for malformed inputs in the YAML library.
	defer func() {
		if recover() != nil {
			err = ErrReadConfig
		}
	}()
	var keys struct {
		App map[string]yaml.RawMessage `yaml:"app"`
	}
	if err := yaml.Unmarshal(raw, &keys); err != nil {
		return ErrReadConfig
	}
	_, proto := keys.App["proto"]
	_, protoset := keys.App["protoset"]
	if proto || protoset {
		return ErrProtoSource
	}
	return nil
}

func loadScenario(path string) (*MasterConfig, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w %s: %w", ErrReadConfig, path, err)
	}

	cfg, err := parse(raw, path)
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Dir(path)
	cfg.App.relativeTo(dir)
	return cfg, raw, nil
}

// Parse reads the config from raw YAML, applies defaults and validates the result.
// A leading UTF-8 byte order mark is not part of the YAML; the hash is of raw
// as given, the mark included.
func Parse(raw []byte) (*MasterConfig, error) {
	return parse(raw, "config")
}

// parse is Parse for a file named name, which a refusal of the file names.
func parse(raw []byte, name string) (*MasterConfig, error) {
	sum := sha256.Sum256(raw)

	raw, err := UTF8Text(raw, name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadConfig, err)
	}

	if err := checkEmpty(raw); err != nil {
		return nil, err
	}
	if err := checkNumbers(raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadConfig, err)
	}
	if err := checkTree(raw); err != nil {
		return nil, err
	}

	var cfg MasterConfig
	if err := decode(raw, &cfg); err != nil {
		return nil, err
	}

	cfg.SHA256 = hex.EncodeToString(sum[:])

	if err := cfg.resolve(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.resolvePass(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// goccy/go-yaml v1.19.2 panics on this input; remove when fixed upstream.
func decode(raw []byte, cfg *MasterConfig) (err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("%w: the YAML library could not decode this file", ErrReadConfig)
		}
	}()

	if err := yaml.UnmarshalWithOptions(raw, cfg, yaml.Strict()); err != nil {
		if errors.Is(err, ErrFractionalRPS) {
			err = locateRateError(raw, err)
		}

		return fmt.Errorf("%w: %w", ErrReadConfig, err)
	}

	return nil
}

func (m *MasterConfig) resolve() error {
	if err := m.resolveLabels(); err != nil {
		return err
	}
	m.App.ResolveTLS()
	if err := m.App.resolveMetadata(); err != nil {
		return err
	}
	if err := m.App.resolveMetadataRefresh(); err != nil {
		return err
	}
	if err := m.App.resolveIdleTimeout(); err != nil {
		return err
	}
	if err := m.App.resolveKeepalive(); err != nil {
		return err
	}
	if err := m.App.resolveMaxResponseSize(); err != nil {
		return err
	}
	if err := m.App.resolveConnections(); err != nil {
		return err
	}
	if err := m.App.resolveDNSRefresh(); err != nil {
		return err
	}
	if m.App.RawMode == nil {
		m.App.Mode = ModeLocal
	} else if v := *m.App.RawMode; v == ModeLocal || v == ModeReal {
		m.App.Mode = v
	} else {
		return fmt.Errorf("%w: %s", ErrInvalidMode, v)
	}
	if err := m.App.resolveCompression(); err != nil {
		return err
	}
	if err := m.App.resolveAuthority(); err != nil {
		return err
	}
	for i := range m.Load.Calls {
		m.Load.Calls[i].ResolveTimeout()
		m.Load.Calls[i].resolveScenario()
		if raw := m.Load.Calls[i].RawDataset; raw != nil {
			m.Load.Calls[i].Dataset = *raw
		}
	}

	m.Load.expandFlows()

	if b := m.Load.Breakpoint; b != nil {
		if err := b.resolveErrorsLimit(); err != nil {
			return err
		}
	}

	if err := m.Load.resolveStopOnErrors(); err != nil {
		return err
	}

	if err := m.resolveExport(); err != nil {
		return err
	}

	address, err := m.App.Target.CreateConnectionString()
	if err != nil {
		return err
	}
	m.App.Address = address

	return nil
}

func (m *MasterConfig) Validate() error {
	var errs []error

	if m.Name != nil && strings.TrimSpace(*m.Name) == "" {
		errs = append(errs, ErrEmptyName)
	}
	if err := m.App.validateTLSFiles(); err != nil {
		errs = append(errs, err)
	}
	if err := m.App.validateProto(); err != nil {
		errs = append(errs, err)
	}
	if m.App.Mode == ModeReal && m.Load.Ramp == 0 {
		if m.Load.Breakpoint != nil {
			errs = append(errs, errSearchNeedsRamp{})
		} else {
			errs = append(errs, ErrRealNeedsRamp)
		}
	}
	if m.App.Mode == ModeReal {
		for i := range m.Load.Calls {
			if call := &m.Load.Calls[i]; call.Stages != nil {
				errs = append(errs, fmt.Errorf("%s: %w: stages with app.mode: real is not supported", call.where(i), ErrStages))
			}
		}
	}
	if m.App.Mode == ModeReal && m.Load.Breakpoint == nil && m.Load.StopOnErrors.Thousandths == 0 {
		errs = append(errs, ErrRealNeedsStop)
	}
	if err := m.Load.Validate(); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}
