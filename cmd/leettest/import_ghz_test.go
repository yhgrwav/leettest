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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

func importResult(args ...string) (output, diagnostic string, status int) {
	var out, diagnostics bytes.Buffer
	err := run(context.Background(), nil, nil, append([]string{"import-ghz"}, args...), &out, &diagnostics)
	if err != nil {
		printError(&diagnostics, err)
	}
	return out.String(), diagnostics.String(), exitCode(err)
}

func canonicalTempDir(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func ghzArgs(extra ...string) []string {
	return append([]string{"--", "ghz", "--call", "test.Wallet/Get", "-r", "10", "-z=5s", "localhost:50051"}, extra...)
}

// Ground: contract - offline conversion must preserve the proposed rate, duration,
// timeout, TLS and static body through the existing config parser.
func TestImportGHZArgv(t *testing.T) {
	out, diag, code := importResult("--", "ghz", "--call=test.Wallet.Get", "-r=13", "-z", "3s",
		"--insecure", "--authority", "test.local", "-t", "4s", "-d",
		`{"name":"yes: # not YAML","id":9007199254740993,"ids":[18446744073709551615,null,true,{"x":"true"}],"n":1.25}`,
		"[::1]:50051")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, diag)
	}
	cfg, err := config.Parse([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Load.Calls[0]
	if cfg.App.Target.IP != "::1" || cfg.App.Target.Port != 50051 || cfg.App.UseTLS ||
		cfg.App.Authority != "test.local" || c.Method != "test.Wallet/Get" || c.RPS != 13 ||
		c.Duration != 3*time.Second || c.Timeout != 4*time.Second {
		t.Fatalf("wrong plan: %+v %+v", cfg.App, c)
	}
	body, err := json.Marshal(c.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "9007199254740993") || !strings.Contains(string(body), "18446744073709551615") ||
		!strings.Contains(string(body), `"name":"yes: # not YAML"`) || !strings.Contains(string(body), `"x":"true"`) {
		t.Fatalf("body changed: %s", body)
	}
	if !strings.Contains(diag, "scheduling") || !strings.Contains(diag, "stop") {
		t.Fatal("missing semantic caveat")
	}
}

// Ground: contract - explicitly named JSON only; paths resolve relative to the
// invocation cwd, not the config file. The referenced files need not exist.
func TestImportGHZFile(t *testing.T) {
	p := filepath.Join(canonicalTempDir(t), "sample.json")
	if err := os.WriteFile(p, []byte(`{"host":"127.0.0.1:42","call":"test.Wallet/Get","rps":12,"duration":"1s","proto":"never-present/msg.proto","import-paths":["inc1","inc2","inc1"],"cacert":"nonexistent-ca","cert":"nonexistent-cert","key":"nonexistent-key","cname":"server.test","duration-stop":"wait","data":{"x":"01"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, diag, code := importResult("--config", p)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, diag)
	}
	cfg, err := config.Parse([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(cwd, "never-present"), cwd, filepath.Join(cwd, "inc1"), filepath.Join(cwd, "inc2")}
	if cfg.App.Proto == nil || !reflect.DeepEqual(cfg.App.Proto.ImportPaths, want) ||
		!reflect.DeepEqual(cfg.App.Proto.Files, []string{filepath.Join(cwd, "never-present", "msg.proto")}) ||
		!cfg.App.UseTLS || cfg.App.CA != filepath.Join(cwd, "nonexistent-ca") ||
		cfg.App.Cert != filepath.Join(cwd, "nonexistent-cert") || cfg.App.Key != filepath.Join(cwd, "nonexistent-key") ||
		cfg.App.ServerName != "server.test" || cfg.App.Authority != "server.test" ||
		cfg.Load.Calls[0].Timeout != 20*time.Second {
		t.Fatalf("wrong config: %+v %+v", cfg.App, cfg.Load)
	}
}

// Ground: boundary - unsupported settings must never produce a partial plan
// or copy arbitrary secrets into the diagnostic.
func TestImportGHZReject(t *testing.T) {
	const secret = "fake_test_secret_917254"
	cases := []struct {
		label string
		args  []string
	}{
		{"unknown", ghzArgs("--"+secret, secret)},
		{"call", ghzArgs("--call", secret)},
		{"total", ghzArgs("-n", "200")},
		{"concurrency", ghzArgs("-c", "50")},
		{"metadata", ghzArgs("-m", secret)},
		{"skipTLS", ghzArgs("--skipTLS")},
		{"data-file", ghzArgs("-D", secret)},
		{"stream-interval", ghzArgs("--stream-interval", "1s")},
		{"duration-stop", ghzArgs("--duration-stop", "ignore")},
		{"timeout", ghzArgs("-t", "0")},
		{"authority", ghzArgs("--authority", "server.test")},
		{"proto", ghzArgs("--proto", "p.proto", "--protoset", "p.pb")},
		{"cacert", ghzArgs("--insecure", "--cacert", secret)},
		{"data", ghzArgs("-d", `{"a":{"secret":1,"secret":2}}`)},
		{"data", ghzArgs("-d", `{"a":"{{.Secret}}"}`)},
		{"data", ghzArgs("-d", `{"{{.Secret}}":1}`)},
		{"data", ghzArgs("-d", "[{}]")},
		{"data", ghzArgs("-d", `{"x":1e999999999}`)},
		{"data", ghzArgs("-d", `{"x":1.234567890123456789}`)},
		{"data", ghzArgs("-d", `{"x":`+strings.Repeat("[", 65)+"0"+strings.Repeat("]", 65)+"}")},
		{"rps", []string{"--", "--call", "test.Wallet/Get", "--duration", "5s", "localhost:50051"}},
		{"rps", []string{"--", "--call", "test.Wallet/Get", "-r", "1.5", "-z", "5s", "localhost:50051"}},
		{"rps", []string{"--", "--call", "test.Wallet/Get", "-r", "010", "-z", "5s", "localhost:50051"}},
		{"duration", []string{"--", "--call", "test.Wallet/Get", "-r", "4", "-z", "0s", "localhost:50051"}},
		{"host", ghzArgs(secret)},
		{"input", ghzArgs(strings.Repeat("x", 1<<20))},
		{"input", ghzArgs(string([]byte{0xff}))},
		{"config", []string{"--config", t.TempDir()}},
		{"config", []string{"--config", "https://" + secret + "/file.json"}},
		{"config", []string{"--config", `\\server\share\secret.json`}},
		{"config", []string{"--config", `\\.\pipe\secret`}},
		{"TOML", []string{"--config", "missing.toml"}},
		{"config", []string{"--config", "missing.json", "--", "ghz"}},
		{"config", []string{"--config", "-"}},
	}
	for i, tc := range cases {
		out, diag, code := importResult(tc.args...)
		if code != 1 || out != "" || !strings.Contains(diag, tc.label) || strings.Contains(diag, secret) {
			t.Errorf("case %d: exit %d, stdout length %d, wanted diagnostic %s; got %q", i, code, len(out), tc.label, diag)
		}
	}
}

// Ground: boundary - reject duplicate keys at any depth, invalid JSON,
// unknown settings and >1 MiB source files.
func TestImportGHZJSONReject(t *testing.T) {
	base := `{"host":"127.0.0.1:42","call":"test.Wallet/Get","rps":12,"duration":"1s"`
	const secret = "fake_test_secret_917254"
	cases := []struct{ label, raw string }{
		{"rps", base + `,"rps":9}`},
		{"unknown", base + `,"` + secret + `":"` + secret + `"}`},
		{"data", base + `,"data":{"x":{"a":1,"a":2}}}`},
		{"metadata", base + `,"metadata":{"x":"` + secret + `"}}`},
		{"rps", `{"host":"127.0.0.1:42","call":"test.Wallet/Get","rps":"12","duration":"1s"}`},
		{"config", base + "} {}"},
		{"config", strings.Repeat("x", 1<<20+1)},
	}
	for i, tc := range cases {
		p := filepath.Join(canonicalTempDir(t), "test.json")
		if err := os.WriteFile(p, []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		out, diag, code := importResult("--config", p)
		if code != 1 || out != "" || !strings.Contains(diag, tc.label) || strings.Contains(diag, secret) || strings.Contains(diag, p) {
			t.Errorf("case %d: exit %d, stdout length %d, diagnostic %q; wanted %s", i, code, len(out), diag, tc.label)
		}
	}
}

// Ground: contract - help is not a request, and failure status is ordinary 1.
func TestImportGHZHelp(t *testing.T) {
	out, diag, code := importResult("-h")
	if code != 0 || !strings.Contains(out+diag, "import-ghz") {
		t.Fatalf("help: exit %d, output %q, diagnostic %q", code, out, diag)
	}
}
