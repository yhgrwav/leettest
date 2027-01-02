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

var recoveryWords = map[string]string{
	"confirmed":                     "recovery confirmed",
	"not_confirmed":                 "recovery not confirmed",
	"insufficient_data":             "insufficient recovery evidence",
	"first_two_within":              "the first two windows are already within tolerance; slowdown was not observed in them, instant recovery is not established",
	"confirmed_within_tolerance":    "two consecutive post-spike windows are proven within tolerance",
	"no_confirmed_pair":             "no confirmed consecutive pair within tolerance",
	"invalid_run":                   "run invalid or failed before recovery evidence was final",
	"generator_limited":             "generator limit prevents a recovery observation",
	"clock_unreliable":              "clock precision for recovery is unreliable",
	"baseline_incomplete":           "recovery baseline windows incomplete",
	"baseline_invalid":              "recovery baseline window invalid",
	"baseline_insufficient_samples": "too few samples in a recovery baseline window",
	"spike_incomplete":              "spike not observed in full",
	"too_few_post_windows":          "fewer than two full post-spike windows",
	"post_incomplete":               "post-spike recovery window incomplete",
	"post_invalid":                  "post-spike recovery window invalid",
	"post_insufficient_samples":     "too few samples in a post-spike window",
	"threshold_uncertain":           "intervals do not resolve the recovery tolerance",
	"baseline":                      "recovery baseline",
	"post":                          "after spike",
	"eligible":                      "eligible recovery window",
	"incomplete":                    "incomplete recovery window",
	"invalid":                       "invalid recovery window",
	"insufficient_samples":          "insufficient recovery samples",
	"within":                        "proven within recovery tolerance",
	"above":                         "proven above recovery tolerance",
	"uncertain":                     "recovery relation uncertain",
}

func init() {
	for key, tr := range map[string]translations{
		"\nrecovery after load spike (client observation):\n":                                              {"\nвосстановление после всплеска (наблюдение клиента):\n", "\nErholung nach Lastspitze (Clientbeobachtung):\n", "\n负载峰值后的恢复（客户端观测）：\n"},
		"  %s (call %d, spike stage %d), window %s, tolerance %s\n":                                        {"  %s (вызов %d, ступень всплеска %d), окно %s, допуск %s\n", "  %s (Aufruf %d, Spitzenstufe %d), Fenster %s, Toleranz %s\n", "  %s（调用 %d，峰值阶段 %d），窗口 %s，容差 %s\n"},
		"  baseline: %d samples, p99 %s; spike: planned %d, sent %d, failed %d\n":                          {"  база: %d измерений, p99 %s; всплеск: план %d, отправлено %d, ошибок %d\n", "  Basis: %d Messwerte, p99 %s; Spitze: geplant %d, gesendet %d, fehlgeschlagen %d\n", "  基线：%d 个样本，p99 %s；峰值：计划 %d，已发送 %d，失败 %d\n"},
		"  excluded final partial window: %s\n":                                                            {"  исключённый неполный хвост: %s\n", "  Ausgeschlossenes unvollständiges Schlussfenster: %s\n", "  排除的最后不完整窗口：%s\n"},
		"  %s; confirmation after spike: %s; %s\n":                                                         {"  %s; подтверждение после всплеска: %s; %s\n", "  %s; Bestätigung nach Spitze: %s; %s\n", "  %s；峰值后确认时间：%s；%s\n"},
		"  %s window %d: start %s, width %s, planned %d, sent %d, failed %d, samples %d, p99 %s, %s, %s\n": {"  %s, окно %d: начало %s, ширина %s, план %d, отправлено %d, ошибок %d, измерений %d, p99 %s, %s, %s\n", "  %s Fenster %d: Beginn %s, Breite %s, geplant %d, gesendet %d, fehlgeschlagen %d, Messwerte %d, p99 %s, %s, %s\n", "  %s窗口 %d：开始 %s，宽度 %s，计划 %d，已发送 %d，失败 %d，样本 %d，p99 %s，%s，%s\n"},
		"unknown recovery evidence":                                                                        {"неизвестное наблюдение восстановления", "Unbekannter Erholungsnachweis", "未知恢复证据"},
		"recovery confirmed":                                                                               {"восстановление подтверждено", "Erholung bestätigt", "已确认恢复"},
		"recovery not confirmed":                                                                           {"восстановление не подтверждено", "Erholung nicht bestätigt", "未确认恢复"},
		"insufficient recovery evidence":                                                                   {"недостаточно данных для восстановления", "Unzureichende Erholungsdaten", "恢复证据不足"},
		"the first two windows are already within tolerance; slowdown was not observed in them, instant recovery is not established": {"первые два окна уже в допуске; замедление в них не зафиксировано, мгновенное восстановление не установлено", "Die ersten zwei Fenster liegen bereits im Toleranzbereich; darin wurde keine Verlangsamung beobachtet, sofortige Erholung ist nicht nachgewiesen", "前两个窗口已在容差内；其间未观测到减速，不能认定瞬间恢复"},
		"two consecutive post-spike windows are proven within tolerance":                                                             {"два последовательных окна после всплеска достоверно в допуске", "Zwei aufeinanderfolgende Fenster nach der Lastspitze liegen nachweislich in der Toleranz", "峰值后连续两个窗口确认在容差内"},
		"no confirmed consecutive pair within tolerance":                                                                             {"нет подтверждённой пары последовательных окон в допуске", "Kein bestätigtes aufeinanderfolgendes Fensterpaar in der Toleranz", "没有确认在容差内的连续窗口对"},
		"run invalid or failed before recovery evidence was final":                                                                   {"прогон недействителен или завершился с ошибкой до финального наблюдения", "Lauf ungültig oder vor Abschluss der Erholungsdaten fehlgeschlagen", "运行无效或在恢复证据完成前失败"},
		"generator limit prevents a recovery observation":                                                                            {"ограничение генератора не позволяет измерить восстановление", "Generatorgrenze verhindert Erholungsbeobachtung", "生成器限制阻碍恢复观测"},
		"clock precision for recovery is unreliable":                                                                                 {"точность часов недостаточна для восстановления", "Uhrgenauigkeit für Erholung unzuverlässig", "恢复观测的时钟精度不可靠"},
		"recovery baseline windows incomplete":                                                                                       {"базовые окна восстановления не завершены", "Basisfenster der Erholung unvollständig", "恢复基线窗口不完整"},
		"recovery baseline window invalid":                                                                                           {"базовое окно восстановления недействительно", "Basisfenster der Erholung ungültig", "恢复基线窗口无效"},
		"too few samples in a recovery baseline window":                                                                              {"слишком мало измерений в базовом окне восстановления", "Zu wenige Messwerte in einem Basisfenster", "恢复基线窗口样本过少"},
		"spike not observed in full":                                                                                                 {"всплеск наблюдался не полностью", "Lastspitze nicht vollständig beobachtet", "峰值未完整观测"},
		"fewer than two full post-spike windows":                                                                                     {"меньше двух полных окон после всплеска", "Weniger als zwei volle Fenster nach der Spitze", "峰值后完整窗口不足两个"},
		"post-spike recovery window incomplete":                                                                                      {"окно восстановления после всплеска не завершено", "Erholungsfenster nach der Spitze unvollständig", "峰值后恢复窗口不完整"},
		"post-spike recovery window invalid":                                                                                         {"окно восстановления после всплеска недействительно", "Erholungsfenster nach der Spitze ungültig", "峰值后恢复窗口无效"},
		"too few samples in a post-spike window":                                                                                     {"слишком мало измерений в окне после всплеска", "Zu wenige Messwerte im Fenster nach der Spitze", "峰值后窗口样本过少"},
		"intervals do not resolve the recovery tolerance":                                                                            {"по интервалам нельзя определить соблюдение допуска восстановления", "Intervalle lassen die Erholungstoleranz offen", "区间无法判定恢复容差"},
		"recovery baseline":                                                                                                          {"база восстановления", "Erholungsbasis", "恢复基线"},
		"after spike":                                                                                                                {"после всплеска", "nach der Lastspitze", "峰值后"},
		"eligible recovery window":                                                                                                   {"пригодное окно восстановления", "Geeignetes Erholungsfenster", "合格的恢复窗口"},
		"incomplete recovery window":                                                                                                 {"неполное окно восстановления", "Unvollständiges Erholungsfenster", "不完整的恢复窗口"},
		"invalid recovery window":                                                                                                    {"недействительное окно восстановления", "Ungültiges Erholungsfenster", "无效的恢复窗口"},
		"insufficient recovery samples":                                                                                              {"недостаточно измерений восстановления", "Zu wenige Erholungsmesswerte", "恢复样本不足"},
		"proven within recovery tolerance":                                                                                           {"достоверно в допуске восстановления", "Nachweislich in der Erholungstoleranz", "确认在恢复容差内"},
		"proven above recovery tolerance":                                                                                            {"достоверно выше допуска восстановления", "Nachweislich über der Erholungstoleranz", "确认超过恢复容差"},
		"recovery relation uncertain":                                                                                                {"соблюдение допуска восстановления неопределённо", "Erholungsverhältnis unklar", "恢复关系不确定"},
	} {
		if _, exists := reportTranslations[key]; exists {
			panic(fmt.Sprintf("report translation given twice: %s", key))
		}
		reportTranslations[key] = tr
	}
}
