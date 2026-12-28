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

package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — pkg/config is a library API; app.authority reaches the
// sender as written, and left out it stays empty so nothing changes.
func TestAuthority_Kept(t *testing.T) {
	cfg, err := config.Parse(withApp("  tls: false\n  authority: orders.example.test:8443\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.App.Authority != "orders.example.test:8443" {
		t.Errorf("authority %q, want orders.example.test:8443", cfg.App.Authority)
	}
}

// Ground: contract — left out means no override at all: an empty value must not
// be read as a name to send.
func TestAuthority_AbsentIsEmpty(t *testing.T) {
	cfg, err := config.Parse([]byte(validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Authority != "" {
		t.Errorf("authority %q, want empty", cfg.App.Authority)
	}
}

// Ground: contract — a route that cannot be an HTTP/2 :authority is refused as
// a config error naming the key, and the value is never printed: it may hold a
// credential in the userinfo of what someone pasted.
func TestAuthority_Refused(t *testing.T) {
	const secret = "hunter2"

	for _, written := range []string{
		"http://orders.example.test", "user:" + secret + "@orders.example.test",
		"orders.example.test/path", "orders.example.test?q=1", "orders.example.test#f",
		"orders.example.test:", ":8443", "orders..test", "-orders.test", "orders-.test",
		strings.Repeat("a", 64) + ".test", "::1", "[::1]x", "[127.0.0.1]", "[fe80::1%eth0]",
		"orders.example.test:0", "orders.example.test:65536", "orders.example.test: 8443",
		"orders.example.test\r\nx", "\"\"",
		"256.0.0.1", "127.1", "1.2.3.4.5", "01.2.3.4:80",
	} {
		_, err := config.Parse(withApp("  authority: " + yamlScalar(written) + "\n"))
		if !errors.Is(err, config.ErrInvalidAuthority) {
			t.Errorf("%s: err = %v, want ErrInvalidAuthority", written, err)
		}
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("%s: the error prints the value: %v", written, err)
		}
	}
}

// Ground: contract — the grammar accepts the names an ingress really routes on:
// a DNS name, an IPv4 literal, a bracketed IPv6, each with or without a port at
// the boundaries 1 and 65535.
func TestAuthority_GoodNamesAreKept(t *testing.T) {
	for _, written := range []string{
		"orders.example.test", "orders.example.test:8443", "a-b.test", "xn--80ak6aa92e.test",
		"127.0.0.1", "127.0.0.1:1", "127.0.0.1:65535", "[::1]", "[::1]:443", "[2001:db8::1]:8443",
		strings.Repeat("a", 63) + ".test",
	} {
		cfg, err := config.Parse(withApp("  tls: false\n  authority: " + yamlScalar(written) + "\n"))
		if err != nil {
			t.Errorf("%s: parse: %v", written, err)

			continue
		}
		if cfg.App.Authority != written {
			t.Errorf("%s: authority %q, want it as written", written, cfg.App.Authority)
		}
	}
}

// Ground: contract — an override under TLS without an explicit server_name is
// refused before any connection: trusting the route silently would switch
// verification off.
func TestAuthority_TLSNeedsServerName(t *testing.T) {
	_, err := config.Parse(withApp("  tls: true\n  authority: orders.example.test:8443\n"))
	if !errors.Is(err, config.ErrAuthorityNeedsServerName) {
		t.Errorf("err = %v, want ErrAuthorityNeedsServerName", err)
	}
}

// Ground: contract — with TLS off there is no certificate to protect, so the
// override needs no server_name and stands on its own.
func TestAuthority_PlainNeedsNoServerName(t *testing.T) {
	cfg, err := config.Parse(withApp("  tls: false\n  authority: orders.example.test:8443\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.App.Authority != "orders.example.test:8443" {
		t.Errorf("authority %q, want orders.example.test:8443", cfg.App.Authority)
	}
}

// yamlScalar writes s the way a config file would, so a space or a control
// character keeps its meaning instead of ending the line.
func yamlScalar(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
}
