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
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// dnsYAML is validYAML with the target's host replaced: the refresh needs a
// bare hostname, which localhost already is, but a test names its own.
func dnsYAML(host string, appLines string) []byte {
	raw := strings.Replace(validYAML, "ip: localhost", "ip: "+host, 1)

	return []byte(strings.Replace(string(raw), "app:\n", "app:\n"+appLines, 1))
}

// Ground: contract (spec criterion 2) — a positive duration on a bare hostname
// with connections >= 2 is read as written; RawDNSRefresh keeps it too.
func TestDNSRefresh_APositiveIntervalOnAHostnameWithTwoConnectionsIsRead(t *testing.T) {
	for _, tc := range []struct {
		text string
		want time.Duration
	}{
		{"1s", time.Second},
		{"5m", 5 * time.Minute},
		{"1m30s", 90 * time.Second},
		{"500ms", 500 * time.Millisecond},
	} {
		t.Run(tc.text, func(t *testing.T) {
			cfg, err := config.Parse(dnsYAML("backends.test", "  connections: 2\n  dns_refresh_interval: "+tc.text+"\n"))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			if cfg.App.DNSRefresh != tc.want {
				t.Errorf("DNSRefresh = %s, want %s", cfg.App.DNSRefresh, tc.want)
			}
			if cfg.App.RawDNSRefresh == nil || *cfg.App.RawDNSRefresh != tc.want {
				t.Errorf("RawDNSRefresh = %v, want it as written, %s", cfg.App.RawDNSRefresh, tc.want)
			}
		})
	}
}

// Ground: contract (spec criterion 1) — left out, the interval is 0 and nothing
// changes: today's startup rules, no worker. Green before the code by design.
func TestDNSRefresh_LeftOutIsZero(t *testing.T) {
	cfg := parseApp(t, "  connections: 2\n")

	if cfg.App.RawDNSRefresh != nil || cfg.App.DNSRefresh != 0 {
		t.Errorf("dns_refresh_interval left out: Raw %v, DNSRefresh %s, want nil and 0",
			cfg.App.RawDNSRefresh, cfg.App.DNSRefresh)
	}
}

// Ground: contract (spec criterion 1) — an explicit zero duration is off, not
// an error: unlike idle_timeout there is a zero that means disabled here. A
// bare 0 is no duration at all and is refused by the decoder like any other
// bare number (TestDNSRefresh_ABareNumberIsRefusedLikeRamp).
func TestDNSRefresh_ZeroIsOffNotAnError(t *testing.T) {
	cfg, err := config.Parse(dnsYAML("backends.test", "  connections: 2\n  dns_refresh_interval: 0s\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if cfg.App.DNSRefresh != 0 {
		t.Errorf("DNSRefresh = %s, want 0: zero disables the refresh", cfg.App.DNSRefresh)
	}
}

// Ground: boundary (spec criterion 2) — a negative interval is refused before
// dialing, named by the key and printed as a duration.
func TestDNSRefresh_ANegativeIntervalIsRefused(t *testing.T) {
	for _, text := range []string{"-1s", "-500ms"} {
		t.Run(text, func(t *testing.T) {
			_, err := config.Parse(dnsYAML("backends.test", "  connections: 2\n  dns_refresh_interval: "+text+"\n"))
			if !errors.Is(err, config.ErrInvalidDNSRefresh) {
				t.Fatalf("error = %v, want ErrInvalidDNSRefresh", err)
			}

			d, perr := time.ParseDuration(text)
			if perr != nil {
				t.Fatalf("test input %q: %v", text, perr)
			}
			if want := "invalid app.dns_refresh_interval: " + d.String() + " must be positive"; !strings.Contains(err.Error(), want) {
				t.Errorf("error %q, want it to say %q", err, want)
			}
		})
	}
}

// Ground: guard (the shape of idle_timeout) — a bare number is refused the way
// load.ramp refuses it: the decoder will not read it as a duration.
func TestDNSRefresh_ABareNumberIsRefusedLikeRamp(t *testing.T) {
	for _, literal := range []string{"30", `"30"`, "1.5"} {
		t.Run(literal, func(t *testing.T) {
			_, errRamp := config.Parse([]byte(strings.Replace(rampYAML, "RAMP", "  ramp: "+literal+"\n", 1)))
			if !errors.Is(errRamp, config.ErrReadConfig) {
				t.Fatalf("ramp: %s gives %v, the premise of this test is gone", literal, errRamp)
			}

			_, err := config.Parse(dnsYAML("backends.test", "  connections: 2\n  dns_refresh_interval: "+literal+"\n"))
			if !errors.Is(err, config.ErrReadConfig) {
				t.Errorf("dns_refresh_interval: %s gives %v, want the error ramp gives (ErrReadConfig)", literal, err)
			}
		})
	}
}

// Ground: contract (the shape of metadata_refresh) — a key with no value
// (`dns_refresh_interval:`, `~`, `null`) is refused with the line and the key:
// the decoder would read it as left out and the pool would never refresh
// without a word. The first inserted line of dnsYAML's app block is line 3.
// Mutation (drop the app.dns_refresh_interval entry of checkTree) dies on every row.
func TestDNSRefresh_NoValueIsRefusedWithTheLine(t *testing.T) {
	const want = "line 4: invalid app.dns_refresh_interval: has no value: write a duration such as 5m, or leave the key out"

	for _, tc := range []struct{ name, line string }{
		{"empty", "  dns_refresh_interval:\n"},
		{"tilde", "  dns_refresh_interval: ~\n"},
		{"null", "  dns_refresh_interval: null\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(dnsYAML("backends.test", "  connections: 2\n"+tc.line))
			if !errors.Is(err, config.ErrInvalidDNSRefresh) {
				t.Fatalf("error = %v, want ErrInvalidDNSRefresh", err)
			}
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q, want it to say %q", err, want)
			}
		})
	}
}

// Ground: boundary (spec criterion 2) — one connection is grpc-go's own
// resolver's: a refresh interval there is refused before dialing, actionable.
func TestDNSRefresh_OneConnectionIsRefused(t *testing.T) {
	for _, lines := range []string{
		"  dns_refresh_interval: 5s\n",                   // connections left out: 1
		"  connections: 1\n  dns_refresh_interval: 5s\n", // explicit 1
	} {
		_, err := config.Parse(dnsYAML("backends.test", lines))
		if !errors.Is(err, config.ErrInvalidDNSRefresh) {
			t.Fatalf("error = %v, want ErrInvalidDNSRefresh", err)
		}
		if !strings.Contains(err.Error(), "app.connections") || !strings.Contains(err.Error(), "2") {
			t.Errorf("error %q, want it to ask for app.connections of at least 2", err)
		}
	}
}

// Ground: boundary (spec criterion 2) — an IP literal never changes: IPv4 and
// bracketed IPv6 alike are refused, before dialing.
func TestDNSRefresh_AnIPLiteralIsRefused(t *testing.T) {
	// A bracketed IPv6 in YAML is a flow sequence, not a string: quoted it is
	// the literal the user would write.
	for _, host := range []string{"127.0.0.1", "::1", `"[::1]"`, "2001:db8::1"} {
		t.Run(host, func(t *testing.T) {
			_, err := config.Parse(dnsYAML(host, "  connections: 2\n  dns_refresh_interval: 5s\n"))
			if !errors.Is(err, config.ErrInvalidDNSRefresh) {
				t.Fatalf("error = %v, want ErrInvalidDNSRefresh", err)
			}
			if !strings.Contains(err.Error(), "hostname") {
				t.Errorf("error %q, want it to ask for a hostname", err)
			}
		})
	}
}

// Ground: boundary (spec criterion 2) — a target with a scheme names its own
// resolver: the sender does not resolve it, so a refresh interval is refused.
func TestDNSRefresh_ASchemeTargetIsRefused(t *testing.T) {
	_, err := config.Parse(dnsYAML("dns:///backends.test", "  connections: 2\n  dns_refresh_interval: 5s\n"))
	if !errors.Is(err, config.ErrInvalidDNSRefresh) {
		t.Fatalf("error = %v, want ErrInvalidDNSRefresh", err)
	}
	if !strings.Contains(err.Error(), "scheme") {
		t.Errorf("error %q, want it to name the scheme", err)
	}
}

// Ground: contract (spec criterion 2) — a refusal leaves the rest of the
// config untouched: hostname, port and address stay as written.
func TestDNSRefresh_AValidIntervalKeepsTheAddressAsWritten(t *testing.T) {
	cfg, err := config.Parse(dnsYAML("backends.test", "  connections: 3\n  dns_refresh_interval: 5s\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if cfg.App.Address != "backends.test:50051" {
		t.Errorf("address = %q, want backends.test:50051", cfg.App.Address)
	}
	if cfg.App.Connections != 3 {
		t.Errorf("connections = %d, want 3", cfg.App.Connections)
	}
}
