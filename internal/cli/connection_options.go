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
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"strings"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
)

// inspectConnectionOptions reads a single snapshot of credentials. Scheduling,
// connection pools, and refresh options belong to a run, not to reflection.
func inspectConnectionOptions(app *config.App) (grpcsender.Options, error) {
	md, _, err := app.ReadMetadata()
	if err != nil {
		return grpcsender.Options{}, err
	}
	opts := grpcsender.Options{Target: string(app.Address), TLS: app.UseTLS, Metadata: md, ServerName: app.ServerName, Authority: app.Authority}
	err = LoadTLSFiles(app, &opts)
	return opts, err
}

// LoadTLSFiles loads the configured trust roots and client key pair into
// opts before dialing. Runs and schema inspection use the same credentials.
func LoadTLSFiles(app *config.App, opts *grpcsender.Options) error {
	if app.CA != "" {
		raw, err := os.ReadFile(app.CA)
		if err != nil {
			return fmt.Errorf("app.ca: %w", err)
		}

		opts.RootCAs = x509.NewCertPool()
		if !opts.RootCAs.AppendCertsFromPEM(raw) {
			return fmt.Errorf("app.ca: %s holds no PEM certificate", app.CA)
		}
	}

	if app.Cert != "" {
		if err := refuseEncryptedKey(app.Key); err != nil {
			return err
		}

		cert, err := tls.LoadX509KeyPair(app.Cert, app.Key)
		if err != nil {
			return fmt.Errorf("app.cert %s, app.key %s: %w", app.Cert, app.Key, err)
		}
		opts.Certificates = []tls.Certificate{cert}
	}

	return nil
}

// refuseEncryptedKey names a password-protected key for what it is; the
// parser would only say it cannot parse it. A file it cannot read is left to
// the loader, which names it.
func refuseEncryptedKey(path string) error {
	raw, _ := os.ReadFile(path)

	for block, rest := pem.Decode(raw); block != nil; block, rest = pem.Decode(rest) {
		if strings.Contains(block.Type, "ENCRYPTED") || strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
			return fmt.Errorf("app.key %s: encrypted keys are not supported; decrypt it first", path)
		}
	}

	return nil
}
