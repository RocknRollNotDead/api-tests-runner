package cloudfilestorage_test

// Группа sign-in: POST /auth/sign-in.
// Число assert'ов: 14 (успех 5, неверные данные 2x2, валидация 2x2, после неудачного входа 1).

import (
	"net/http"
	"testing"
)

func signInGroup(t *testing.T) {
	t.Run("success", signInSuccess)
	t.Run("invalid_credentials", signInInvalidCredentials)
	t.Run("validation", signInValidation)
	t.Run("failed_login", signInFailedLogin)
}

// Успешный вход свежим клиентом без сессии.
func signInSuccess(t *testing.T) {
	cl := newClient()
	res := cl.postJSON("/auth/sign-in", accA)
	me := cl.get("/user/me", nil)

	c := newChecker(t, res)
	c.Assert("status_200", "POST /auth/sign-in => HTTP статус код 200", func(t *testing.T) {
		expectStatus(t, res, http.StatusOK)
	})
	c.Assert("content_type_json", "POST /auth/sign-in => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("body_username", "POST /auth/sign-in => Тело ответа JSON с полем username, равным отправленному", func(t *testing.T) {
		expectUsername(t, res, accA.Username)
	})

	cMe := newChecker(t, me)
	cMe.Assert("me_200", "GET /user/me после входа => HTTP статус код 200", func(t *testing.T) {
		expectStatusHint(t, me, http.StatusOK, sessionHint)
	})
	cMe.Assert("me_username", "GET /user/me после входа => username совпадает", func(t *testing.T) {
		expectUsername(t, me, accA.Username)
	})
}

// Неверный пароль и несуществующий пользователь: оба случая 401.
// Тело ответа 401 проверяется мягко: автор ТЗ разрешил и формат ТЗ, и стандартный ответ Spring.
func signInInvalidCredentials(t *testing.T) {
	cases := []struct {
		name  string
		creds account
	}{
		{name: "wrong_password", creds: account{Username: accA.Username, Password: "Wrong" + newAccount().Password}},
		{name: "unknown_user", creds: newAccount()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := newClient().postJSON("/auth/sign-in", tc.creds)
			c := newChecker(t, res)

			c.Assert("status_401", "POST /auth/sign-in ("+tc.name+") => HTTP статус код 401", func(t *testing.T) {
				expectStatus(t, res, http.StatusUnauthorized)
			})
			c.Soft().Assert("error_body", "POST /auth/sign-in ("+tc.name+") => Тело 401: пустое или любой JSON (формат ТЗ или Spring)", func(t *testing.T) {
				checkAuthErrorBody(t, res)
			})
		})
	}
}

// Пустые поля: 400 и тело ошибки по ТЗ.
func signInValidation(t *testing.T) {
	cases := []struct {
		name  string
		creds account
	}{
		{name: "empty_username", creds: account{Username: "", Password: accA.Password}},
		{name: "empty_password", creds: account{Username: accA.Username, Password: ""}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := newClient().postJSON("/auth/sign-in", tc.creds)
			c := newChecker(t, res)

			c.Assert("status_400", "POST /auth/sign-in ("+tc.name+") => HTTP статус код 400", func(t *testing.T) {
				expectStatus(t, res, http.StatusBadRequest)
			})
			c.Assert("error_body", "POST /auth/sign-in ("+tc.name+") => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
				checkErrorBody(t, res)
			})
		})
	}
}

// После неудачного входа сессия не должна появиться.
func signInFailedLogin(t *testing.T) {
	cl := newClient()
	cl.postJSON("/auth/sign-in", account{Username: accA.Username, Password: "Wrong" + accA.Password})
	me := cl.get("/user/me", nil)

	c := newChecker(t, me)
	c.Assert("no_session", "GET /user/me после неудачного входа => HTTP статус код 401", func(t *testing.T) {
		expectStatus(t, me, http.StatusUnauthorized)
	})
}
