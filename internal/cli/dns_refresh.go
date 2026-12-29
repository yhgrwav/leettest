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
	"fmt"
	"io"
	"time"
)

// DNSRefresh is what the DNS refresh did during a run or a search: the
// interval app.dns_refresh_interval set and the sender's counters at the end.
// A report without refresh carries nil.
type DNSRefresh struct {
	Every                                time.Duration
	Lookups, Changed, Failures, Replaced int
	// FailingAtEnd is true when the last cycle failed.
	FailingAtEnd bool
	// LastError is the text of the last failure; it stays after a recovery.
	LastError string
}

// dnsRefreshNotes are the disclosure of the refresh and, after a failure, the
// warning about stale routing; nothing when the run had no refresh. They are
// notes, so JSON has them without a field of its own.
func (l ReportLanguage) dnsRefreshNotes(r *DNSRefresh) []string {
	if r == nil {
		return nil
	}

	notes := []string{l.format("dns refresh: every %s, %d lookups, %d changed, %d replaced, %d failed; "+
		"each connection row is a slot: it sums the calls to every address it held",
		r.Every, r.Lookups, r.Changed, r.Replaced, r.Failures)}

	if r.Failures > 0 {
		warning := l.format("warning: routing may have been stale: the last pool stayed in use; last error: %s", r.LastError)
		if r.FailingAtEnd {
			warning += l.text(" (failing at the end)")
		}

		notes = append(notes, warning)
	}

	return notes
}

// printDNSRefresh writes the same lines under a search's settings, which has
// no notes of its own.
func printDNSRefresh(w io.Writer, r *DNSRefresh) {
	for _, note := range reportLang(w).dnsRefreshNotes(r) {
		fmt.Fprintln(w, note)
	}
}
