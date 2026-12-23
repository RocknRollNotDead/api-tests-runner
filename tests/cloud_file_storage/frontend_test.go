package cloudfilestorage_test

// Группа frontend: GET / (главная страница приложения).
// Число assert'ов: 2.
//
// Раздача фронтенда самим приложением ТЗ не требует, но по автору главная страница должна открываться
// по корневой ссылке. Поэтому отклонение не ошибка, а «не по ТЗ, но логично».

import (
	"net/http"
	"strings"
	"testing"
)

func frontendGroup(t *testing.T) {
	res := clientA.do(reqSpec{method: http.MethodGet, path: "/", noPrefix: true})

	c := newChecker(t, res)
	c.Soft().Assert("root_status_200", "GET / => главная страница открывается (HTTP статус код 200)", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:      statusIn(http.StatusOK),
			tolerated: func(code int) bool { return code < 500 },
			passText:  "200",
			note:      "раздача фронтенда приложением не обязательна, но главная страница по корневой ссылке должна открываться",
		})
	})
	c.Soft().Assert("root_is_html", "GET / => Content-Type содержит text/html", func(t *testing.T) {
		res.mustBeOK(t)
		if res.status != http.StatusOK {
			skipNotApplicable(t, "статус ответа %d, а не 200: тип содержимого не проверяется", res.status)
		}
		ct := res.header.Get("Content-Type")
		if !strings.Contains(strings.ToLower(ct), "text/html") {
			skipTolerated(t, "Content-Type равен %q, ожидалась HTML-страница", ct)
		}
	})
}
