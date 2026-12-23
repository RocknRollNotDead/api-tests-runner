package tennisscoreboard_test

// Группа frontend: GET / (главная страница приложения).
// Число assert'ов: 2.
//
// По ТЗ статические файлы фронтенда кладутся в проект так, чтобы index.html был доступен по корневому пути.
// Поэтому отклонение не ошибка, а «не по ТЗ, но логично».

import (
	"net/http"
	"strings"
	"testing"
)

func frontendGroup(t *testing.T) {
	res := api.get("/", nil)

	c := newChecker(t, res)
	c.Soft().Assert("root_status_200", "GET / => главная страница открывается (HTTP статус код 200)", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:      statusIn(http.StatusOK),
			tolerated: func(code int) bool { return code < 500 },
			passText:  "200",
			note:      "ТЗ предлагает положить фронтенд в проект так, чтобы index.html открывался по корневому пути",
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
