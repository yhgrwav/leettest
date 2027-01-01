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
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// CSVHeader is shared by all the rows of one CSV dataset. Line is the first
// physical line of the header, including any leading empty lines.
type CSVHeader struct {
	Line   int
	Fields []string
}

// ErrDatasetFormat is a format other than jsonl or csv, including an explicit null.
var ErrDatasetFormat = errors.New("dataset_format must be jsonl or csv")

func checkDatasetFormat(format, file *string) error {
	if format == nil {
		return nil
	}
	if *format != "csv" && *format != "jsonl" {
		return ErrDatasetFormat
	}
	if file == nil {
		return errors.New("dataset_format needs a dataset")
	}
	return nil
}

func readCSVRows(raw []byte, written string) ([]DatasetRecord, *CSVHeader, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	var header *CSVHeader
	var records []DatasetRecord
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if pe, ok := errors.AsType[*csv.ParseError](err); ok {
				return nil, nil, fmt.Errorf("%s:%d: invalid CSV record", written, pe.StartLine)
			}
			return nil, nil, fmt.Errorf("%s: invalid CSV", written)
		}
		line, _ := r.FieldPos(0)
		for _, cell := range cells {
			if !utf8.ValidString(cell) {
				return nil, nil, fmt.Errorf("%s:%d: not UTF-8", written, line)
			}
		}
		if header == nil {
			seen := make(map[string]bool, len(cells))
			for _, name := range cells {
				if name == "" || seen[name] {
					return nil, nil, fmt.Errorf("%s:%d: empty or duplicate CSV column", written, line)
				}
				seen[name] = true
			}
			header = &CSVHeader{Line: line, Fields: cells}
			continue
		}
		// The header can be much larger than one data row. Store it once, not as
		// a JSON object key in every row. JSONL records retain their original bytes.
		row, err := json.Marshal(cells)
		if err != nil {
			return nil, nil, fmt.Errorf("%s:%d: invalid CSV record", written, line)
		}
		records = append(records, DatasetRecord{Line: line, JSON: row})
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("%s: %w", written, ErrEmptyDataset)
	}
	return records, header, nil
}
