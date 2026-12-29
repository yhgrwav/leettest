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
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// CloseStats is how the connections of a run or a search were closed, as the
// sender counted it. A report whose sender does not count carries nil.
type CloseStats struct {
	// IdleOurs are the closes with no call on the connection made by LeetTest's
	// own app.idle_timeout; IdlePeer those by the other side or the network
	// after PeerIdleMin or more without calls; Busy those with calls on it.
	IdleOurs, IdlePeer, Busy int
	PeerIdleMin              time.Duration
	// IdleTimeout is the idle timeout the connections ran with: app.idle_timeout
	// as configured, or the sender's default when the key was left out.
	IdleTimeout time.Duration
	// IdleDefault is true when the key was left out and IdleTimeout is the
	// default.
	IdleDefault bool
	// ConnectTimeout is the -connect-timeout the run was started with: the
	// check before the start refuses an app.idle_timeout shorter than it, so
	// an advice must stay above it to be followable. Zero when unknown: the
	// config minimum alone guards the advice then.
	ConnectTimeout time.Duration
	// PingRejected is true when the other side answered our keepalive pings
	// with GOAWAY too_many_pings at least once. Text note only.
	PingRejected bool
}

// closesNotes are the lines about how the connections were closed: one for the
// closes with no call on the connection, one for those with calls on it; a
// part with a zero count is left out, and nothing is said when nothing was
// counted.
func (l ReportLanguage) closesNotes(c *CloseStats) []string {
	if c == nil {
		return nil
	}

	var notes []string

	if c.IdleOurs > 0 || c.IdlePeer > 0 {
		var parts []string

		if c.IdleOurs > 0 {
			by := "app.idle_timeout"
			if c.IdleDefault {
				by = l.text("the default idle timeout")
			}

			parts = append(parts, l.format("%d by %s %s", c.IdleOurs, by, c.IdleTimeout))
		}

		if c.IdlePeer > 0 {
			parts = append(parts, l.format("%d by the other side or the network after %s or more without calls",
				c.IdlePeer, floorIdle(c.PeerIdleMin)))
		}

		line := l.text("closed with no call on it: ") + strings.Join(parts, ", ")
		if advice := l.idleAdvice(c); advice != "" {
			line += "; " + advice
		}

		notes = append(notes, line)
	}

	if c.Busy > 0 {
		notes = append(notes, l.format("closed while calls were on it: %d", c.Busy))
	}

	if c.PingRejected {
		// Said once per report, however many transports were refused. It
		// names no server minimum: the frame carries none.
		notes = append(notes, l.text("the other side rejected the keepalive ping policy (GOAWAY too_many_pings): increase app.keepalive.time, set permit_without_stream to false, or remove app.keepalive"))
	}

	return notes
}

// idleAdvice is the way out of closes by the other side: an app.idle_timeout
// below the shortest time one of them waited. Not given when our timer is
// already below it (it would have closed first, so the other side's closes
// came from something else), nor when no value could follow it: the config
// accepts nothing under config.MinIdleTimeout, and the check before the start
// refuses anything shorter than -connect-timeout, so the value must stay above
// both.
func (l ReportLanguage) idleAdvice(c *CloseStats) string {
	if c.IdlePeer == 0 || c.IdleTimeout != 0 && c.IdleTimeout < c.PeerIdleMin {
		return ""
	}

	below := floorIdle(c.PeerIdleMin)
	if below <= max(config.MinIdleTimeout, c.ConnectTimeout) {
		return ""
	}

	return l.format("set app.idle_timeout below %s", below)
}

// floorIdle rounds down: to whole seconds from 10s, to milliseconds below it.
// "Below X" must not overstate X, so never up.
func floorIdle(d time.Duration) time.Duration {
	if d >= 10*time.Second {
		return d.Truncate(time.Second)
	}

	return d.Truncate(time.Millisecond)
}

// closesFields are the closes as the JSON has them: the counts, and the
// shortest idle time of the other side's closes in microseconds, null while
// there was none. All null when the sender did not count: not counted is not
// none closed.
func closesFields(c *CloseStats) (ours, peer, busy *int, peerIdleMinUS *int64) {
	if c == nil {
		return nil, nil, nil, nil
	}

	if c.IdlePeer > 0 {
		us := micros(c.PeerIdleMin)
		peerIdleMinUS = &us
	}

	o, p, b := c.IdleOurs, c.IdlePeer, c.Busy

	return &o, &p, &b, peerIdleMinUS
}

// jsonCloses is the closes of a search: one sender serves all its steps, so
// the counts are the search's, once. Null when the sender did not count.
type jsonCloses struct {
	ClosedIdleOurs *int   `json:"closed_idle_ours"`
	ClosedIdlePeer *int   `json:"closed_idle_peer"`
	ClosedBusy     *int   `json:"closed_busy"`
	PeerIdleMinUS  *int64 `json:"peer_idle_min_us"`
}

func closesJSONOf(c *CloseStats) *jsonCloses {
	if c == nil {
		return nil
	}

	out := new(jsonCloses)
	out.ClosedIdleOurs, out.ClosedIdlePeer, out.ClosedBusy, out.PeerIdleMinUS = closesFields(c)

	return out
}
