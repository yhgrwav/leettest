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
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/internal/authority"
)

// minMetadataRefresh is the shortest app.metadata_refresh: the files are not
// read oftener than that, and a token lives for minutes.
const minMetadataRefresh = time.Second

// MinIdleTimeout is the shortest app.idle_timeout: a shorter one would close
// the connection between two calls of an ordinary run.
const MinIdleTimeout = time.Second

// ErrInvalidIdleTimeout is an app.idle_timeout below 1s, 0 and a negative one
// included.
var ErrInvalidIdleTimeout = errors.New("invalid app.idle_timeout")

// metadataKey is what HTTP/2 carries as a header name once lowercased.
var metadataKey = regexp.MustCompile(`^[0-9a-z_.-]+$`)

// transportOwned are the headers grpc-go writes on every call; a second one
// from the config would go out next to its own.
var transportOwned = map[string]bool{"content-type": true, "te": true}

// notInHTTP2 are the connection-specific fields RFC 9113 section 8.2.2 forbids.
var notInHTTP2 = map[string]bool{
	"connection": true, "keep-alive": true, "proxy-connection": true,
	"transfer-encoding": true, "upgrade": true,
}

// envRef is ${NAME}; "$${" before it writes a literal "${" instead.
var envRef = regexp.MustCompile(`\$?\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnvRefs replaces every ${NAME} of value by fn(NAME) and every "$${"
// by a literal "${": the one place that knows the grammar.
func expandEnvRefs(value string, fn func(name string) string) string {
	return envRef.ReplaceAllStringFunc(value, func(ref string) string {
		if strings.HasPrefix(ref, "$$") {
			return ref[1:]
		}

		return fn(envRef.FindStringSubmatch(ref)[1])
	})
}

// SubstitutedEnvNames are the variables a metadata value reads, in the order
// they appear: the ${NAME} that metadata resolution replaces, not the
// "$${NAME}" it leaves as text. A caller that must tell what was substituted
// asks here, so that it cannot disagree with the loader.
func SubstitutedEnvNames(value string) []string {
	var names []string

	expandEnvRefs(value, func(name string) string {
		names = append(names, name)

		return ""
	})

	return names
}

// resolveMetadata lowercases keys and fills ${NAME}. Errors name the key and
// the variable, never the value: it may be a secret.
func (a *App) resolveMetadata() error {
	if len(a.RawMetadata) == 0 {
		return nil
	}

	out := make(map[string]string, len(a.RawMetadata))
	seen := make(map[string]bool, len(a.RawMetadata))

	var (
		errs  []error
		files []fileHeader
	)

	for raw, value := range a.RawMetadata {
		key := strings.ToLower(raw)

		switch {
		case !metadataKey.MatchString(key):
			errs = append(errs, fmt.Errorf("%w: key %q: only letters, digits, '-', '_' and '.'", ErrInvalidMetadata, raw))
			continue
		case strings.HasPrefix(key, "grpc-"):
			errs = append(errs, fmt.Errorf("%w: key %q: grpc- is reserved by gRPC", ErrInvalidMetadata, raw))
			continue
		case transportOwned[key]:
			errs = append(errs, fmt.Errorf("%w: key %q: set by the gRPC transport", ErrInvalidMetadata, key))
			continue
		case notInHTTP2[key]:
			errs = append(errs, fmt.Errorf("%w: key %q: not allowed in HTTP/2", ErrInvalidMetadata, key))
			continue
		}

		if seen[key] {
			errs = append(errs, fmt.Errorf("%w: key %q twice: keys are case-insensitive", ErrInvalidMetadata, key))
			continue
		}

		seen[key] = true

		// References to files are cut out before ${NAME} is filled: a path is
		// taken as written.
		parts, problem := splitFileRefs(value)
		if problem != "" {
			errs = append(errs, fmt.Errorf("%w: key %q: %s", ErrInvalidMetadata, key, problem))
			continue
		}

		readsFile := slices.ContainsFunc(parts, func(p valuePart) bool { return p.path != "" })
		if readsFile && key == "user-agent" {
			errs = append(errs, fmt.Errorf("%w: key %q: cannot come from a file: it is set when the connection is made", ErrInvalidMetadata, key))
			continue
		}

		var (
			problems []error
			literal  strings.Builder
		)

		for i := range parts {
			if parts[i].path != "" {
				continue
			}

			parts[i].text = expandEnvRefs(parts[i].text, func(name string) string {
				v, ok := os.LookupEnv(name)
				switch {
				case !ok:
					problems = append(problems, fmt.Errorf("%w: key %q uses ${%s}, which is not set; %s", ErrInvalidMetadata, key, name, envHint(name)))
				case v == "":
					problems = append(problems, fmt.Errorf("%w: key %q uses ${%s}, which is set but empty; %s", ErrInvalidMetadata, key, name, envHint(name)))
				}

				return v
			})
			literal.WriteString(parts[i].text)
		}

		binary := strings.HasSuffix(key, "-bin")

		if len(problems) == 0 && !printableASCII(literal.String()) {
			// Where the value came from is named, not what it holds.
			problems = append(problems, fmt.Errorf("%w: key %q: the value must be printable ASCII (%%x20-%%x7E)", ErrInvalidMetadata, key))
		}

		if len(problems) > 0 {
			errs = append(errs, problems...)
			continue
		}

		if readsFile {
			files = append(files, fileHeader{key: key, parts: parts, binary: binary})
			continue
		}

		if binary {
			// The whole assembled string is decoded once: a piece of it may be too
			// short for a group on its own.
			data, reason := decodeCanonicalBase64(literal.String())
			if reason != "" {
				errs = append(errs, fmt.Errorf("%w: key %q: %s", ErrInvalidMetadata, key, reason))
				continue
			}

			out[key] = string(data)
			continue
		}

		out[key] = literal.String()
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	if len(out) > 0 {
		a.Metadata = out
	}

	slices.SortFunc(files, func(x, y fileHeader) int { return strings.Compare(x.key, y.key) })
	a.fileHeaders = files

	return nil
}

// resolveMetadataRefresh reads app.metadata_refresh. A duration to read the
// files again with no file to read is refused, not ignored.
func (a *App) resolveMetadataRefresh() error {
	if a.RawMetadataRefresh == nil {
		return nil
	}

	if d := *a.RawMetadataRefresh; d < minMetadataRefresh {
		return fmt.Errorf("%w: %s is below the minimum of %s", ErrInvalidMetadataRefresh, d, minMetadataRefresh)
	}

	if len(a.fileHeaders) == 0 {
		return fmt.Errorf("%w: no value in app.metadata reads a file; leave the key out", ErrInvalidMetadataRefresh)
	}

	a.MetadataRefresh = *a.RawMetadataRefresh

	return nil
}

// resolveIdleTimeout reads app.idle_timeout. Left out it stays 0, grpc-go's own
// 30 minutes; there is no 0 that means off, so 0s is refused like a negative.
func (a *App) resolveIdleTimeout() error {
	if a.RawIdleTimeout == nil {
		return nil
	}

	if d := *a.RawIdleTimeout; d < MinIdleTimeout {
		return fmt.Errorf("%w: %s is below the minimum of %s", ErrInvalidIdleTimeout, d, MinIdleTimeout)
	}

	a.IdleTimeout = *a.RawIdleTimeout

	return nil
}

// resolveDNSRefresh reads app.dns_refresh_interval. Left out or zero it stays
// 0: the addresses are fixed, today's rules. A positive one needs a bare
// hostname with connections >= 2: an IP literal never changes, a scheme names
// its own resolver, and one connection is grpc-go's own resolver's.
func (a *App) resolveDNSRefresh() error {
	if a.RawDNSRefresh == nil {
		return nil
	}

	d := *a.RawDNSRefresh
	if d < 0 {
		return fmt.Errorf("%w: %s must be positive; leave the key out or write 0 to keep the addresses fixed", ErrInvalidDNSRefresh, d)
	}
	if d == 0 {
		return nil
	}

	if strings.Contains(a.Target.IP, "://") {
		return fmt.Errorf("%w: the target has a scheme, which names its own resolver; use a bare hostname or leave the key out", ErrInvalidDNSRefresh)
	}

	host := strings.TrimSuffix(strings.TrimPrefix(a.Target.IP, "["), "]")
	if _, err := netip.ParseAddr(host); err == nil {
		return fmt.Errorf("%w: %q is an IP literal, which never changes; use a hostname or leave the key out", ErrInvalidDNSRefresh, a.Target.IP)
	}

	if a.Connections < 2 {
		return fmt.Errorf("%w: a refresh needs app.connections of at least 2; raise it or leave the key out", ErrInvalidDNSRefresh)
	}

	a.DNSRefresh = d

	return nil
}

// Keepalive is app.keepalive as written: every key optional to the decoder so
// that a block with only time is read, and resolveKeepalive refuses what must
// be there. The pointers tell a key left out from one written.
type Keepalive struct {
	Time                *time.Duration `yaml:"time"`
	Timeout             *time.Duration `yaml:"timeout"`
	PermitWithoutStream *bool          `yaml:"permit_without_stream"`
	ServerMinTime       *time.Duration `yaml:"server_min_time"`
}

// ResolvedKeepalive is app.keepalive with the defaults filled: Time at least
// max(MinKeepaliveTime, ServerMinTime), Timeout 20s and PermitWithoutStream
// false when left out, ServerMinTime grpc-go's own 5m server policy.
// ServerMinTime is a local validation hint only; it never goes on the wire.
type ResolvedKeepalive struct {
	Time                time.Duration
	Timeout             time.Duration
	PermitWithoutStream bool
	ServerMinTime       time.Duration
}

// MinKeepaliveTime is the client floor of app.keepalive.time: below it grpc-go
// clamps the interval silently, and the run would ping oftener than configured.
const MinKeepaliveTime = 10 * time.Second

// DefaultKeepaliveTimeout is app.keepalive.timeout left out: grpc-go's own 20s.
const DefaultKeepaliveTimeout = 20 * time.Second

// DefaultKeepaliveServerMinTime is app.keepalive.server_min_time left out:
// grpc-go's default server enforcement, which answers pings sent oftener with
// GOAWAY ENHANCE_YOUR_CALM "too_many_pings". No probe can verify a peer's real
// policy; the hint is the operator's word about it.
const DefaultKeepaliveServerMinTime = 5 * time.Minute

// resolveKeepalive reads app.keepalive. Left out it stays nil: no keepalive
// observer, timer or per-call branch in the sender. A block requires an
// explicit time; durations must be positive; time must reach the larger of the
// client floor and the hint, equality accepted.
func (a *App) resolveKeepalive() error {
	raw := a.RawKeepalive
	if raw == nil {
		return nil
	}

	if raw.Time == nil {
		return fmt.Errorf("%w: app.keepalive.time is required when the block is set; write a duration such as 6m, or leave the block out", ErrInvalidKeepalive)
	}

	for _, key := range []struct {
		name string
		d    *time.Duration
	}{
		{"time", raw.Time}, {"timeout", raw.Timeout}, {"server_min_time", raw.ServerMinTime},
	} {
		if key.d != nil && *key.d <= 0 {
			return fmt.Errorf("%w: app.keepalive.%s must be a positive duration, got %s", ErrInvalidKeepalive, key.name, *key.d)
		}
	}

	k := ResolvedKeepalive{
		Time:          *raw.Time,
		Timeout:       DefaultKeepaliveTimeout,
		ServerMinTime: DefaultKeepaliveServerMinTime,
	}
	if raw.Timeout != nil {
		k.Timeout = *raw.Timeout
	}
	if raw.PermitWithoutStream != nil {
		k.PermitWithoutStream = *raw.PermitWithoutStream
	}
	if raw.ServerMinTime != nil {
		k.ServerMinTime = *raw.ServerMinTime
	}

	if floor := max(MinKeepaliveTime, k.ServerMinTime); k.Time < floor {
		return fmt.Errorf("%w: app.keepalive.time %s is below the minimum of %s", ErrInvalidKeepalive, k.Time, floor)
	}

	a.Keepalive = &k

	return nil
}

// envHint is the command that fixes a missing variable. <value> stays as written: what the
// variable holds is never printed.
func envHint(name string) string {
	return "set it before the run: export " + name + "=<value>"
}

// printableASCII is what gRPC carries as an ASCII header value.
func printableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}

	return true
}

// resolveCompression reads app.compression: gzip, or left out for none. The
// name is exact; it is the encoding's registered one.
func (a *App) resolveCompression() error {
	if a.RawCompression == nil {
		return nil
	}

	if *a.RawCompression != "gzip" {
		return fmt.Errorf("%w: %q", ErrInvalidCompression, *a.RawCompression)
	}

	a.Compression = *a.RawCompression

	return nil
}

var sizeUnits = map[string]int64{
	"b": 1, "kb": 1e3, "mb": 1e6, "gb": 1e9, "kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30,
}

var sizePattern = regexp.MustCompile(`^(\d+)\s*([A-Za-z]+)$`)

// resolveMaxResponseSize reads a size such as 16MiB. A bare number is refused:
// 16 would be read as bytes by one person and megabytes by another.
func (a *App) resolveMaxResponseSize() error {
	if a.RawMaxResponseSize == nil {
		return nil
	}

	m := sizePattern.FindStringSubmatch(strings.TrimSpace(*a.RawMaxResponseSize))
	if m == nil {
		return fmt.Errorf("%w: %q", ErrInvalidMaxResponseSize, *a.RawMaxResponseSize)
	}

	unit, ok := sizeUnits[strings.ToLower(m[2])]
	n, err := strconv.ParseInt(m[1], 10, 64)

	// grpc-go takes the limit as an int and frames a message with a 32-bit
	// length; a limit it cannot hold is refused rather than wrapped.
	if !ok || err != nil || n <= 0 || n > math.MaxInt32/unit {
		return fmt.Errorf("%w: %q", ErrInvalidMaxResponseSize, *a.RawMaxResponseSize)
	}

	a.MaxResponseBytes = int(n * unit)

	return nil
}

// resolveAuthority reads app.authority: the HTTP/2 :authority to send on every
// call, or left out for the target's own host. It is checked where it is read,
// so a run never opens a connection with a name that cannot route anything.
// Nothing here resolves or dials the value: it is a header, not an address.
func (a *App) resolveAuthority() error {
	if a.Authority == "" {
		return nil
	}

	if !authority.Valid(a.Authority) {
		// The key is named and the value is not: what someone pasted may hold
		// a credential in the userinfo of a URL.
		return fmt.Errorf("%w: check app.authority", ErrInvalidAuthority)
	}

	if a.UseTLS && a.ServerName == "" {
		// Trusting the override silently would decide which certificate counts
		// instead of app.server_name doing it.
		return ErrAuthorityNeedsServerName
	}

	return nil
}

// Connection counts the config accepts.
const (
	minConnections = 1
	maxConnections = 256
)

// resolveConnections reads app.connections, 1 when it is left out. What is not
// a whole number (2.0, 2.5, "two") is refused like one out of range, not
// rounded or read as 1; the message prints the value as written.
func (a *App) resolveConnections() error {
	if a.RawConnections == nil {
		a.Connections = minConnections

		return nil
	}

	text := string(*a.RawConnections)
	n, err := strconv.Atoi(text)
	if err != nil || n < minConnections || n > maxConnections {
		return fmt.Errorf("%w: %s", ErrInvalidConnections, text)
	}

	a.Connections = n

	return nil
}

func (a *App) validateTLSFiles() error {
	if !a.UseTLS && (a.CA != "" || a.Cert != "" || a.Key != "" || a.ServerName != "") {
		return ErrTLSFilesWithoutTLS
	}
	if (a.Cert == "") != (a.Key == "") {
		return ErrCertWithoutKey
	}

	return nil
}

// relativeTo makes the certificate paths, the histograms file and the paths of ${file:PATH}
// relative to dir. A file path keeps the text as written for messages: only
// where it is read from moves.
func (a *App) relativeTo(dir string) {
	for _, p := range []*string{&a.CA, &a.Cert, &a.Key, &a.HistogramsFile} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(dir, *p)
		}
	}

	for _, h := range a.fileHeaders {
		for i := range h.parts {
			if p := &h.parts[i]; p.path != "" && !filepath.IsAbs(p.path) {
				p.from = filepath.Join(dir, p.path)
			}
		}
	}
}
