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
	"fmt"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
)

// Ground: contract - parsing and descriptor preflight must refuse unusable reply checks before sending.
func TestExpectPreflight(t *testing.T) {
	const base = "app:\n  target: {ip: localhost, port: 50051}\nload:\n  calls:\n    - method: " + extractSource + "\n      rps: 1\n      duration: 1s\n"
	for _, tc := range []struct{ rule, bad string }{
		{"{walletId: '', balance.amount: 9007199254740993, ok: true, mode: MODE_FAST}", ""},
		{"{mode: 1, raw: {not_empty: true}, tags: {not_empty: true}, attrs: {not_empty: true}}", ""},
		{"{wallet_id: {regex: '^ok'}, seq_no: 4294967295, limit: 18446744073709551615, ratio: 1.5}", ""},
		{"{missing: 0}", "missing"}, {"{balance.unknown: 0}", "balance.unknown"},
		{"{attrs.a: x}", "attrs.a"}, {"{entries.amount: 7}", "entries.amount"}, {"{ok.x: 1}", "ok.x"},
		{"{balance: 0}", "balance"}, {"{tags: hi}", "tags"}, {"{ok: {not_empty: true}}", "ok"},
		{"{wallet_id: {regex: '[private-value'}}", "wallet_id"}, {"{ok: {regex: '^true'}}", "ok"},
		{"{wallet_id: {not_empty: true, regex: private-value}}", "wallet_id"}, {"{wallet_id: {present: true}}", "wallet_id"},
		{"{wallet_id: {not_empty: false}}", "wallet_id"}, {"{wallet_id: {not_empty: 'true'}}", "wallet_id"},
		{"{mode: '1'}", "mode"}, {"{mode: mode_fast}", "mode"}, {"{mode: 9}", "mode"}, {"{mode: 1.0}", "mode"},
		{"{ok: 'true'}", "ok"}, {"{seq_no: -1}", "seq_no"}, {"{seq_no: '1'}", "seq_no"},
		{"{seq_no: 4294967296}", "seq_no"}, {"{delta: 2147483648}", "delta"}, {"{limit: true}", "limit"},
		{"{balance.amount: 9223372036854775808}", "balance.amount"}, {"{wallet_id: null}", "wallet_id"},
		{"{wallet_id: true}", "wallet_id"}, {"{}", "expect"}, {"null", "expect"}, {"[]", "expect"},
	} {
		for _, step := range []bool{false, true} {
			t.Run(fmt.Sprintf("%t/%s", step, tc.rule), func(t *testing.T) {
				raw, prefix := base+"      expect: "+tc.rule+"\n", "load.calls[0].expect"
				if step {
					raw = base + "      scenario: chain\n      steps:\n        - method: " + extractMiddle + "\n          expect: " + tc.rule + "\n"
					prefix = "load.calls[0].steps[0].expect"
				}
				cfg, err := config.Parse([]byte(raw))
				if err == nil {
					err = attachExtract(t, cfg, newExtractResolver(t, nil))
				}
				if tc.bad == "" {
					if err != nil {
						t.Fatalf("valid check refused: %v", err)
					}
					return
				}
				if tc.bad != "expect" {
					prefix += "." + tc.bad
				}
				if err == nil || !strings.Contains(err.Error(), prefix) || strings.Contains(err.Error(), "private-value") {
					t.Fatalf("error = %v; want %s without the operand", err, prefix)
				}
			})
		}
	}
	// A plain call or step with an assertion cannot run unchecked if no schema is available.
	for _, step := range []bool{false, true} {
		raw, method := base+"      expect: {ok: true}\n", extractSource
		if step {
			raw = base + "      scenario: chain\n      steps:\n        - method: " + extractMiddle + "\n          expect: {ok: true}\n"
			method = extractMiddle
		}
		cfg, err := config.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err = attachExtract(t, cfg, newExtractResolver(t, map[string]error{method: descriptor.ErrReflectionUnsupported})); err == nil || !strings.Contains(err.Error(), "expect") {
			t.Fatalf("schema unavailable: %v", err)
		}
	}
}
