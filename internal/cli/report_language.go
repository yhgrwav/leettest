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
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
)

// ReportLanguage is the language of the human-readable final report.
type ReportLanguage string

const (
	English           ReportLanguage = "en"
	Russian           ReportLanguage = "ru"
	German            ReportLanguage = "de"
	SimplifiedChinese ReportLanguage = "zh-CN"
)

var reportLanguages = [...]ReportLanguage{English, Russian, German, SimplifiedChinese}

// ParseReportLanguage validates a language code from the command line.
func ParseReportLanguage(code string) (ReportLanguage, error) {
	language := ReportLanguage(code)
	if !slices.Contains(reportLanguages[:], language) {
		return "", fmt.Errorf("unknown report language %q; choose en, ru, de, zh-CN", code)
	}
	return language, nil
}

func (l ReportLanguage) localized() bool {
	return l == Russian || l == German || l == SimplifiedChinese
}

type translations struct {
	ru, de, zh string
}

func (l ReportLanguage) text(english string) string {
	words := reportTranslations[english]
	var translated string
	switch l {
	case Russian:
		translated = words.ru
	case German:
		translated = words.de
	case SimplifiedChinese:
		translated = words.zh
	}
	if translated != "" {
		return translated
	}
	return english
}

type localizedReportWriter struct {
	io.Writer
	language ReportLanguage
}

func (w localizedReportWriter) Write(p []byte) (int, error) {
	var safe strings.Builder
	for _, r := range string(p) {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)) {
			safe.WriteString(asciiText(string(r)))
		} else {
			safe.WriteRune(r)
		}
	}
	if _, err := io.WriteString(w.Writer, safe.String()); err != nil {
		return 0, err
	}
	return len(p), nil
}

func reportWriter(w io.Writer, language ReportLanguage) io.Writer {
	if language.localized() {
		return localizedReportWriter{Writer: w, language: language}
	}
	return asciiWriter{w: w}
}

func reportLang(w io.Writer) ReportLanguage {
	if localized, ok := w.(localizedReportWriter); ok {
		return localized.language
	}
	return English
}

func reportf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, reportLang(w).text(format), args...)
}

func (l ReportLanguage) format(format string, args ...any) string {
	return fmt.Sprintf(l.text(format), args...)
}

var reportTranslations = map[string]translations{
	"  start_after: %s\n": {"  задержка старта: %s\n", "  Startverzögerung: %s\n", "  启动延迟：%s\n"},
	"\nstages of scenario %s (call %d), by planned iteration tick\n": {"\nэтапы сценария %s (вызов %d), по плановому тику итерации\n", "\nStufen des Szenarios %s (Aufruf %d), nach geplantem Iterationstakt\n", "\n场景 %s（调用 %d）的阶段，按计划迭代节拍\n"},
	"started":                     {"начато", "Starts", "已启动"},
	"    measured planned: %d\n":  {"    план после разогрева: %d\n", "    geplanter Messanteil: %d\n", "    预热后计划数：%d\n"},
	"    iteration results: %d\n": {"    результатов итераций: %d\n", "    Durchlaufergebnisse: %d\n", "    迭代结果数：%d\n"},
	"  planned includes warm-up; sent or started, failed and samples exclude it\n":               {"  в плане учтён разогрев; отправленные или начатые, ошибки и замеры его не включают\n", "  geplant schließt Aufwärmen ein; gesendet oder gestartet, fehlgeschlagen und Proben schließen es aus\n", "  计划包含预热；发送或启动、失败和样本均不包含预热\n"},
	"  started and failed count whole iterations; an unsent first step counts only in results\n": {"  начатые и ошибки считаются по целым итерациям; неотправленный первый шаг учитывается только в результатах\n", "  Starts und Fehler zählen ganze Durchläufe; ein nicht gesendeter erster Schritt zählt nur in den Ergebnissen\n", "  启动和失败按完整迭代统计；首步未发送的迭代只计入结果数\n"},
	"\nstages of %s (call %d), by planned time\n":                                                {"\nэтапы %s (вызов %d), по запланированному времени\n", "\nStufen von %s (Aufruf %d), nach geplanter Zeit\n", "\n%s（调用 %d）的阶段，按计划时间\n"},
	"  * fewer than %d samples: too few observations for a p95\n":                                {"  * меньше %d замеров: мало наблюдений для p95\n", "  * weniger als %d Messungen: zu wenige Messwerte für ein p95\n", "  * 样本少于 %d：不足以得出 p95\n"},
	"start":    {"старт", "Start", "开始"},
	"for":      {"длит.", "Dauer", "时长"},
	"planned":  {"план", "geplant", "计划"},
	"samples":  {"замеров", "Proben", "样本"},
	"state":    {"состояние", "Status", "状态"},
	"complete": {"завершён", "vollständig", "完成"},
	"partial":  {"частично", "teilweise", "部分"},
	"pending":  {"не начат", "ausstehend", "未开始"},
	"invalid run: clock step changed during the run: %s before, %s after. The floor of\n\"waited\" was set from the step before, so the waits by cause are counted wrong.":                                                                         {"недействительный прогон: шаг часов изменился с %s до %s. Порог учёта ожидания\nзадан по начальному шагу, поэтому разбивка ожидания по причинам неверна.", "Ungültiger Lauf: Der Uhrenschritt änderte sich von %s auf %s. Die Schwelle für Wartezeiten\nbasiert auf dem Anfangswert. Die Aufschlüsselung nach Ursachen ist daher falsch.", "运行无效：时钟步长从 %s 变为 %s。等待时间阈值取自初始步长，\n因此按原因统计的等待时间不准确。"},
	"invalid run: the clock step on this host (%s) is over a quarter of the p50 of\n%s (%s). Each latency is off by up to one step, so the percentiles are\noff by over %d%%. Run on a host with a finer clock, such as Linux next to the target.": {"недействительный прогон: шаг часов на этом хосте (%s) больше четверти p50\nметода %s (%s). Погрешность отдельного замера достигает одного шага,\nа процентилей превышает %d%%. Запустите прогон на хосте с более точными часами, например на Linux рядом с сервисом.", "Ungültiger Lauf: Der Uhrenschritt (%s) beträgt mehr als ein Viertel des p50\nvon %s (%s). Einzelmessungen können um einen Schritt abweichen. Die Abweichung\nder Perzentile liegt über %d%%. Nutzen Sie einen Host mit feinerer Uhr, etwa Linux nahe dem Ziel.", "运行无效：本机时钟步长（%s）超过 %s 的 p50（%s）的四分之一。\n每次延迟测量最多偏差一个步长，百分位数的误差超过 %d%%。\n请在时钟精度更高的主机上运行，例如靠近目标的 Linux 主机。"},
	"clock step %s on this host: every latency and wait is +/- %s": {"шаг часов на этом хосте %s: погрешность каждой задержки и ожидания составляет ±%s", "Uhrenschritt auf diesem Host: %s. Jede Latenz und Wartezeit hat eine Abweichung von ±%s", "本机时钟步长为 %s：每项延迟和等待时间的误差为 ±%s"},
	"; a wait counts from %s, four steps of the %s before the run": {"; ожидание учитывается от %s, что составляет четыре начальных шага по %s", "; Wartezeiten zählen ab %s, also ab vier Schritten der anfänglichen %s", "；等待时间从 %s 起计，相当于运行前步长 %s 的四倍"},
	"scenario %s":                      {"сценарий %s", "Szenario %s", "场景 %s"},
	"\nscenario %s\n":                  {"\nсценарий %s\n", "\nSzenario %s\n", "\n场景 %s\n"},
	"masked failure examples:":         {"замаскированные примеры ошибок:", "maskierte Fehlerbeispiele:", "已屏蔽的失败示例："},
	"masked failure examples, run %d:": {"замаскированные примеры ошибок, прогон %d:", "maskierte Fehlerbeispiele, Lauf %d:", "已屏蔽的失败示例，第 %d 次运行："},
	"timed out":                        {"тайм-аут", "Zeitüberschreitung", "超时"},
	"cut off":                          {"обрыв", "abgebrochen", "连接中断"},
	"unreachable":                      {"недоступно", "nicht erreichbar", "无法访问"},
	"client error":                     {"ошибка клиента", "Clientfehler", "客户端错误"},
	"unclassified":                     {"не классифицировано", "nicht klassifiziert", "未分类"},
	"scenario %s, step %d: %s":         {"сценарий %s, шаг %d: %s", "Szenario %s, Schritt %d: %s", "场景 %s，步骤 %d：%s"},
	"\nflow %s\n":                      {"\nпоток %s\n", "\nFlow %s\n", "\n流程 %s\n"},
	"  pool %s: %d put, %d taken, %d replaced, %d ticks skipped (no record), most held %d of %d\n":    {"  пул %s: положено %d, взято %d, вытеснено %d, пропущено тиков без записи %d, максимум в пуле %d из %d\n", "  Pool %s: %d abgelegt, %d entnommen, %d ersetzt, %d Takte ohne Eintrag übersprungen, höchstens %d von %d gehalten\n", "  池 %s：放入 %d，取出 %d，被替换 %d，因无记录跳过 %d 个节拍，最多同时保存 %d / %d\n"},
	"  invalid run: nothing was ever put into pool %s, so the parts that take from it sent nothing\n": {"  недействительный прогон: в пул %s ни разу ничего не положили, поэтому этапы, которые берут из него, ничего не отправили\n", "  Ungültiger Lauf: In den Pool %s wurde nie etwas abgelegt, daher haben die Teile, die daraus entnehmen, nichts gesendet\n", "  运行无效：从未向池 %s 放入任何内容，因此从中取值的部分没有发送任何请求\n"},
	"  invalid run: part %d (%s) found too few records at every tick and sent nothing\n":              {"  недействительный прогон: часть %d (%s) ни на одном тике не нашла нужных записей и ничего не отправила\n", "  Ungültiger Lauf: Teil %d (%s) fand bei keinem Takt genug Einträge und hat nichts gesendet\n", "  运行无效：部分 %d（%s）在每个节拍都没有取到足够的记录，没有发送任何请求\n"},
	"iteration":                       {"итерация", "Durchlauf", "次迭代"},
	"iterations":                      {"итераций", "Durchläufe", "次迭代"},
	", started at %s/s":               {", запусков в секунду: %s", ", gestartet mit %s/s", "，启动速率 %s/秒"},
	"too few observations (%d of %d)": {"недостаточно наблюдений (%d из %d)", "zu wenige Messwerte (%d von %d)", "观测值不足（%d/%d）"},
	"  iteration latency (tick to end of the last step): p50 %s, p99 %s\n": {"  задержка итерации (от запуска до конца последнего шага): p50 %s, p99 %s\n", "  Latenz je Durchlauf (Startsignal bis Ende des letzten Schritts): p50 %s, p99 %s\n", "  迭代延迟（从调度到最后一步结束）：p50 %s，p99 %s\n"},
	"reached":                  {"дошло", "erreicht", "已到达"},
	"failed here":              {"ошибка", "Fehler hier", "本步失败"},
	"aborted here":             {"прервано", "Abbruch hier", "本步中止"},
	"not reached":              {"не дошло", "nicht erreicht", "未到达"},
	scenarioBlockNote:          {"  задержка шага отсчитывается от конца предыдущего шага; в таблице указаны вызовы, в строке итераций — прогоны", "  Schrittlatenz ab Ende des vorherigen Schritts; die Tabelle zählt Aufrufe, der Durchlauf zählt Ausführungen", "  步骤延迟从上一步结束开始计算；表中统计调用次数，迭代行统计运行次数"},
	"Full report after exit.":  {"Полный отчёт после выхода.", "Vollständiger Bericht nach dem Beenden.", "退出后显示完整报告。"},
	"%s %d earlier runs":       {"%s предыдущих прогонов: %d", "%s %d frühere Läufe", "%s 之前的 %d 次运行"},
	"run finished: %s in %s\n": {"прогон завершён: %s за %s\n", "Lauf beendet: %s in %s\n", "运行结束：%s，用时 %s\n"},
	"name: %s\n":               {"имя: %s\n", "Name: %s\n", "名称：%s\n"},
	"mode: %s\n":               {"режим: %s\n", "Modus: %s\n", "模式：%s\n"},
	"settings: warm-up %s%s, max in flight %d, connections %d%s%s\n": {"настройки: прогрев %s%s, максимум в полёте %d, соединений %d%s%s\n", "Einstellungen: Aufwärmphase %s%s, maximal %d laufende Anfragen, %d Verbindungen%s%s\n", "设置：预热 %s%s，最大并发请求数 %d，连接数 %d%s%s\n"},
	"sent %d, failed %d": {"отправлено %d, ошибок %d", "gesendet %d, fehlgeschlagen %d", "已发送 %d，失败 %d"},
	", not sent %d":      {", не отправлено %d", ", nicht gesendet %d", "，未发送 %d"},
	", aborted %d":       {", прервано %d", ", abgebrochen %d", "，已中止 %d"},
	"traffic: sent %s, received %s (message bodies only, without HTTP/2, headers and TLS)\n": {"трафик: отправлено %s, получено %s (только тела сообщений, без HTTP/2, заголовков и TLS)\n", "Datenverkehr: gesendet %s, empfangen %s (nur Nachrichteninhalt, ohne HTTP/2, Header und TLS)\n", "流量：发送 %s，接收 %s（仅消息体，不含 HTTP/2、标头和 TLS）\n"},
	"  plan: %s rps for %s, after a %s ramp\n":                                               {"  план: %s зап/с в течение %s после разгона %s\n", "  Plan: %s Anfragen/s für %s nach einer Anlaufphase von %s\n", "  计划：%s 请求/秒，持续 %s，前置爬坡 %s\n"},
	"  plan: %s rps for %s\n":                                                                {"  план: %s зап/с в течение %s\n", "  Plan: %s Anfragen/s für %s\n", "  计划：%s 请求/秒，持续 %s\n"},
	"  p99: too few observations (%d of %d)\n":                                               {"  p99: мало наблюдений (%d из %d)\n", "  p99: zu wenige Messwerte (%d von %d)\n", "  p99：样本不足（%d/%d）\n"},
	"  p99.9: too few observations (%d of %d)\n":                                             {"  p99.9: мало наблюдений (%d из %d)\n", "  p99.9: zu wenige Messwerte (%d von %d)\n", "  p99.9：样本不足（%d/%d）\n"},
	"  bytes: %.0f -> %.0f per call\n":                                                       {"  байт на вызов: %.0f -> %.0f\n", "  Bytes pro Aufruf: %.0f -> %.0f\n", "  每次调用的字节数：%.0f → %.0f\n"},
	"  response: %.0f B per call\n":                                                          {"  ответ: %.0f Б на вызов\n", "  Antwort: %.0f B pro Aufruf\n", "  响应：每次调用 %.0f 字节\n"},
	"breaking point: %s\n":                                                                   {"точка отказа: %s\n", "Bruchpunkt: %s\n", "断点：%s\n"},
	"breaking point: scenario %s, %d steps; rates are iterations per second\n":               {"точка отказа: сценарий %s, ступеней %d; нагрузка в итерациях в секунду\n", "Bruchpunkt: Szenario %s, %d Stufen; Last in Iterationen pro Sekunde\n", "断点：场景 %s，共 %d 个阶段；负载单位为迭代/秒\n"},
	"settings: settle %s, hold %s, %smax in flight %s, connections %d%s\n":                   {"настройки: стабилизация %s, выдержка %s, %sмаксимум в полёте %s, соединений %d%s\n", "Einstellungen: Stabilisierung %s, Haltezeit %s, %smaximal %s laufende Anfragen, %d Verbindungen%s\n", "设置：稳定期 %s，保持期 %s，%s最大并发请求数 %s，连接数 %d%s\n"},
	"method":               {"метод", "Methode", "方法"},
	"sent":                 {"отпр.", "gesendet", "发送"},
	"failed":               {"ошибок", "Fehler", "失败"},
	"sent/s":               {"отпр./с", "ges./s", "发送/秒"},
	"kind":                 {"тип", "Typ", "类型"},
	"iteration p99":        {"p99 итерации", "Iteration p99", "迭代 p99"},
	"verdict":              {"итог", "Ergebnis", "判定"},
	"notes:":               {"примечания:", "Hinweise:", "说明："},
	"held %s, broke at %s": {"выдержал %s, не выдержал %s", "%s gehalten, bei %s gescheitert", "通过 %s，在 %s 失败"},
	"broke at the first step, %s: the limit is at or below it":                      {"не выдержал первую ступень, %s: предел на этой нагрузке или ниже", "Erste Stufe nicht bestanden, %s: Grenze auf dieser Stufe oder darunter", "首个阶段 %s 失败：极限等于或低于此负载"},
	"held every step up to %s: the limit is above it":                               {"выдержал все ступени до %s включительно: предел выше", "Alle Stufen bis %s gehalten: Grenze liegt darüber", "通过直至 %s 的所有阶段：极限更高"},
	"the run gave out at the first step (%s); nothing was learned about the target": {"прогон сорвался на первой ступени (%s); о сервисе выводов нет", "Lauf auf erster Stufe (%s) gescheitert; keine Aussage über das Ziel", "运行在首个阶段（%s）失败；无法判断目标"},
	"the run gave out at %s, not the target: %s; the target held %s":                {"прогон, а не сервис, сорвался при %s: %s; сервис выдержал %s", "Lauf bei %s gescheitert, nicht das Ziel: %s; das Ziel hat %s gehalten", "运行（而非目标）在 %s 失败：%s；目标通过 %s"},
	"stopped at the first step; nothing was learned about the target":               {"остановлено на первой ступени; о сервисе выводов нет", "Auf erster Stufe gestoppt; keine Aussage über das Ziel", "在首个阶段停止；无法判断目标"},
	"stopped at %s (%v); nothing held so far":                                       {"остановлено при %s (%v); ни одна ступень не пройдена", "Bei %s (%v) gestoppt; keine Stufe bestanden", "在 %s（%v）停止；未通过任何阶段"},
	"stopped at %s (%v); held %s so far":                                            {"остановлено при %s (%v); сервис выдержал %s", "Bei %s (%v) gestoppt; %s gehalten", "在 %s（%v）停止；已通过 %s"},
	"invalid search: %s at %s; no breaking point is reported":                       {"поиск недействителен: %s при %s; предел не определён", "Suche ungültig: %s bei %s; keine Bruchpunkt ermittelt", "搜索无效：%s，负载 %s；未确定断点"},
	"every call a request error":                                                    {"все вызовы завершились ошибкой запроса", "Anfragefehler bei jedem Aufruf", "每次调用都出现请求错误"},
	"clock step":                                                                    {"шаг часов", "Uhrenschritt", "时钟步长"},
	"no outcome":                                                                    {"результата нет", "kein Ergebnis", "无结果"},
	"; the target did not recover within %d probes":                                 {"; сервис не восстановился за %d проб", "; das Ziel hat sich nach %d Proben nicht erholt", "；%d 次探测后目标仍未恢复"},
	"stopped":     {"остановлено", "gestoppt", "已停止"},
	"broke: ":     {"не выдержал: ", "gescheitert: ", "失败："},
	"invalid: ":   {"недействительно: ", "ungültig: ", "无效："},
	"run limit: ": {"ограничение прогона: ", "Laufgrenze: ", "运行受限："},
	"recovery undetermined: no comparable p99": {"восстановление не определено: нет сопоставимого p99", "Erholung unklar: kein vergleichbarer p99", "恢复情况未确定：没有可比的 p99"},
	"recovered":                      {"восстановился", "erholt", "已恢复"},
	"not recovered":                  {"не восстановился", "nicht erholt", "未恢复"},
	"held":                           {"выдержал", "gehalten", "通过"},
	"step":                           {"ступень", "Stufe", "阶段"},
	"probe":                          {"проба", "Probe", "探测"},
	"confirm":                        {"подтверждение", "Bestätigung", "确认"},
	"Thresholds: ":                   {"Пороги: ", "Grenzwerte: ", "阈值："},
	"FAILED, %d of %d limits missed": {"НЕ ПРОЙДЕНО, нарушено %d из %d порогов", "NICHT BESTANDEN, %d von %d Grenzwerten verfehlt", "未通过：%d/%d 项超出阈值"},
	"not decided, %d of %d limits could not be checked": {"не определено, не удалось проверить %d из %d порогов", "unbestimmt, %d von %d Grenzwerten konnten nicht geprüft werden", "结果未定：%d/%d 项无法检查"},
	"passed":                              {"пройдено", "bestanden", "已通过"},
	"pass":                                {"пройден", "bestanden", "通过"},
	"fail":                                {"нарушен", "verfehlt", "未通过"},
	"unknown":                             {"не определён", "unbestimmt", "未定"},
	"held %d":                             {"выдержал %d", "%d gehalten", "通过 %d"},
	"the run was stopped":                 {"прогон остановлен", "Lauf wurde gestoppt", "运行已停止"},
	"the run is invalid":                  {"прогон недействителен", "Lauf ist ungültig", "运行无效"},
	"too few observations":                {"мало наблюдений", "zu wenige Messwerte", "观测值过少"},
	"the search hit the run's own limit":  {"поиск достиг ограничения прогона", "Suche hat die Laufgrenze erreicht", "搜索达到运行自身的限制"},
	"the generator was late":              {"генератор опаздывал", "Generator war zu spät", "生成器延迟"},
	"calls waited for a free stream":      {"вызовы ждали свободный поток", "Aufrufe warteten auf einen freien Stream", "调用等待可用的流"},
	"the client's own failures decide it": {"результат определяют ошибки клиента", "Fehler auf Clientseite bestimmen das Ergebnis", "结果取决于客户端自身的错误"},
	"nothing was sent":                    {"ничего не отправлено", "nichts gesendet", "未发送任何请求"},
	"timeouts in the tail":                {"тайм-ауты в хвосте распределения", "Zeitüberschreitungen am Ende der Verteilung", "尾部出现超时"},
	"%d failed":                           {"ошибок: %d", "%d fehlgeschlagen", "%d 次失败"},
	"%d no connection":                    {"без соединения: %d", "%d ohne Verbindung", "%d 次无连接"},
	"%d client side":                      {"на стороне клиента: %d", "%d auf Clientseite", "客户端 %d 次"},
	"%s (%d of %d%s)":                     {"%s (%d из %d%s)", "%s (%d von %d%s)", "%s（%d/%d%s）"},
}

// phrase words a phrase of the search in the language: its format, and the
// parts among its values; any other value stays as it is.
func (l ReportLanguage) phrase(p breakpoint.Phrase) string {
	args := make([]any, len(p.Args))
	for i, arg := range p.Args {
		switch v := arg.(type) {
		case breakpoint.Phrase:
			args[i] = l.phrase(v)
		case breakpoint.Phrases:
			parts := make([]string, len(v.Items))
			for j := range v.Items {
				parts[j] = l.phrase(v.Items[j])
			}
			args[i] = strings.Join(parts, l.separator(v.Sep))
		default:
			args[i] = arg
		}
	}

	return l.format(p.Format, args...)
}

// separator is a list's separator in the language: Chinese has its own comma
// and semicolon.
func (l ReportLanguage) separator(sep string) string {
	if l != SimplifiedChinese {
		return sep
	}
	switch sep {
	case ", ":
		return "，"
	case "; ":
		return "；"
	}

	return sep
}

// why is a step's reason in the language; a step built with the English alone
// keeps it.
func (l ReportLanguage) why(s *breakpoint.Step) string {
	if s.WhyPhrase.Format == "" {
		return s.Why
	}

	return l.phrase(s.WhyPhrase)
}
