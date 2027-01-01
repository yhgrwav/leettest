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

import "fmt"

func init() {
	for key, tr := range map[string]translations{
		"\nslowest observed calls (client-side, completed only; up to 10 per row):\n":         {"\nсамые медленные наблюдавшиеся вызовы (со стороны клиента, только завершённые; до 10 на строку):\n", "\nlangsamste beobachtete Aufrufe (clientseitig, nur abgeschlossen; bis zu 10 pro Zeile):\n", "\n观测到的最慢调用（客户端观测，仅限已完成；每行最多 10 个）：\n"},
		"\nslowest observed calls, run %d (client-side, completed only; up to 10 per row):\n": {"\nсамые медленные наблюдавшиеся вызовы, прогон %d (со стороны клиента, только завершённые; до 10 на строку):\n", "\nlangsamste beobachtete Aufrufe, Lauf %d (clientseitig, nur abgeschlossen; bis zu 10 pro Zeile):\n", "\n观测到的最慢调用，第 %d 次运行（客户端观测，仅限已完成；每行最多 10 个）：\n"},
		"no qualifying calls": {"нет подходящих вызовов", "keine passenden Aufrufe", "没有符合条件的调用"},
		"success":             {"успех", "Erfolg", "成功"},
	} {
		if _, exists := reportTranslations[key]; exists {
			panic(fmt.Sprintf("report translation given twice: %s", key))
		}
		reportTranslations[key] = tr
	}
}
