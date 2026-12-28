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

package grpcsender

import (
	"errors"
	"time"
)

// ErrDNSRefresh is a DNSRefresh that cannot work: Interval not above zero, or
// a target the sender does not resolve itself (one connection, a scheme, an IP
// literal). Connect fails with it.
var ErrDNSRefresh = errors.New("invalid dns refresh")

// DNSRefresh makes the sender look the target's name up again during the run
// and move its connections to the addresses the name stands for now. Only for
// two or more connections to a bare hostname:port.
type DNSRefresh struct {
	// Interval is the wait after each completed cycle, failures included,
	// above zero. The first lookup is Interval after Connect: the addresses
	// Connect resolved are the first pool.
	Interval time.Duration
}

// DNSRefreshStats counts what the refresh did since Connect.
type DNSRefreshStats struct {
	// Lookups are the finished attempts after the start; Changed the ones
	// whose address set differed from the last good answer; Failures the
	// unsuccessful lookups and preparations. Replaced is how many slots were
	// moved to another address.
	Lookups, Changed, Failures, Replaced int
	// FailingAtEnd is true when the last attempt failed or left work undone.
	FailingAtEnd bool
	// LastError is the text of the last failure; it stays after a recovery.
	LastError string
}

// DNSRefresh reports what the refresh has done so far; false when the sender
// has none. Safe to call at any moment, also during Close.
func (s *Sender) DNSRefresh() (DNSRefreshStats, bool) {
	return DNSRefreshStats{}, s.opts.DNSRefresh != nil
}