package cloudfilestorage_test

// Группа me: GET /user/me.
// Число assert'ов: 7 (авторизован 3, без сессии 2, мусорная кука 2).

import (
	"net/http"
	"testing"
)

func meGroup(t *testing.T) {
	t.Run("authorized", meAuthorized)
	t.Run("unauthorized", meUnauthorized)
}

// Пользователь A к этому моменту уже вошёл (см. loginFixtures в master_test.go).
func meAuthorized(t *testing.T) {
	res := clientA.get("/user/me", nil)
	c := newChecker(t, res)

	c.Assert("status_200", "GET /user/me => HTTP статус код 200", func(t *testing.T) {
		expectStatusHint(t, res, http.StatusOK, sessionHint)
	})
	c.Assert("content_type_json", "GET /user/me => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("body_username", "GET /user/me => Тело ответа JSON с полем username текущего пользователя", func(t *testing.T) {
		expectUsername(t, res, accA.Username)
	})
}

// Без сессии и с мусорной кукой: 401. Имя куки неизвестно, поэтому шлём несколько типичных.
func meUnauthorized(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string]string
	}{
		{name: "anonymous", headers: nil},
		{name: "garbage_cookie", headers: map[string]string{"Cookie": "SESSION=garbage; JSESSIONID=garbage; session=garbage; sid=garbage"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := newClient().do(reqSpec{method: http.MethodGet, path: "/user/me", headers: tc.headers})
			c := newChecker(t, res)

			c.Assert("status_401", "GET /user/me ("+tc.name+") => HTTP статус код 401", func(t *testing.T) {
				expectStatus(t, res, http.StatusUnauthorized)
			})
			c.Soft().Assert("error_body", "GET /user/me ("+tc.name+") => Тело 401: пустое или любой JSON (формат ТЗ или Spring)", func(t *testing.T) {
				checkAuthErrorBody(t, res)
			})
		})
	}
}
