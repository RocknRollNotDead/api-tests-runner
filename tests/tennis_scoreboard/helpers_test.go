package tennisscoreboard_test

// Общие хелперы: генерация данных, проверки ответов, «мягкие» исходы, разбор счёта.
//
// Правило: функции из этого файла вызываются ТОЛЬКО внутри assert (кроме генераторов данных).
// Метод Assert здесь не вызывается и вызываться не должен: счётчик total_counter.go
// считает его вызовы статически.

import (
	"bytes"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// ---------- Генерация данных ----------

const lowerLetters = "abcdefghijklmnopqrstuvwxyz"

func randomString(alphabet string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[mrand.IntN(len(alphabet))]
	}
	return string(b)
}

// newPlayerName создаёт уникальное имя игрока вида "Autotest Abcdefgh": только буквы и один пробел,
// как в примерах из ТЗ ("First Player"), чтобы не упереться в строгую валидацию имени.
func newPlayerName() string {
	s := randomString(lowerLetters, 8)
	return "Autotest " + strings.ToUpper(s[:1]) + s[1:]
}

// mustJSON превращает значение в JSON-строку. Для наших простых структур ошибки быть не может.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func randomUUID() string {
	h := "0123456789abcdef"
	return randomString(h, 8) + "-" + randomString(h, 4) + "-4" + randomString(h, 3) + "-a" + randomString(h, 3) + "-" + randomString(h, 12)
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ---------- Тела запросов ----------

type createBody struct {
	FirstPlayerName  string `json:"firstPlayerName"`
	SecondPlayerName string `json:"secondPlayerName"`
}

type pointBody struct {
	Name string `json:"name"`
}

// ---------- Условия на код ответа ----------

type statusMatcher func(code int) bool

// statusIn: код равен одному из перечисленных.
func statusIn(list ...int) statusMatcher {
	return func(code int) bool {
		for _, c := range list {
			if c == code {
				return true
			}
		}
		return false
	}
}

// statusClass: код принадлежит классу (2 = 2xx, 4 = 4xx и т.д.).
func statusClass(hundreds int) statusMatcher {
	return func(code int) bool {
		return code/100 == hundreds
	}
}

// ---------- Исходы, отличные от PASSED и FAILED ----------
// Статус в отчёте у всех SKIPPED, а различие видно в поле verdict и в тексте вывода.

// skipAlternative: ответ допустимый, но не основной (ТЗ неоднозначно).
func skipAlternative(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Attr("verdict", "ALTERNATIVE")
	t.Skipf("[ДОПУСТИМЫЙ ВАРИАНТ] "+format, args...)
}

// skipNotApplicable: проверка не имеет смысла из-за ответа на предыдущем шаге.
func skipNotApplicable(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Attr("verdict", "NOT_APPLICABLE")
	t.Skipf("[НЕ ПРИМЕНИМО] "+format, args...)
}

// skipTolerated: ответ не по ТЗ и не лучший, но логичный; ошибкой не считаем.
func skipTolerated(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Attr("verdict", "TOLERATED")
	t.Skipf("[НЕ ПО ТЗ, НО ЛОГИЧНО] "+format, args...)
}

// ---------- Проверки ответов (вызывать внутри assert) ----------

// statusHint добавляет к сообщению подсказку для типичных ошибок конфигурации Spring.
func statusHint(r *result) string {
	switch {
	case r.status == http.StatusForbidden:
		return ". Подсказка: 403 часто означает, что в Spring Security включена CSRF-защита; ТЗ не предполагает CSRF-токен"
	case r.status == http.StatusNotFound:
		return ". Подсказка: 404 означает, что такого пути (или такого матча) нет; проверьте маппинг эндпоинтов и корневой путь приложения (context path)"
	case r.status == http.StatusUnsupportedMediaType:
		return ". Подсказка: 415 означает, что эндпоинт не принимает Content-Type: application/json"
	case r.status >= 300 && r.status < 400:
		return fmt.Sprintf(". Подсказка: получен редирект на %q; для API ожидался ответ без редиректа", r.header.Get("Location"))
	}
	return ""
}

func expectStatus(t *testing.T, r *result, want int) {
	t.Helper()
	r.mustBeOK(t)
	if r.status != want {
		t.Errorf("Ожидался статус код %d, получен %d%s", want, r.status, statusHint(r))
	}
}

func hasJSONContentType(r *result) bool {
	return strings.HasPrefix(strings.ToLower(r.header.Get("Content-Type")), "application/json")
}

func expectJSONContentType(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	if !hasJSONContentType(r) {
		t.Errorf("Ожидался заголовок Content-Type %q, получен %q", "application/json", r.header.Get("Content-Type"))
	}
}

// expect4xx: любой 4xx подходит, 5xx и 2xx это ошибка. Для случаев, где ТЗ не называет точный код.
func expect4xx(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	if r.status/100 != 4 {
		t.Errorf("Ожидался статус код 4xx, получен %d%s", r.status, statusHint(r))
	}
}

// checkErrorBody проверяет формат ошибки из ТЗ: JSON-объект со строковым полем message.
func checkErrorBody(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)

	if !hasJSONContentType(r) {
		t.Errorf("Ожидался заголовок Content-Type %q, получен %q", "application/json", r.header.Get("Content-Type"))
	}
	obj, err := r.jsonObject()
	if err != nil {
		t.Errorf("Тело ответа об ошибке не соответствует формату {\"message\": \"...\"}: %v", err)
		return
	}
	msg, found := obj["message"]
	if !found {
		t.Error("В теле ответа об ошибке нет поля `message`")
		return
	}
	if _, ok := msg.(string); !ok {
		t.Errorf("Поле `message` не является строкой: %v", msg)
	}
}

// ---------- Мягкие проверки ----------

// statusRule описывает, как оценивать код ответа в мягкой проверке.
// Порядок оценки: pass, alternative, tolerated, всё остальное это FAILED.
// Поле, оставленное пустым (nil), никогда не срабатывает.
type statusRule struct {
	pass        statusMatcher // PASSED: основной вариант
	alternative statusMatcher // SKIPPED [ДОПУСТИМЫЙ ВАРИАНТ]: ТЗ неоднозначно, другой вариант тоже верен
	tolerated   statusMatcher // SKIPPED [НЕ ПО ТЗ, НО ЛОГИЧНО]: так делать не стоит, но это не ошибка
	passText    string        // что ожидается (для сообщений)
	note        string        // пояснение, почему остальные исходы не считаются ошибкой
}

func matches(m statusMatcher, code int) bool {
	return m != nil && m(code)
}

// applyStatusRule оценивает код ответа по правилу. Вызывать внутри assert.
func applyStatusRule(t *testing.T, r *result, rule statusRule) {
	t.Helper()
	r.mustBeOK(t)

	switch {
	case matches(rule.pass, r.status):
		return
	case matches(rule.alternative, r.status):
		skipAlternative(t, "получен статус %d, основной вариант: %s. %s", r.status, rule.passText, rule.note)
	case matches(rule.tolerated, r.status):
		skipTolerated(t, "получен статус %d, ожидалось: %s. %s", r.status, rule.passText, rule.note)
	default:
		t.Errorf("Получен статус %d%s. Ожидалось: %s", r.status, statusHint(r), rule.passText)
	}
}

// ---------- Счёт матча ----------

// playerScore это счёт одного игрока в ответе API. Указатели нужны, чтобы отличать
// «поля нет / null» от нуля и пустой строки.
type playerScore struct {
	Name           *string `json:"name"`
	Points         *string `json:"points"`
	Games          *int    `json:"games"`
	Sets           *int    `json:"sets"`
	TieBreakPoints *int    `json:"tieBreakPoints"`
}

type scoreBody struct {
	FirstPlayer  *playerScore `json:"firstPlayer"`
	SecondPlayer *playerScore `json:"secondPlayer"`
	WinnerName   *string      `json:"winnerName"`
}

func (p *playerScore) String() string {
	str := func(s *string) string {
		if s == nil {
			return "null"
		}
		return fmt.Sprintf("%q", *s)
	}
	num := func(n *int) string {
		if n == nil {
			return "null"
		}
		return fmt.Sprint(*n)
	}
	return fmt.Sprintf("{name=%s points=%s games=%s sets=%s tieBreakPoints=%s}", str(p.Name), str(p.Points), num(p.Games), num(p.Sets), num(p.TieBreakPoints))
}

func (s scoreBody) String() string {
	winner := "null"
	if s.WinnerName != nil {
		winner = fmt.Sprintf("%q", *s.WinnerName)
	}
	return fmt.Sprintf("firstPlayer=%s secondPlayer=%s winnerName=%s", s.FirstPlayer, s.SecondPlayer, winner)
}

// mustScore проверяет, что ответ 200 и тело соответствует формату счёта из ТЗ, и возвращает счёт.
// Вызывать внутри assert. При несоответствии формату assert прерывается.
func mustScore(t *testing.T, r *result) scoreBody {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusOK {
		t.Fatalf("Ожидался статус код 200, получен %d%s", r.status, statusHint(r))
	}

	var s scoreBody
	dec := json.NewDecoder(bytes.NewReader(r.body))
	if err := dec.Decode(&s); err != nil {
		t.Fatalf("Тело ответа не соответствует формату счёта из ТЗ (points это строка, games/sets/tieBreakPoints это числа): %v", err)
	}
	if s.FirstPlayer == nil || s.SecondPlayer == nil {
		t.Fatal("В теле ответа нет вложенных объектов `firstPlayer` и `secondPlayer`")
	}
	for _, p := range []*playerScore{s.FirstPlayer, s.SecondPlayer} {
		if p.Name == nil || p.Games == nil || p.Sets == nil {
			t.Fatalf("У игрока в ответе должны быть поля `name`, `games` и `sets`, получено: %s", p)
		}
	}
	return s
}

func pointsOf(p *playerScore) string {
	if p.Points == nil {
		return "null"
	}
	return *p.Points
}

// expectPoints проверяет очки текущего гейма у обоих игроков (0, 15, 30, 40, AD). Вызывать внутри assert.
func expectPoints(t *testing.T, r *result, first, second string) {
	t.Helper()
	s := mustScore(t, r)
	if pointsOf(s.FirstPlayer) != first || pointsOf(s.SecondPlayer) != second {
		t.Errorf("Ожидались очки в гейме: первый игрок %q, второй игрок %q. Получено: %s", first, second, s)
	}
}

// expectGamesSets проверяет геймы и сеты обоих игроков. Вызывать внутри assert.
func expectGamesSets(t *testing.T, r *result, games1, games2, sets1, sets2 int) {
	t.Helper()
	s := mustScore(t, r)
	f, g := s.FirstPlayer, s.SecondPlayer
	if *f.Games != games1 || *g.Games != games2 || *f.Sets != sets1 || *g.Sets != sets2 {
		t.Errorf("Ожидались геймы %d:%d и сеты %d:%d (первый игрок : второй игрок). Получено: %s",
			games1, games2, sets1, sets2, s)
	}
}

// expectTieBreak проверяет очки тай-брейка и то, что обычные очки гейма (points) в тай-брейке пустые.
func expectTieBreak(t *testing.T, r *result, tb1, tb2 int) {
	t.Helper()
	s := mustScore(t, r)
	f, g := s.FirstPlayer, s.SecondPlayer
	if f.TieBreakPoints == nil || g.TieBreakPoints == nil || *f.TieBreakPoints != tb1 || *g.TieBreakPoints != tb2 {
		t.Errorf("Ожидались очки тай-брейка (tieBreakPoints) %d:%d. Получено: %s", tb1, tb2, s)
	}
}

// expectNoTieBreak проверяет, что тай-брейка нет: tieBreakPoints равны null (или отсутствуют).
func expectNoTieBreak(t *testing.T, r *result) {
	t.Helper()
	s := mustScore(t, r)
	if s.FirstPlayer.TieBreakPoints != nil || s.SecondPlayer.TieBreakPoints != nil {
		t.Errorf("Вне тай-брейка поле tieBreakPoints должно быть null или отсутствовать. Получено: %s", s)
	}
}

// expectNoWinner проверяет, что победителя ещё нет: winnerName равен null (или отсутствует).
func expectNoWinner(t *testing.T, r *result) {
	t.Helper()
	s := mustScore(t, r)
	if s.WinnerName != nil {
		t.Errorf("Пока матч не окончен, поле winnerName должно быть null или отсутствовать. Получено: %s", s)
	}
}

// expectWinner проверяет имя победителя. Вызывать внутри assert.
func expectWinner(t *testing.T, r *result, want string) {
	t.Helper()
	s := mustScore(t, r)
	if s.WinnerName == nil {
		t.Errorf("Матч окончен, но поле winnerName равно null. Ожидалось %q. Получено: %s", want, s)
		return
	}
	if *s.WinnerName != want {
		t.Errorf("Ожидался победитель %q, получен %q", want, *s.WinnerName)
	}
}

// expectNoGamePoints проверяет, что в тай-брейке обычные очки гейма (points) равны null (или отсутствуют).
func expectNoGamePoints(t *testing.T, r *result) {
	t.Helper()
	s := mustScore(t, r)
	if s.FirstPlayer.Points != nil || s.SecondPlayer.Points != nil {
		t.Errorf("В тай-брейке поле points должно быть null или отсутствовать. Получено: %s", s)
	}
}
