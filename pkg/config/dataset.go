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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// DatasetRecord holds the original JSONL line or, for CSV, its array of string cells.
// Line is the first physical line of the record, from 1, blank lines counted.
type DatasetRecord struct {
	Line int
	JSON json.RawMessage
}

var (
	// ErrReadDataset is a dataset file that could not be read.
	ErrReadDataset = errors.New("cannot read the dataset")
	// ErrEmptyDataset is a dataset file with no request in it.
	ErrEmptyDataset = errors.New("no requests")
)

// readError marks a file system error as ErrReadDataset and leaves its text.
type readError struct{ err error }

func (e *readError) Error() string   { return e.err.Error() }
func (e *readError) Unwrap() []error { return []error{ErrReadDataset, e.err} }

// readDatasets reads the file of every call and every step that names one, from
// dir when its path is relative. A dataset's error names the call or the step and the path as the config
// wrote it, never the joined one and never the content of a line: it may be a
// secret.
func (m *MasterConfig) readDatasets(dir string) error {
	var errs []error

	for i := range m.Load.Calls {
		call := &m.Load.Calls[i]
		if call.RawDataset != nil {
			records, header, sum, err := readDataset(datasetPath(dir, call.Dataset), call.Dataset, call.DatasetFormat)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: dataset %w", call.where(i), err))
			} else {
				call.CSVHeader = header
				call.Records = records
				call.DatasetSHA256 = sum
				if err := checkWeightCount(call.DatasetWeights, len(call.Records)); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", call.where(i), err))
				}
			}
		}

		for k := range call.Steps {
			errs = append(errs, call.readStepDataset(dir, i, k)...)
		}
	}

	return errors.Join(errs...)
}

func datasetPath(dir, written string) string {
	if filepath.IsAbs(written) {
		return written
	}

	return filepath.Join(dir, written)
}

// readStepDataset reads the file of step k of call i, named by the step's path.
// The records of a file are not templated, so braces in one, in a step of a
// templated call that left templates out, are refused: the user may think they
// work. templates: false on the step says they are text.
func (c *Call) readStepDataset(dir string, i, k int) []error {
	step := &c.Steps[k]
	if step.RawDataset == nil {
		return nil
	}

	at := fmt.Sprintf("load.calls[%d].steps[%d]", i, k)

	records, header, sum, err := readDataset(datasetPath(dir, step.Dataset), step.Dataset, step.DatasetFormat)
	if err != nil {
		return []error{fmt.Errorf("%s: dataset %w", at, err)}
	}

	if c.TemplatesOn() && step.Templates == nil {
		for _, r := range records {
			if bytes.Contains(r.JSON, []byte("{{")) {
				return []error{fmt.Errorf("%w: %s.dataset: %s:%d: the record has {{ and the call has templates: true; "+
					"the records of a file are not templated; set templates: false on the step to send the braces as text",
					ErrScenario, at, step.Dataset, r.Line)}
			}
		}
	}

	step.CSVHeader = header
	if err := checkWeightCount(step.DatasetWeights, len(records)); err != nil {
		return []error{fmt.Errorf("%s: %w", at, err)}
	}
	step.Records = records
	step.DatasetSHA256 = sum

	return nil
}

// readDataset reads the whole file at once, so that a line has no length limit,
// and parses CSV only when explicitly selected. For JSON Lines, a BOM and a carriage
// return at the end of a line are not part of a record; a line of blanks is
// skipped; every other line must be JSON, which is all that is checked here —
// its fit to the method's message needs the schema. The records stay bytes: no
// number passes through a float64. written is the path as the config has it.
// sum is the sha256 of the file as it is on disk, a byte order mark included,
// in hex: what sha256sum prints.
func readDataset(path, written string, format *string) (records []DatasetRecord, header *CSVHeader, sum string, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			// Its text carries the joined path, which the user did not write.
			err = pathErr.Err
		}

		return nil, nil, "", &readError{fmt.Errorf("%s: %w", written, err)}
	}

	digest := sha256.Sum256(raw)
	sum = hex.EncodeToString(digest[:])
	raw, err = UTF8Text(raw, written)
	if err != nil {
		return nil, nil, "", err
	}

	if format != nil && *format == "csv" {
		records, header, err = readCSVRows(raw, written)
		if err != nil {
			return nil, nil, "", err
		}
		return records, header, sum, nil
	}
	for n, line := range bytes.Split(raw, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(bytes.Trim(line, " \t\r")) == 0 {
			continue
		}
		if !json.Valid(line) {
			return nil, nil, "", fmt.Errorf("%s:%d: not JSON", written, n+1)
		}

		records = append(records, DatasetRecord{Line: n + 1, JSON: line[:len(line):len(line)]})
	}

	if len(records) == 0 {
		return nil, nil, "", fmt.Errorf("%s: %w", written, ErrEmptyDataset)
	}

	return records, nil, sum, nil
}
