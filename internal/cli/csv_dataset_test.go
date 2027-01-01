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
	"os"
	"path/filepath"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"
)

// Ground: contract — the binary protobuf decoded independently must retain every integer bit and string digit.
func TestCSVDatasetWire(t *testing.T) {
	dir := t.TempDir()
	cfgfile := filepath.Join(dir, "leettest.yaml")
	for name, data := range map[string]string{
		"leettest.yaml": "app:\n  target: {ip: localhost, port: 50051}\nload:\n  calls:\n    - method: " + datasetMethod + "\n      rps: 1\n      duration: 1s\n      dataset: rows\n      dataset_format: csv\n",
		"rows":          "big,name\n9007199254740993,001\n-9223372036854775808,\"x,\ny\"\n9223372036854775807,\"q\"\"r\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.LoadFile(cfgfile)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = AttachData(t.Context(), recResolver(t), cfg, calls)
	if err != nil {
		t.Fatal(err)
	}
	desc := recMessage(t)
	if len(calls[0].Payloads) != 3 {
		t.Fatalf("payload count %d", len(calls[0].Payloads))
	}
	for i, want := range []int64{9007199254740993, -9223372036854775808, 9223372036854775807} {
		msg := dynamicpb.NewMessage(desc)
		if err := proto.Unmarshal(calls[0].Payloads[i], msg); err != nil {
			t.Fatal(err)
		}
		if got := msg.Get(desc.Fields().ByName("big")).Int(); got != want {
			t.Errorf("row %d: integer %d != %d", i, got, want)
		}
		if got := msg.Get(desc.Fields().ByName("name")).String(); got != []string{"001", "x,\ny", "q\"r"}[i] {
			t.Errorf("row %d: string %q", i, got)
		}
	}
}
