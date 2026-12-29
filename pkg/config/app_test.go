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
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// withApp is validYAML with extra lines appended under app:.
func withApp(lines string) []byte {
	return []byte(strings.Replace(validYAML, "app:\n", "app:\n"+lines, 1))
}

// Ground: contract — pkg/config is a library API; callers get this without our CLI.
func TestMetadata_KeysAreLowercasedAndValuesKeptAsWritten(t *testing.T) {
	cfg, err := config.Parse(withApp("  metadata:\n    Authorization: Bearer abc\n    x-api-key: \"k 1\"\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[string]string{"authorization": "Bearer abc", "x-api-key": "k 1"}
	if len(cfg.App.Metadata) != len(want) {
		t.Fatalf("metadata %v, want %v", cfg.App.Metadata, want)
	}
	for k, v := range want {
		if cfg.App.Metadata[k] != v {
			t.Errorf("metadata[%q] = %q, want %q", k, cfg.App.Metadata[k], v)
		}
	}
}

// Ground: contract — off means absent: no metadata leaves the map nil, so the sender adds nothing.
func TestMetadata_AbsentIsNil(t *testing.T) {
	for _, raw := range [][]byte{[]byte(validYAML), withApp("  metadata: {}\n")} {
		cfg, err := config.Parse(raw)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if cfg.App.Metadata != nil {
			t.Errorf("metadata %v, want nil", cfg.App.Metadata)
		}
	}
}

// Ground: contract — a key gRPC reserves or HTTP/2 cannot carry fails before the run, naming the
// key; the value is not printed, it may be a secret.
func TestMetadata_BadKeysAreRefused(t *testing.T) {
	cases := []struct{ name, key string }{
		{"reserved grpc- prefix", "grpc-timeout"},
		{"pseudo-header", "\":authority\""},
		{"space inside", "\"x api\""},
		{"empty", "\"\""},
		{"same key twice after lowercasing", "X-Api-Key: a\n    x-api-key"},
		// A -bin key is refused only by its value now (reviews/free-binary-metadata.md §1);
		// the name alone is legal, so it is no longer a case here.
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := config.Parse(withApp("  metadata:\n    " + c.key + ": s3cret\n"))
			if !errors.Is(err, config.ErrInvalidMetadata) {
				t.Fatalf("err = %v, want ErrInvalidMetadata", err)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("the error prints the value: %v", err)
			}
		})
	}
}

// Ground: contract — secrets stay out of the file: ${NAME} is read from the environment.
func TestMetadata_ValueFromTheEnvironment(t *testing.T) {
	t.Setenv("LEETTEST_TOKEN", "t0ken")

	cfg, err := config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_TOKEN}\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["authorization"]; got != "Bearer t0ken" {
		t.Errorf("authorization = %q, want %q", got, "Bearer t0ken")
	}
}

// Ground: contract — an unset variable would send an empty token and every call would fail as
// the target's fault; it is refused before the run, naming the variable.
func TestMetadata_UnsetVariableIsRefused(t *testing.T) {
	_, err := config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_NOT_SET_ANYWHERE}\n"))
	if !errors.Is(err, config.ErrInvalidMetadata) {
		t.Fatalf("err = %v, want ErrInvalidMetadata", err)
	}
	if !strings.Contains(err.Error(), "LEETTEST_NOT_SET_ANYWHERE") {
		t.Errorf("the error does not name the variable: %v", err)
	}
}

// Ground: contract — only ${NAME} is a reference: a lone $ in a token is kept, not eaten.
func TestMetadata_ALoneDollarIsKept(t *testing.T) {
	cfg, err := config.Parse(withApp("  metadata:\n    x-api-key: a$b\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["x-api-key"]; got != "a$b" {
		t.Errorf("x-api-key = %q, want %q", got, "a$b")
	}
}

// Ground: contract — certificate files with TLS off would be silently ignored.
func TestTLSFiles_RefusedWithTLSOff(t *testing.T) {
	for _, line := range []string{"  ca: ca.pem\n", "  cert: c.pem\n  key: k.pem\n"} {
		_, err := config.Parse(withApp("  tls: false\n" + line))
		if !errors.Is(err, config.ErrTLSFilesWithoutTLS) {
			t.Errorf("%q: err = %v, want ErrTLSFilesWithoutTLS", line, err)
		}
	}
}

// Ground: contract — a client certificate is useless without its key and the other way round.
func TestTLSFiles_CertAndKeyComeTogether(t *testing.T) {
	for _, line := range []string{"  cert: c.pem\n", "  key: k.pem\n"} {
		_, err := config.Parse(withApp(line))
		if !errors.Is(err, config.ErrCertWithoutKey) {
			t.Errorf("%q: err = %v, want ErrCertWithoutKey", line, err)
		}
	}
}

// Ground: contract — a relative path means next to the config file, wherever the run starts;
// an absolute one is kept.
func TestTLSFiles_RelativeToTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "elsewhere", "key.pem")
	path := filepath.Join(dir, "run.yaml")

	if err := os.WriteFile(path, withApp("  ca: certs/ca.pem\n  cert: client.pem\n  key: "+abs+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if want := filepath.Join(dir, "certs", "ca.pem"); cfg.App.CA != want {
		t.Errorf("ca = %q, want %q", cfg.App.CA, want)
	}
	if want := filepath.Join(dir, "client.pem"); cfg.App.Cert != want {
		t.Errorf("cert = %q, want %q", cfg.App.Cert, want)
	}
	if cfg.App.Key != abs {
		t.Errorf("key = %q, want %q", cfg.App.Key, abs)
	}
}

// Ground: contract — gRPC carries an ASCII header value only as printable %x20-%x7E (grpc-go
// v1.84.0 internal/metadata ValidatePair refuses the rest on every send); refused before the run
// instead of a run where every call fails locally. The value stays out of the error.
func TestMetadata_ValuesOutsidePrintableASCIIAreRefused(t *testing.T) {
	for _, v := range []string{`"s3cret-é"`, `"s3cret\tx"`, `"s3cret\u0001"`} {
		_, err := config.Parse(withApp("  metadata:\n    authorization: " + v + "\n"))
		if !errors.Is(err, config.ErrInvalidMetadata) {
			t.Errorf("%s: err = %v, want ErrInvalidMetadata", v, err)
			continue
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("the error prints the value: %v", err)
		}
	}
}

// Ground: contract — pkg/config is a library API; the size is written the way people write it,
// and each unit means what its standard says: MB is 10^6, MiB is 2^20.
func TestMaxResponseSize_Units(t *testing.T) {
	cases := map[string]int{
		"1048576B": 1048576,
		"512KiB":   512 << 10,
		"16MiB":    16 << 20,
		"1GiB":     1 << 30,
		"16MB":     16_000_000,
		"16 MiB":   16 << 20,
		"16mib":    16 << 20,
		"100KB":    100_000,
		"2GB":      2_000_000_000,
	}

	for raw, want := range cases {
		cfg, err := config.Parse(withApp("  max_response_size: " + raw + "\n"))
		if err != nil {
			t.Errorf("%s: %v", raw, err)
			continue
		}
		if cfg.App.MaxResponseBytes != want {
			t.Errorf("%s = %d bytes, want %d", raw, cfg.App.MaxResponseBytes, want)
		}
	}
}

// Ground: boundary — grpc-go holds a limit in an int32. Past it grpc-go's
// limit would sit below ours and refuse replies first, in words that also mean
// the target refused our request.
func TestMaxResponseSize_TheInt32LimitIsTheLargest(t *testing.T) {
	cfg, err := config.Parse(withApp("  max_response_size: 2147483647B\n"))
	if err != nil || cfg.App.MaxResponseBytes != math.MaxInt32 {
		t.Errorf("2147483647B: %d bytes, err %v; want accepted as is", cfg.App.MaxResponseBytes, err)
	}
	for _, raw := range []string{"2147483648B", "2GiB"} {
		if _, err := config.Parse(withApp("  max_response_size: " + raw + "\n")); !errors.Is(err, config.ErrInvalidMaxResponseSize) {
			t.Errorf("%s: err = %v, want ErrInvalidMaxResponseSize", raw, err)
		}
	}
}

// Ground: contract — a value read from the environment obeys the same rule, and the error names
// the variable, not what it holds.
func TestMetadata_EnvironmentValueOutsidePrintableASCIIIsRefused(t *testing.T) {
	t.Setenv("LEETTEST_TOKEN", "s3cret\nx")

	_, err := config.Parse(withApp("  metadata:\n    authorization: ${LEETTEST_TOKEN}\n"))
	if !errors.Is(err, config.ErrInvalidMetadata) {
		t.Fatalf("err = %v, want ErrInvalidMetadata", err)
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("the error prints the value: %v", err)
	}
}

// Ground: contract — server_name checks the target's certificate against a name other than the
// address; without TLS there is no certificate, so it would be silently ignored.
func TestServerName_RefusedWithTLSOff(t *testing.T) {
	_, err := config.Parse(withApp("  tls: false\n  server_name: api.internal\n"))
	if !errors.Is(err, config.ErrTLSFilesWithoutTLS) {
		t.Errorf("err = %v, want ErrTLSFilesWithoutTLS", err)
	}
}

// Ground: contract — pkg/config is a library API.
func TestServerName_Kept(t *testing.T) {
	cfg, err := config.Parse(withApp("  server_name: api.internal\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.ServerName != "api.internal" {
		t.Errorf("server name %q, want api.internal", cfg.App.ServerName)
	}
}

// Ground: contract — a variable that is set but empty would send "Bearer " and the run would show
// every call Unauthenticated as the target's fault; refused, and told apart from an unset one.
func TestMetadata_EmptyVariableIsRefusedApartFromUnset(t *testing.T) {
	t.Setenv("LEETTEST_EMPTY", "")

	_, empty := config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_EMPTY}\n"))
	_, unset := config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_NOT_SET_ANYWHERE}\n"))

	for _, err := range []error{empty, unset} {
		if !errors.Is(err, config.ErrInvalidMetadata) {
			t.Fatalf("err = %v, want ErrInvalidMetadata", err)
		}
	}
	if !strings.Contains(empty.Error(), "LEETTEST_EMPTY") || !strings.Contains(empty.Error(), "empty") {
		t.Errorf("the error for an empty variable does not say so: %v", empty)
	}
	if !strings.Contains(unset.Error(), "not set") {
		t.Errorf("the error for an unset variable does not say so: %v", unset)
	}
	if empty.Error() == strings.ReplaceAll(unset.Error(), "LEETTEST_NOT_SET_ANYWHERE", "LEETTEST_EMPTY") {
		t.Errorf("empty and unset read the same: %v", empty)
	}
}

// Ground: contract — a newcomer without the variable reads one error and knows the command to
// type: the variable is named in the reference and in the command, which carries the placeholder
// <value> as written (the real value is never known to us). Another variable name shows the name
// is taken from the config, not fixed.
func TestMetadata_UnsetVariableSaysHowToSetIt(t *testing.T) {
	for _, name := range []string{"LEETTEST_TOKEN", "LEETTEST_OTHER_KEY"} {
		t.Setenv(name, "") // restores the caller's value at the end
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}

		_, err := config.Parse(withApp("  metadata:\n    authorization: Bearer ${" + name + "}\n"))
		if !errors.Is(err, config.ErrInvalidMetadata) {
			t.Fatalf("%s: err = %v, want ErrInvalidMetadata", name, err)
		}

		msg := err.Error()
		for _, want := range []string{
			`key "authorization"`,
			"${" + name + "}",
			"not set",
			"export " + name + "=<value>",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s: the error lacks %q: %v", name, want, err)
			}
		}
		if n := strings.Count(msg, name); n != 2 {
			t.Errorf("%s: the name appears %d times, want 2 (the reference and the command): %v", name, n, err)
		}
		if strings.Contains(msg, "empty") {
			t.Errorf("%s: an unset variable is called empty: %v", name, err)
		}
	}
}

// Ground: contract — same shape for a variable that is set but empty, told apart from unset.
func TestMetadata_EmptyVariableSaysHowToSetIt(t *testing.T) {
	for _, name := range []string{"LEETTEST_TOKEN", "LEETTEST_OTHER_KEY"} {
		t.Setenv(name, "")

		_, err := config.Parse(withApp("  metadata:\n    authorization: Bearer ${" + name + "}\n"))
		if !errors.Is(err, config.ErrInvalidMetadata) {
			t.Fatalf("%s: err = %v, want ErrInvalidMetadata", name, err)
		}

		msg := err.Error()
		for _, want := range []string{
			`key "authorization"`,
			"${" + name + "}",
			"set but empty",
			"export " + name + "=<value>",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s: the error lacks %q: %v", name, want, err)
			}
		}
		if n := strings.Count(msg, name); n != 2 {
			t.Errorf("%s: the name appears %d times, want 2 (the reference and the command): %v", name, n, err)
		}
		if strings.Contains(msg, "not set") {
			t.Errorf("%s: an empty variable is called not set: %v", name, err)
		}
	}
}

// Ground: contract (secrets are never printed, #81) — the hint carries names and the placeholder
// only. An empty variable gets the command with <value>, not with whatever was read; a value that
// is set but refused stays out of the error whole.
func TestMetadata_HintNeverCarriesTheValue(t *testing.T) {
	t.Setenv("LEETTEST_TOKEN", "")

	_, err := config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_TOKEN}\n"))
	if err == nil || !strings.Contains(err.Error(), "export LEETTEST_TOKEN=<value>") {
		t.Errorf("an empty variable: err = %v, want the command with the placeholder", err)
	}

	t.Setenv("LEETTEST_TOKEN", "s3cret-é")

	_, err = config.Parse(withApp("  metadata:\n    authorization: Bearer ${LEETTEST_TOKEN}\n"))
	if !errors.Is(err, config.ErrInvalidMetadata) {
		t.Fatalf("a refused value: err = %v, want ErrInvalidMetadata", err)
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("the error prints the value: %v", err)
	}
	if strings.Contains(err.Error(), "not set") || strings.Contains(err.Error(), "set but empty") {
		t.Errorf("a variable that is set and not empty is called missing: %v", err)
	}
}

// Ground: contract — "$${" writes a literal "${"; any other "$" is kept as written.
func TestMetadata_DoubledDollarWritesALiteralReference(t *testing.T) {
	cfg, err := config.Parse(withApp("  metadata:\n    x-a: p$${NOT_A_VAR}q\n    x-b: a$$b\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.App.Metadata["x-a"]; got != "p${NOT_A_VAR}q" {
		t.Errorf("x-a = %q, want %q", got, "p${NOT_A_VAR}q")
	}
	if got := cfg.App.Metadata["x-b"]; got != "a$$b" {
		t.Errorf("x-b = %q, want %q", got, "a$$b")
	}
}

// The names are the ones the loader reads: a "$${NAME}" is text, and no
// variable of it was ever read, so a caller hiding values must not look for it.
// Ground: contract — SubstitutedEnvNames shares the grammar of the metadata loader.
func TestSubstitutedEnvNames_AreTheOnesTheLoaderReads(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{"plain", nil},
		{"Bearer ${LT_A}", []string{"LT_A"}},
		{"${LT_A}-${LT_B}${LT_A}", []string{"LT_A", "LT_B", "LT_A"}},
		{"p$${LT_NOT}q ${LT_YES}", []string{"LT_YES"}},
		{"$${LT_NOT}", nil},
		{"${1BAD} ${LT-BAD} $", nil},
	} {
		got := config.SubstitutedEnvNames(tc.value)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("SubstitutedEnvNames(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

// Ground: contract — a -bin value is the whole assembled string decoded once
// (spec §2): ${NAME} fills first, and an unset or empty variable stays an error.
func TestMetadata_BinaryValueFromTheEnvironment(t *testing.T) {
	t.Setenv("LEETTEST_TRACE_CONTEXT", "AQ==")

	cfg, err := config.Parse(withApp("  metadata:\n    x-context-bin: '${LEETTEST_TRACE_CONTEXT}'\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["x-context-bin"]; got != "\x01" {
		t.Errorf("x-context-bin = %q, want the byte 01", got)
	}
}

// Ground: boundary — pieces of a -bin value may each be too short for a group;
// only the assembled string is valid Base64, so it must be decoded once, after
// assembly (spec §2).
func TestMetadata_BinaryValueIsAssembledBeforeItIsDecoded(t *testing.T) {
	t.Setenv("TRACE_HEAD", "AP")
	t.Setenv("TRACE_HALF", "+A")

	cfg, err := config.Parse(withApp("  metadata:\n    x-trace-bin: '${TRACE_HEAD}${TRACE_HALF}'\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["x-trace-bin"]; got != "\x00\xff\x80" {
		t.Errorf("x-trace-bin = %q, want the three bytes 00 ff 80", got)
	}
}

// Ground: contract — an unset or empty variable leaves nothing to decode: the
// run would send an empty header, so it stays refused, naming the variable and
// never its value (spec §2).
func TestMetadata_BinaryUnsetOrEmptyVariableIsRefused(t *testing.T) {
	t.Setenv("LEETTEST_EMPTY_CONTEXT", "")

	for _, tc := range []struct{ name, env, says string }{
		{"unset", "${LEETTEST_NOT_SET_ANYWHERE}", "LEETTEST_NOT_SET_ANYWHERE"},
		{"empty", "${LEETTEST_EMPTY_CONTEXT}", "LEETTEST_EMPTY_CONTEXT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp("  metadata:\n    x-context-bin: '" + tc.env + "'\n"))
			if !errors.Is(err, config.ErrInvalidMetadata) {
				t.Fatalf("err = %v, want ErrInvalidMetadata", err)
			}
			if !strings.Contains(err.Error(), tc.says) {
				t.Errorf("error %q does not name the variable", err)
			}
		})
	}
}

// Ground: boundary — canonical Base64 only (spec §3): standard alphabet, padding
// where needed; the empty string is zero bytes and the key stays.
func TestMetadata_BinaryAcceptedValues(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"", ""},
		{"AAAA", "\x00\x00\x00"},
		{"AQ==", "\x01"},
		{"Ag==", "\x02"},
		{"AP+A", "\x00\xff\x80"},
		{"YWJjZA==", "abcd"},
		{"YWJjZGE=", "abcda"},
		{"eA==", "x"},
		// 0xff alone: non-UTF-8 bytes are what a binary header carries.
		{"/w==", "\xff"},
		{"AAECAwQFBgcICQoLDA0ODw==", "\x00\x01\x02\x03\x04\x05\x06\a\b\t\n\v\f\r\x0e\x0f"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			cfg, err := config.Parse(withApp("  metadata:\n    x-trace-bin: \"" + tc.value + "\"\n"))
			if err != nil {
				t.Fatalf("parse %q: %v", tc.value, err)
			}
			got, in := cfg.App.Metadata["x-trace-bin"]
			if !in {
				t.Fatalf("Metadata %v lost the key of an empty value", cfg.App.Metadata)
			}
			if got != tc.want {
				t.Errorf("%q decoded to %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

// Ground: boundary — everything outside canonical Base64 is refused before the
// run with the key named and the value kept out of the message (spec §3): a
// missing or wrong amount of padding, leftover bits, the URL alphabet, spaces,
// CR and LF even inside, and any byte outside A-Za-z0-9+/.
func TestMetadata_BinaryRejectedValues(t *testing.T) {
	const mark = "s3cret-base64-mark"

	// A quote would end the YAML scalar written below, so this one is a single-quoted
	// scalar of its own: a byte of no alphabet, and a printable secret marker.
	const rejectedMark = "'A!B'"

	rejected := []string{
		"AQ",            // no padding where padding is needed
		"AQ===",         // padding beyond one group
		"AR==",          // nonzero leftover bits
		"_w==",          // the URL alphabet
		"A Q=",          // a space inside
		"AP+A ",         // a space at the end
		"AAA\nA",        // LF inside
		"AAA\rA",        // CR inside
		"AP\u007FA",     // DEL: outside printable ASCII and in no alphabet
		"ABCD!",         // '!' is in no alphabet
		"A=A=",          // padding in the middle
		"=AAA",          // padding at the start
		"A===",          // one letter and three pads
		rejectedMark,    // a byte of no alphabet: the placeholder
		"\u00e9",        // a non-ASCII byte
		mark,            // letters that are not a multiple of four
		"AAAAAAAAAAAAA", // fourteen letters: two over a group
	}

	for _, value := range rejected {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			scalar := `"` + value + `"`
			if strings.HasPrefix(value, "'") {
				scalar = value
			}

			_, err := config.Parse(withApp("  metadata:\n    x-trace-bin: " + scalar + "\n"))
			if !errors.Is(err, config.ErrInvalidMetadata) {
				t.Fatalf("%s: err = %v, want ErrInvalidMetadata", scalar, err)
			}
			if !strings.Contains(err.Error(), "x-trace-bin") {
				t.Errorf("error %q does not name the key", err)
			}
			if strings.Contains(err.Error(), mark) || strings.Contains(err.Error(), "A!B") {
				t.Errorf("error %q prints the value", err)
			}
		})
	}
}

// Ground: contract — the suffix is judged after lowercasing (spec §1): a header
// written as X-Trace-Bin is binary and reaches the loader as x-trace-bin.
func TestMetadata_BinaryKeyTakesCanonicalBase64(t *testing.T) {
	cfg, err := config.Parse(withApp("  metadata:\n    X-Trace-Bin: \"AP+A\"\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["x-trace-bin"]; got != "\x00\xff\x80" {
		t.Errorf("x-trace-bin = %q, want the three bytes 00 ff 80", got)
	}
	if _, in := cfg.App.Metadata["X-Trace-Bin"]; in {
		t.Errorf("Metadata %v, want the key lowercased", cfg.App.Metadata)
	}
}

// Ground: contract — an ordinary key keeps the printable-ASCII rule untouched by
// the base64 one (spec §1): x-bin-extra does not end in "-bin", so "AP+A" is text.
func TestMetadata_AKeyWithBinInsideStaysText(t *testing.T) {
	cfg, err := config.Parse(withApp("  metadata:\n    x-bin-extra: AP+A\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := cfg.App.Metadata["x-bin-extra"]; got != "AP+A" {
		t.Errorf("x-bin-extra = %q, want the string as written", got)
	}
}

// Ground: contract — the checks of the name hold for a -bin key as for any other
// (spec §1): grpc- stays reserved, and two spellings of one key are still twice.
func TestMetadata_BinaryKeysKeepTheNameChecks(t *testing.T) {
	for _, tc := range []struct{ name, lines, want string }{
		{"grpc- prefix", "    grpc-custom-bin: AAAA\n", "grpc- is reserved by gRPC"},
		{"twice by case", "    X-Trace-Bin: AAAA\n    x-trace-bin: Ag==\n", `key "x-trace-bin" twice`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(withApp("  metadata:\n" + tc.lines))
			if !errors.Is(err, config.ErrInvalidMetadata) {
				t.Fatalf("err = %v, want ErrInvalidMetadata", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q, want it to say %q", err, tc.want)
			}
		})
	}
}

// Ground: contract — the value of a -bin header may be a secret: an error names
// the key and the reason, never the string that was refused (spec §3, §6).
func TestMetadata_BinaryValueIsNeverPrinted(t *testing.T) {
	const mark = "s3cret-base64-mark"

	_, err := config.Parse(withApp("  metadata:\n    x-trace-bin: " + mark + "\n"))
	if !errors.Is(err, config.ErrInvalidMetadata) {
		t.Fatalf("err = %v, want ErrInvalidMetadata", err)
	}
	if strings.Contains(err.Error(), mark) {
		t.Errorf("the error prints the value: %v", err)
	}
	if !strings.Contains(err.Error(), "x-trace-bin") {
		t.Errorf("the error does not name the key: %v", err)
	}
}

// Ground: contract — left out, the limit is the transport's own.
func TestMaxResponseSize_AbsentIsZero(t *testing.T) {
	cfg, err := config.Parse([]byte(validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.MaxResponseBytes != 0 {
		t.Errorf("max response = %d, want 0", cfg.App.MaxResponseBytes)
	}
}

// Ground: contract — a size that means nothing is refused, not read as the default.
func TestMaxResponseSize_Refused(t *testing.T) {
	for _, raw := range []string{"0", "-1MiB", "16", "abc", "16XB", "1.5MiB", "\"\"", "3GiB"} {
		_, err := config.Parse(withApp("  max_response_size: " + raw + "\n"))
		if !errors.Is(err, config.ErrInvalidMaxResponseSize) {
			t.Errorf("%s: err = %v, want ErrInvalidMaxResponseSize", raw, err)
		}
	}
}
