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
	"fmt"
	"io"
	"slices"

	"github.com/yhgrwav/leettest/internal/ghzimport"
)

func runImportGHZ(args []string, stdout, stderr io.Writer) error {
	if slices.Equal(args, []string{"-h"}) || slices.Equal(args, []string{"--help"}) {
		_, err := io.WriteString(stdout, ghzimport.Usage)
		return err
	}
	out, err := ghzimport.Convert(args)
	if err != nil {
		return err
	}
	if _, writeErr := fmt.Fprintln(stderr, ghzimport.Warning); writeErr != nil {
		return writeErr
	}
	_, err = stdout.Write(out)
	return err
}
