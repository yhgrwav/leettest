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

package measure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/yhgrwav/leettest/test/stand"
)

// Ground: contract — compare policies with the stand's own arrival counter on an idle host.
func TestExpectedStatusesStand(t *testing.T) {
	if os.Getenv("LEETTEST_EXPECTED_STATUS_STAND") != "1" {
		t.Skip("requires an exclusive local stand")
	}
	bin := filepath.Join(t.TempDir(), "leettest")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-o", bin, "../../cmd/leettest").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	for _, tc := range []struct {
		name, policy string
		unexpected   int
	}{{"absent", "", -1}, {"both", "[OK, NOT_FOUND]", 0}, {"refusal only", "[NOT_FOUND]", 200}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			var lc net.ListenConfig
			ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			st := stand.StartOn(ln, stand.FailEvery(3, codes.NotFound, 0))
			t.Cleanup(st.Stop)
			_, port, err := net.SplitHostPort(st.Target())
			if err != nil {
				t.Fatal(err)
			}
			data := fmt.Sprintf("app:\n  target: {ip: 127.0.0.1, port: %s}\n  tls: false\nload:\n  calls:\n    - method: grpc.health.v1.Health/Check\n      duration: 3s\n      rps: 100\n", port)
			if tc.policy != "" {
				data += "      expected_statuses: " + tc.policy + "\n"
			}
			path := filepath.Join(t.TempDir(), "call.yaml")
			if err = os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, bin, "-c", path, "-output", "json")
			var log bytes.Buffer
			cmd.Stderr = &log
			out, err := cmd.Output()
			var exit *exec.ExitError
			if err != nil && (!errors.As(err, &exit) || (exit.ExitCode() != 2 && exit.ExitCode() != 3)) {
				t.Fatalf("run: %v: %s", err, log.String())
			}
			var r struct {
				Sent, Failed int
				Methods      []struct {
					Unexpected *int
					Expected   []struct {
						Code  string
						Count int
					} `json:"expected_statuses"`
				}
			}
			if err := json.Unmarshal(out, &r); err != nil {
				t.Fatal(err)
			}
			if n := len(st.Arrivals()); n != 300 || r.Sent != n || r.Failed != 100 || len(r.Methods) != 1 {
				t.Fatalf("stand arrivals %d, measured %d, failed %d, rows %d", n, r.Sent, r.Failed, len(r.Methods))
			}
			m := r.Methods[0]
			if tc.unexpected < 0 {
				if m.Unexpected != nil || m.Expected != nil {
					t.Fatal("unconfigured row acquired status results")
				}
				return
			}
			if m.Unexpected == nil || *m.Unexpected != tc.unexpected || len(m.Expected) != 1 || m.Expected[0].Code != "NOT_FOUND" || m.Expected[0].Count != 100 {
				t.Fatalf("measured expectations: %+v", m)
			}
		})
	}
}
