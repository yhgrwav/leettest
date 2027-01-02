// Copyright 2027 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ghzimport

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract - numbers compare as decimal values without materializing
// powers of ten or comparing rounded binary floating-point values.
func TestNumberKey(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{"1e3", "1000", true}, {"0.0100", "1e-2", true}, {"-1.0", "-1", true},
		{"9007199254740993", "9007199254740992", false}, {"1.00000000000001", "1", false},
		{"1e9999999999999", "0", false}, {"-0.00", "0e0", true},
	}
	for _, tc := range tests {
		if got := sameJSON(json.Number(tc.a), json.Number(tc.b)); got != tc.same {
			t.Errorf("%s versus %s: got %t, want %t", tc.a, tc.b, got, tc.same)
		}
	}
}

// Ground: contract - nested values, template-free static bodies and exact
// numeric conversion survive the normal config parser; no schema access.
func TestConvertProtoset(t *testing.T) {
	out, err := Convert([]string{"--", "--call", "test.Service/Query", "-r", "1", "-z", "10s",
		"--duration-stop", "wait", "--load-schedule", "const", "--no-insecure", "--protoset", "never-there.pb",
		"127.0.0.1:50051", "-d", `{"value":{"x":[],"y":{},"z":null},"string":"\\n","number":0.012500,"utf":"\uD83D\uDE80","max":18446744073709551615}`})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs("never-there.pb")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.App.UseTLS || cfg.App.RawProtoset == nil || *cfg.App.RawProtoset != want {
		t.Fatal("protoset or TLS changed")
	}
}

// Ground: boundary - Unicode escapes cannot silently substitute a character;
// arbitrary names cannot become diagnostic labels.
func TestConvertRejectUnsafe(t *testing.T) {
	base := []string{"--", "--call", "test.Service/Query", "-r", "1", "-z", "10s", "127.0.0.1:50051"}
	for _, tc := range []struct {
		args  []string
		label string
	}{
		{[]string{"-d", `{"x":"\uD800"}`}, "data"},
		{[]string{"-d", `{"x":"\uDC00"}`}, "data"},
		{[]string{"--proto", `\\server\share\secret.proto`}, "proto"},
		{[]string{"--proto", "https://secret.test/file"}, "proto"},
		{[]string{"--key", "key.pem"}, "cert/key"},
		{[]string{"--duration-stop", "close"}, "duration-stop"},
		{[]string{"--no-skipTLS"}, "skipTLS"},
		{[]string{"--load-schedule", "step"}, "load-schedule"},
		{[]string{"--concurrency-schedule", "line"}, "concurrency-schedule"},
		{[]string{"--insecure", "--insecure"}, "insecure"},
	} {
		got, err := Convert(append(append([]string{}, base...), tc.args...))
		if len(got) != 0 || err == nil || !strings.Contains(err.Error(), tc.label) {
			t.Errorf("wanted %s, got %d bytes, %v", tc.label, len(got), err)
		}
	}
}
