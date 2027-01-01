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
		"p99 growth onset: not determined (%s)":                                  {"начало ускоренного роста p99: не определено (%s)", "Beginn des p99-Anstiegs: nicht bestimmt (%s)", "p99 加速增长起点：未确定（%s）"},
		"p99 growth onset: (%s, %s] %s, confirmed at %s %s (client observation)": {"начало ускоренного роста p99: (%s, %s] %s, подтверждено при %s %s (наблюдение клиента)", "Beginn des p99-Anstiegs: (%s, %s] %s, bestätigt bei %s %s (Clientbeobachtung)", "p99 加速增长起点：(%s, %s] %s，在 %s %s 确认（客户端观测）"},
		"the search was invalid or interrupted":                                  {"поиск недействителен или прерван", "die Suche war ungültig oder wurde unterbrochen", "搜索无效或已中断"},
		"missing step evidence":                                                  {"нет данных ступени", "Messdaten einer Stufe fehlen", "缺少某个阶段的观测数据"},
		"a step did not complete successfully":                                   {"ступень не завершилась успешно", "eine Stufe wurde nicht erfolgreich abgeschlossen", "有阶段未成功完成"},
		"a step was limited or invalid":                                          {"ступень ограничена или недействительна", "eine Stufe war begrenzt oder ungültig", "有阶段受到限制或无效"},
		"fewer than 10000 successful observations in a step":                     {"меньше 10000 успешных измерений на ступени", "weniger als 10000 erfolgreiche Beobachtungen in einer Stufe", "有阶段的成功观测少于10000次"},
		"a step has no comparable p99 bounds":                                    {"нет сопоставимых границ p99 на ступени", "vergleichbare p99-Grenzen einer Stufe fehlen", "有阶段缺少可比较的p99边界"},
		"measured rates did not rise":                                            {"измеренные скорости не росли", "die gemessenen Raten sind nicht gestiegen", "实测速率没有上升"},
		"p99 growth is uncertain between two steps":                              {"рост p99 между ступенями неоднозначен", "p99-Anstieg zwischen zwei Stufen ist ungewiss", "两阶段之间的p99增长不确定"},
		"no earlier stable step":                                                 {"нет исходной стабильной ступени", "keine vorherige stabile Stufe", "没有先前的稳定阶段"},
		"no confirmed sustained growth":                                          {"нет подтверждённого устойчивого роста", "kein bestätigter anhaltender Anstieg", "未确认持续增长"},
	} {
		if _, exists := reportTranslations[key]; exists {
			panic(fmt.Sprintf("report translation given twice: %s", key))
		}
		reportTranslations[key] = tr
	}
}
