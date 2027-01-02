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
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// Ground: contract — line locations and file identity survive CSV quoting, BOM and blank lines.
func TestCSVDatasetLinesAndHash(t *testing.T) {
	input := "\xef\xbb\xbfid,note\r\n1,\"a,\r\nb\"\r\n\r\n2,\"a\"\"b\"\r\n"
	cfg, err := loadDataset(t, t.TempDir(), "      dataset: rows.data\n      dataset_format: csv\n", map[string]string{"rows.data": input})
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Load.Calls[0]
	if len(c.Records) != 2 || c.Records[0].Line != 2 || c.Records[1].Line != 5 || c.DatasetSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(input))) {
		t.Fatalf("rows/hash: %v %s", c.Records, c.DatasetSHA256)
	}
	for _, format := range []string{"", "      dataset_format: jsonl\n"} {
		cfg, err = loadDataset(t, t.TempDir(), "      dataset: rows.csv\n"+format, map[string]string{"rows.csv": "{\"id\":1}"})
		if err != nil || string(cfg.Load.Calls[0].Records[0].JSON) != "{\"id\":1}" {
			t.Fatalf("JSONL compatibility: %v", err)
		}
	}
}

// Ground: boundary — no CSV value or header, including malformed text, may enter a diagnostic.
func TestCSVDatasetBadRow(t *testing.T) {
	for _, tc := range []struct{ input, location string }{
		{"\nsecret,secret\n1,2\n", "rows:2:"}, {"\nsecret,\n1,2\n", "rows:2:"},
		{"a,b\n\"one\nline\",2\n\nsecret\n", "rows:5:"}, {"a,b\nsecret,\"two\nunfinished", "rows:2:"},
		{"a,b\nok,ok\nsecret,\xff\n", "rows:3:"}, {"a,b\n", "no requests"}, {"", "no requests"},
	} {
		_, err := loadDataset(t, t.TempDir(), "      dataset: rows\n      dataset_format: csv\n", map[string]string{"rows": tc.input})
		if err == nil || !strings.Contains(err.Error(), tc.location) || strings.Contains(err.Error(), "secret") {
			t.Errorf("want location %q without content: %v", tc.location, err)
		}
	}
}

// Ground: contract — format changes parsing only on the owner of the file, and never without a dataset.
func TestCSVDatasetFormatValidation(t *testing.T) {
	for _, fields := range []string{"      dataset_format: csv\n", "      dataset_format: jsonl\n", "      dataset: rows\n      dataset_format: xml\n", "      dataset: rows\n      dataset_format:\n"} {
		_, err := loadDataset(t, t.TempDir(), fields, map[string]string{"rows": "{}"})
		if err == nil || !strings.Contains(err.Error(), "dataset_format") {
			t.Errorf("format on %q: %v", fields, err)
		}
	}
}

// Ground: boundary — long column names are retained only in the shared header, not repeated in each saved row.
func TestCSVDatasetSharedHeader(t *testing.T) {
	name := strings.Repeat("x", 16384)
	cfg, err := loadDataset(t, t.TempDir(), "      dataset: rows\n      dataset_format: csv\n", map[string]string{"rows": name + "\n" + strings.Repeat("v\n", 128)})
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Load.Calls[0]
	if c.CSVHeader == nil || len(c.CSVHeader.Fields) != 1 || c.CSVHeader.Fields[0] != name || len(c.Records) != 128 {
		t.Fatal("missing header or rows")
	}
	for _, record := range c.Records {
		if len(record.JSON) > 10 {
			t.Fatal("header repeated in record")
		}
	}
}
