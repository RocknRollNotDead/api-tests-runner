package cloudfilestorage_test

// Общие хелперы: генерация данных, проверки ответов, «мягкие» исходы.
//
// Правило: функции из этого файла вызываются ТОЛЬКО внутри assert (кроме генераторов данных).
// Метод Assert здесь не вызывается и вызываться не должен: счётчик total_counter.go
// считает его вызовы статически.

import (
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"net/http"
	"strings"
	"testing"
)

// ---------- Генерация данных ----------

const (
	lowerAlnum = "abcdefghijklmnopqrstuvwxyz0123456789"
	mixedAlnum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

func randomString(alphabet string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[mrand.IntN(len(alphabet))]
	}
	return string(b)
}

// account это учётные данные тестового пользователя. Теги нужны, чтобы отправлять его как JSON.
type account struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// newAccount создаёт случайного пользователя:
// username = "autotest_" + 8 символов [a-z0-9] (17 символов, только буквы, цифры и подчёркивание),
// пароль = 14 символов с заглавными, строчными буквами и цифрами (без спецсимволов).
func newAccount() account {
	return account{
		Username: "autotest_" + randomString(lowerAlnum, 8),
		Password: "Aa1" + randomString(mixedAlnum, 11),
	}
}

// mustJSON превращает значение в JSON-строку. Для наших простых структур ошибки быть не может.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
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

// statusEither: подходит любое из двух условий.
func statusEither(a, b statusMatcher) statusMatcher {
	return func(code int) bool {
		return a(code) || b(code)
	}
}

// ---------- Исходы, отличные от PASSED и FAILED ----------
// Статус в отчёте у всех трёх SKIPPED, а различие видно в поле verdict и в тексте вывода.

// skipAlternative: ответ допустимый, но не основной (ТЗ неоднозначно).
func skipAlternative(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Attr("verdict", "ALTERNATIVE")
	t.Skipf("[ДОПУСТИМЫЙ ВАРИАНТ] "+format, args...)
}

// skipUndetermined: результат нельзя трактовать (прокси, лимиты, ТЗ молчит).
func skipUndetermined(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Attr("verdict", "UNDETERMINED")
	t.Skipf("[НЕ ОПРЕДЕЛЕНО] "+format, args...)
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
	case r.status >= 300 && r.status < 400:
		return fmt.Sprintf(". Подсказка: получен редирект на %q; для API ожидался ответ без редиректа (проверьте настройки Spring Security)", r.header.Get("Location"))
	}
	return ""
}

func expectStatus(t *testing.T, r *result, want int) {
	t.Helper()
	expectStatusHint(t, r, want, "")
}

// expectStatusHint то же, что expectStatus, но с дополнительной подсказкой для конкретной проверки.
func expectStatusHint(t *testing.T, r *result, want int, hint string) {
	t.Helper()
	r.mustBeOK(t)
	if r.status != want {
		t.Errorf("Ожидался статус код %d, получен %d%s%s", want, r.status, statusHint(r), hint)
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

// expectUsername проверяет, что тело ответа это JSON-объект с полем username.
func expectUsername(t *testing.T, r *result, want string) {
	t.Helper()
	r.mustBeOK(t)

	obj, err := r.jsonObject()
	if err != nil {
		t.Error(err)
		return
	}
	got, found := obj["username"]
	if !found {
		t.Error("В теле ответа нет поля `username`")
		return
	}
	s, ok := got.(string)
	if !ok {
		t.Errorf("Поле `username` не является строкой: %v", got)
		return
	}
	if s != want {
		t.Errorf("Ожидался username %q, получен %q", want, s)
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
// Порядок оценки: pass, alternative, tolerated, undetermined, всё остальное это FAILED.
// Поле, оставленное пустым (nil), никогда не срабатывает.
type statusRule struct {
	pass         statusMatcher // PASSED: основной вариант
	alternative  statusMatcher // SKIPPED [ДОПУСТИМЫЙ ВАРИАНТ]: ТЗ неоднозначно, другой вариант тоже верен
	tolerated    statusMatcher // SKIPPED [НЕ ПО ТЗ, НО ЛОГИЧНО]: так делать не стоит, но это не ошибка
	undetermined statusMatcher // SKIPPED [НЕ ОПРЕДЕЛЕНО]: результат нельзя трактовать
	passText     string        // что ожидается (для сообщений)
	note         string        // пояснение, почему остальные исходы не считаются ошибкой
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
	case matches(rule.undetermined, r.status):
		skipUndetermined(t, "получен статус %d, ожидалось: %s. %s", r.status, rule.passText, rule.note)
	default:
		t.Errorf("Получен статус %d%s. Ожидалось: %s", r.status, statusHint(r), rule.passText)
	}
}

// softErrorBody проверяет тело ошибки, только если ответ был ожидаемого статуса.
func softErrorBody(t *testing.T, r *result, wantStatus int) {
	t.Helper()
	r.mustBeOK(t)

	if r.status != wantStatus {
		skipNotApplicable(t, "статус ответа %d, а не %d: формат тела ошибки не проверяется", r.status, wantStatus)
	}
	checkErrorBody(t, r)
}

// checkAuthErrorBody проверяет тело ответа 401. Автор ТЗ разрешил оба варианта:
// и формат из ТЗ ({"message": "..."}), и стандартный ответ Spring Security (пустое тело
// или стандартный JSON Spring Boot). Поэтому ошибкой считаем только непустое тело не в JSON.
func checkAuthErrorBody(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)

	if len(r.body) == 0 {
		return
	}
	if _, err := r.jsonValue(); err != nil {
		skipAlternative(t, "тело ответа 401 не является JSON (Content-Type %q); формат {\"message\": \"...\"} из ТЗ не соблюдён", r.header.Get("Content-Type"))
	}
}
