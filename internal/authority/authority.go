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

// Package authority says which strings can be an HTTP/2 :authority override.
// pkg/config and pkg/grpcsender share it, so a config that parses is never
// refused at connect time.
package authority

import (
	"net/netip"
	"strconv"
	"strings"
)

// A :authority longer than this is not a name any ingress routes on; RFC 1035
// puts the same cap on a DNS name.
const maxLen = 253

// Valid reports whether s is a DNS host name, an IPv4 literal or a bracketed
// IPv6 address without a zone, each with an optional decimal port from 1 to
// 65535. Nothing is resolved: s is only looked at.
func Valid(s string) bool {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		host, port, ok := strings.Cut(rest, "]")
		if !ok || !isIPv6(host) {
			return false
		}
		if port == "" {
			return true
		}
		port, ok = strings.CutPrefix(port, ":")

		return ok && isPort(port)
	}

	host, port, hasPort := strings.Cut(s, ":")
	if hasPort && !isPort(port) {
		return false
	}

	// Digits and dots alone can only be an IPv4 address, spelled out in full.
	if strings.Trim(host, "0123456789.") == "" {
		addr, err := netip.ParseAddr(host)

		return err == nil && addr.Is4()
	}

	return isDNSName(host)
}

func isIPv6(s string) bool {
	addr, err := netip.ParseAddr(s)

	return err == nil && addr.Is6() && addr.Zone() == ""
}

func isPort(s string) bool {
	n, err := strconv.ParseUint(s, 10, 16)

	return err == nil && n > 0
}

// isDNSName reports whether s is at most maxLen bytes of dot-separated labels of
// letters, digits and '-', 1 to 63 each, never starting or ending with '-'.
func isDNSName(s string) bool {
	if len(s) > maxLen {
		return false
	}

	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		if strings.IndexFunc(label, notLabelRune) >= 0 {
			return false
		}
	}

	return true
}

func notLabelRune(r rune) bool {
	return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-'
}
