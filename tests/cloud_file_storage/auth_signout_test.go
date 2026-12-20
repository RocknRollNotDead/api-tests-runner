package cloudfilestorage_test

// Группа sign-out: POST /auth/sign-out.
// Число assert'ов: 10 (успех 3, повтор 2, без авторизации 2, старая кука 1, повторный вход 2).
//
// Все запросы группы выполняются сразу, по порядку, а проверки идут потом:
// так порядок запросов не зависит от результатов проверок.

import (
	"net/http"
	"testing"
)

func signOutGroup(t *testing.T) {
	// Подготовка: отдельный клиент входит как пользователь A.
	// Пользовательские клиенты clientA и clientB не трогаем, чтобы не сбросить их сессии.
	cl := newClient()
	cl.postJSON("/auth/sign-in", accA)
	oldCookie := cl.cookieHeader() // запоминаем куку, чтобы позже проверить, что она больше не работает

	out := cl.post("/auth/sign-out", nil)
	meAfter := cl.get("/user/me", nil)
	repeat := cl.post("/auth/sign-out", nil)
	anon := newClient().post("/auth/sign-out", nil)

	replayHeaders := map[string]string{}
	if oldCookie != "" {
		replayHeaders["Cookie"] = oldCookie
	}
	replay := newClient().do(reqSpec{method: http.MethodGet, path: "/user/me", headers: replayHeaders})

	relogin := cl.postJSON("/auth/sign-in", accA)
	meRelogin := cl.get("/user/me", nil)

	t.Run("success", func(t *testing.T) {
		c := newChecker(t, out)
		c.Assert("status_204", "POST /auth/sign-out => HTTP статус код 204", func(t *testing.T) {
			expectStatus(t, out, http.StatusNoContent)
		})
		c.Assert("empty_body", "POST /auth/sign-out => Тело ответа пустое", func(t *testing.T) {
			out.mustBeOK(t)
			if len(out.body) != 0 {
				t.Errorf("Ожидалось пустое тело ответа, получено %d байт", len(out.body))
			}
		})

		cMe := newChecker(t, meAfter)
		cMe.Assert("me_401_after", "GET /user/me после выхода той же сессией => HTTP статус код 401", func(t *testing.T) {
			expectStatus(t, meAfter, http.StatusUnauthorized)
		})
	})

	t.Run("repeat", func(t *testing.T) {
		c := newChecker(t, repeat)
		c.Assert("status_401", "Повторный POST /auth/sign-out => HTTP статус код 401", func(t *testing.T) {
			expectStatus(t, repeat, http.StatusUnauthorized)
		})
		c.Soft().Assert("error_body", "Повторный POST /auth/sign-out => Тело 401: пустое или любой JSON (формат ТЗ или Spring)", func(t *testing.T) {
			checkAuthErrorBody(t, repeat)
		})
	})

	t.Run("anonymous", func(t *testing.T) {
		c := newChecker(t, anon)
		c.Assert("status_401", "POST /auth/sign-out без авторизации => HTTP статус код 401", func(t *testing.T) {
			expectStatus(t, anon, http.StatusUnauthorized)
		})
		c.Soft().Assert("error_body", "POST /auth/sign-out без авторизации => Тело 401: пустое или любой JSON (формат ТЗ или Spring)", func(t *testing.T) {
			checkAuthErrorBody(t, anon)
		})
	})

	t.Run("old_cookie", func(t *testing.T) {
		c := newChecker(t, replay)
		c.Assert("rejected", "GET /user/me со старой кукой после выхода => HTTP статус код 401 (сессия должна завершаться на сервере)", func(t *testing.T) {
			if oldCookie == "" {
				t.Fatal("После входа клиент не получил куку, поэтому проверить завершение сессии на сервере нельзя")
			}
			expectStatusHint(t, replay, http.StatusUnauthorized,
				". Подсказка: при выходе сессия должна инвалидироваться на сервере, а не только удаляться кука у клиента")
		})
	})

	t.Run("relogin", func(t *testing.T) {
		c := newChecker(t, relogin)
		c.Assert("status_200", "POST /auth/sign-in после выхода => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, relogin, http.StatusOK)
		})

		cMe := newChecker(t, meRelogin)
		cMe.Assert("me_200", "GET /user/me после повторного входа => HTTP статус код 200", func(t *testing.T) {
			expectStatusHint(t, meRelogin, http.StatusOK, sessionHint)
		})
	})
}
