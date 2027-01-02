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

package authority_test

import (
	"encoding/hex"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/internal/authority"
)

const dnsLabel = `[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?`

var (
	authoritySyntax = regexp.MustCompile(`^(?:\[([0-9A-Fa-f:.]+)\]|([A-Za-z0-9.-]+))(?::([0-9]+))?$`)
	dnsSyntax       = regexp.MustCompile(`^` + dnsLabel + `(?:\.` + dnsLabel + `)*$`)
	ipv4OnlySyntax  = regexp.MustCompile(`^[0-9.]+$`)
)

// validAuthorityGrammar checks the documented grammar with regular
// expressions rather than the production label and delimiter scanner.
// The standard library supplies the interpretation of IP literals and ports.
func validAuthorityGrammar(text string) bool {
	parts := authoritySyntax.FindStringSubmatch(text)
	if parts == nil {
		return false
	}
	if parts[3] != "" {
		port, err := strconv.ParseUint(parts[3], 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	if parts[1] != "" {
		addr, err := netip.ParseAddr(parts[1])
		return err == nil && addr.Is6()
	}

	host := parts[2]
	if ipv4OnlySyntax.MatchString(host) {
		addr, err := netip.ParseAddr(host)
		return err == nil && addr.Is4()
	}

	return len(host) <= 253 && dnsSyntax.MatchString(host)
}

// Ground: boundary — authority accepts DNS names, full IPv4 and bracketed
// IPv6 literals, with the documented label, name and port limits. This is
// only string validation; no lookup or connection is needed.
func FuzzAuthority(f *testing.F) {
	longPrefix := strings.Repeat(strings.Repeat("a", 63)+".", 3)
	for _, seed := range []string{
		"", "a", "edge.example.test", "EDGE.example.test:000443",
		"127.0.0.1", "127.1", "192.0.2.1:65535", "[::1]", "[2001:db8::1]:1",
		"edge.test:0", "edge.test:65536", "a..test", "-a.test", "a-.test", "中文",
		"edge.test/path", "edge.test:443 ", "[::1", "[::1]:", "a\n", "a\x00",
		strings.Repeat("a", 63), strings.Repeat("a", 64),
		longPrefix + strings.Repeat("a", 61), longPrefix + strings.Repeat("a", 62),
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1024 {
			t.Skip()
		}

		text := string(raw)
		if authority.Valid(text) != validAuthorityGrammar(text) {
			t.Fatal("authority validation disagrees with the host and port grammar")
		}

		// Every mutation also supplies valid names, so valid branches do
		// not depend on chance mutations of syntactically valid seeds.
		label := "a" + hex.EncodeToString(raw[:min(len(raw), 31)])
		var ipv4 [4]byte
		var ipv6 [16]byte
		copy(ipv4[:], raw)
		copy(ipv6[:], raw)
		for _, host := range []string{label + ".test", netip.AddrFrom4(ipv4).String(), "[" + netip.AddrFrom16(ipv6).String() + "]"} {
			if !authority.Valid(host) || !authority.Valid(host+":1") || !authority.Valid(host+":65535") {
				t.Fatal("canonical name or valid port was refused")
			}
			if authority.Valid(host+":0") || authority.Valid(host+":65536") {
				t.Fatal("out-of-range port was accepted")
			}
		}
	})
}
