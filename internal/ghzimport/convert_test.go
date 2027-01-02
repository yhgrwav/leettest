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
	"os"
	"path/filepath"
	"slices"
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

// Ground: contract - ghz trims schema/TLS path values before resolving them;
// it does not accept a file with a different proto extension.
func TestConvertGHZPathSemantics(t *testing.T) {
	base := []string{"--", "--call", "test.Service/Query", "-r", "1", "-z", "10s", "127.0.0.1:50051"}
	for _, bad := range []string{"bad.txt", "bad.PROTO", "test.proto.txt"} {
		if out, err := Convert(append(append([]string{}, base...), "--proto", bad)); len(out) != 0 || err == nil || !strings.Contains(err.Error(), "proto") {
			t.Errorf("invalid proto extension passed: %d bytes, %v", len(out), err)
		}
	}
	out, err := Convert(append(append([]string{}, base...), "--proto", " folder/my file.proto ", "--cacert", " cert file.pem ", "--cert", " client.pem ", "--key", " client.key ", "-i", " inc one,inc two "))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Proto.Files[0] != filepath.Join(wd, "folder", "my file.proto") ||
		cfg.App.CA != filepath.Join(wd, "cert file.pem") ||
		cfg.App.Cert != filepath.Join(wd, "client.pem") ||
		cfg.App.Key != filepath.Join(wd, "client.key") ||
		!slices.Equal(cfg.App.Proto.ImportPaths, []string{filepath.Join(wd, "folder"), wd, filepath.Join(wd, "inc one"), filepath.Join(wd, "inc two")}) {
		t.Fatalf("path semantics changed: %+v", cfg.App)
	}
}

// Ground: boundary - compact syntactic inputs can still expand into thousands
// of YAML AST nodes or absolute path resolutions; refuse before encoding.
func TestConvertStructuralBudget(t *testing.T) {
	base := []string{"--", "--call", "test.Service/Query", "-r", "1", "-z", "10s", "127.0.0.1:50051"}
	cases := [][]string{
		{"-d", `{"values":[` + strings.Repeat("0,", 5000) + "0]}"},
		{"--proto", "p.proto", "-i", strings.Repeat("same,", 5000) + "same"},
	}
	for i, extra := range cases {
		out, err := Convert(append(append([]string{}, base...), extra...))
		if len(out) != 0 || err == nil || !strings.Contains(err.Error(), "budget") {
			t.Errorf("case %d: wanted bounded input rejection; got %d bytes %v", i, len(out), err)
		}
	}
}

// Ground: contract - only the explicitly selected regular local file may be
// opened. A symlink in the input path must not be followed.
func TestConvertSourceSymlinks(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	actual := filepath.Join(tmp, "actual")
	if err = os.Mkdir(actual, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(actual, "input.json")
	if err = os.WriteFile(path, []byte(`{"host":"127.0.0.1:50051","call":"test.Service/Query","rps":1,"duration":"1s"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Convert([]string{"--config", path}); err != nil {
		t.Fatalf("regular input rejected: %v", err)
	}
	link := filepath.Join(tmp, "linked")
	if err = os.Symlink(actual, link); err != nil {
		t.Skipf("symlinks unavailable on this machine: %v", err)
	}
	for _, path := range []string{filepath.Join(link, "input.json"), filepath.Join(tmp, "linked.json")} {
		if filepath.Base(path) == "linked.json" {
			if err = os.Symlink(filepath.Join(actual, "input.json"), path); err != nil {
				t.Fatal(err)
			}
		}
		out, err := Convert([]string{"--config", path})
		if len(out) != 0 || err == nil || !strings.Contains(err.Error(), "config") || strings.Contains(err.Error(), tmp) {
			t.Errorf("symlink accepted or diagnostic leaked path: %d bytes %v", len(out), err)
		}
	}
}

// Ground: boundary - path expansion work is capped even when all written
// paths collapse to one duplicate after absolute resolution.
func TestExpandedPathBudget(t *testing.T) {
	items := make([]any, 1024)
	for i := range items {
		items[i] = strings.Repeat("x", 4096)
	}
	v := map[string]any{"proto": "p.proto", "import-paths": items}
	var a app
	if err := readSchema(&a, v); err == nil || !strings.Contains(err.Error(), "expanded path budget") {
		t.Fatalf("expanded path budget not enforced: %v", err)
	}
}

// Ground: contract - do not silently clean away a component preceding "..";
// a symlink ancestor could make the path denote a different file.
func TestConvertSourceParentComponent(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmp, "input.json")
	if err = os.WriteFile(path, []byte(`{"host":"127.0.0.1:50051","call":"test.Service/Query","rps":1,"duration":"1s"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	written := tmp + string(filepath.Separator) + "not-present" + string(filepath.Separator) + ".." + string(filepath.Separator) + "input.json"
	out, err := Convert([]string{"--config", written})
	if len(out) != 0 || err == nil || !strings.Contains(err.Error(), "parent path component") {
		t.Fatalf("ambiguous path accepted: %d bytes %v", len(out), err)
	}
}
