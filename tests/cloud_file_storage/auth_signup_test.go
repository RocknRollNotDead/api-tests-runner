package cloudfilestorage_test

// Группа sign-up: POST /auth/sign-up.
// Число assert'ов: 26 (успех 6, второй пользователь 1, дубликат 2, регистр username 2, валидация 2x4,
// битый JSON 2, короткий username 2, гонка 3).

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// Подсказка на случай, если регистрация тестового пользователя не прошла.
const credsHint = ". Подсказка: тест регистрирует пользователя с username вида autotest_ + 8 символов a-z0-9 " +
	"и паролем из 14 символов (заглавные и строчные буквы, цифры, без спецсимволов). " +
	"Если ваша валидация отвергает такие данные, регистрация не пройдёт и остальные проверки тоже будут падать"

// Подсказка на случай, если сессия после регистрации не работает.
const sessionHint = ". Подсказка: если запросы той же сессией после регистрации дают 401, проверьте, что кука сессии " +
	"выставляется и принимается клиентом (кука с флагом Secure при деплое по http не отправляется обратно)"

func signUpGroup(t *testing.T) {
	t.Run("success", signUpSuccess)
	t.Run("second_user", signUpSecondUser)
	t.Run("duplicate", signUpDuplicate)
	t.Run("case_sensitivity", signUpCaseSensitivity)
	t.Run("validation", signUpValidation)
	t.Run("invalid_json", signUpInvalidJSON)
	t.Run("short_username", signUpShortUsername)
	t.Run("race", signUpRace)
}

// Регистрация пользователя A. Клиент clientA после этого хранит его сессию для всех следующих групп.
func signUpSuccess(t *testing.T) {
	res := clientA.postJSON("/auth/sign-up", accA)
	c := newChecker(t, res)

	c.Assert("status_201", "POST /auth/sign-up => HTTP статус код 201", func(t *testing.T) {
		expectStatusHint(t, res, http.StatusCreated, credsHint)
	})
	c.Assert("content_type_json", "POST /auth/sign-up => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("body_username", "POST /auth/sign-up => Тело ответа JSON с полем username, равным отправленному", func(t *testing.T) {
		expectUsername(t, res, accA.Username)
	})
	c.Assert("cookie_set", "POST /auth/sign-up => В ответе выставляется кука (заголовок Set-Cookie), имя куки не проверяется", func(t *testing.T) {
		res.mustBeOK(t)
		if len(res.header.Values("Set-Cookie")) == 0 {
			t.Error("В ответе нет заголовка Set-Cookie: по ТЗ при регистрации пользователю сразу создаётся сессия и выставляется кука")
		}
	})

	// Сразу после регистрации тем же клиентом запрашиваем текущего пользователя.
	me := clientA.get("/user/me", nil)
	cMe := newChecker(t, me)

	cMe.Assert("me_200", "GET /user/me сразу после регистрации => HTTP статус код 200", func(t *testing.T) {
		expectStatusHint(t, me, http.StatusOK, sessionHint)
	})
	cMe.Assert("me_username", "GET /user/me сразу после регистрации => username совпадает с зарегистрированным", func(t *testing.T) {
		expectUsername(t, me, accA.Username)
	})
}

// Регистрация пользователя B: он нужен группам проверки изоляции.
func signUpSecondUser(t *testing.T) {
	res := clientB.postJSON("/auth/sign-up", accB)
	c := newChecker(t, res)

	c.Assert("status_201", "POST /auth/sign-up (второй пользователь) => HTTP статус код 201", func(t *testing.T) {
		expectStatusHint(t, res, http.StatusCreated, credsHint)
	})
}

// Повторная регистрация того же username. Используем свежего клиента без сессии.
func signUpDuplicate(t *testing.T) {
	res := newClient().postJSON("/auth/sign-up", accA)
	c := newChecker(t, res)

	c.Assert("status_409", "POST /auth/sign-up с занятым username => HTTP статус код 409", func(t *testing.T) {
		expectStatus(t, res, http.StatusConflict)
	})
	c.Assert("error_body", "POST /auth/sign-up с занятым username => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
		checkErrorBody(t, res)
	})
}

// Alice и alice это два разных пользователя (так ответил автор ТЗ).
func signUpCaseSensitivity(t *testing.T) {
	base := newAccount() // username уже в нижнем регистре
	lower := account{Username: strings.ToLower(base.Username), Password: base.Password}
	upper := account{Username: strings.ToUpper(base.Username), Password: base.Password}

	resLower := newClient().postJSON("/auth/sign-up", lower)
	resUpper := newClient().postJSON("/auth/sign-up", upper)

	cLower := newChecker(t, resLower)
	cLower.Assert("lower_201", "POST /auth/sign-up (username в нижнем регистре) => HTTP статус код 201", func(t *testing.T) {
		expectStatusHint(t, resLower, http.StatusCreated, credsHint)
	})

	cUpper := newChecker(t, resUpper)
	cUpper.Assert("upper_201", "POST /auth/sign-up (тот же username в верхнем регистре) => HTTP статус код 201, это другой пользователь", func(t *testing.T) {
		expectStatusHint(t, resUpper, http.StatusCreated,
			". Подсказка: по ТЗ Alice и alice это два разных пользователя, username сравнивается с учётом регистра")
	})
}

// Невалидные запросы: каждый обязан дать 400 и тело ошибки по ТЗ.
func signUpValidation(t *testing.T) {
	validPassword := newAccount().Password
	validUsername := newAccount().Username

	cases := []struct {
		name string
		body string
	}{
		{"empty_username", mustJSON(account{Username: "", Password: validPassword})},
		{"empty_password", mustJSON(account{Username: validUsername, Password: ""})},
		{"missing_fields", `{}`},
		{"empty_body", ``},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := newClient().postRaw("/auth/sign-up", "application/json", []byte(tc.body))
			c := newChecker(t, res)

			c.Assert("status_400", "POST /auth/sign-up ("+tc.name+") => HTTP статус код 400", func(t *testing.T) {
				expectStatus(t, res, http.StatusBadRequest)
			})
			c.Assert("error_body", "POST /auth/sign-up ("+tc.name+") => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
				checkErrorBody(t, res)
			})
		})
	}
}

// Битый JSON (синтаксически неверный JSON). ТЗ этот случай не описывает:
// любой 4xx считаем нормой (400, 415 и т.п.), 5xx не по ТЗ, но не ошибка.
func signUpInvalidJSON(t *testing.T) {
	res := newClient().postRaw("/auth/sign-up", "application/json", []byte(`{"username": "abc", `))
	c := newChecker(t, res)

	c.Soft().Assert("status", "POST /auth/sign-up с синтаксически неверным JSON => HTTP статус код 4xx (по ТЗ не описано)", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:      statusClass(4),
			tolerated: statusClass(5),
			passText:  "400 или другой код 4xx",
			note:      "ТЗ не описывает битый JSON, но лучше отвечать 400, а не падать с 5xx",
		})
	})
	c.Soft().Assert("error_body", "POST /auth/sign-up с синтаксически неверным JSON => Тело ответа JSON с полем message (если статус 400)", func(t *testing.T) {
		softErrorBody(t, res, http.StatusBadRequest)
	})
}

// Слишком короткий username: порог в ТЗ не задан, поэтому проверка мягкая.
func signUpShortUsername(t *testing.T) {
	body := account{Username: randomString(lowerAlnum, 1), Password: newAccount().Password}
	res := newClient().postJSON("/auth/sign-up", body)
	c := newChecker(t, res)

	c.Soft().Assert("status", "POST /auth/sign-up с username из 1 символа => HTTP статус код 400", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:        statusIn(http.StatusBadRequest),
			alternative: statusEither(statusClass(2), statusClass(4)),
			passText:    "400",
			note:        "минимальная длина username в ТЗ не задана: аккаунт создан или другой код 4xx",
		})
	})
	c.Soft().Assert("error_body", "POST /auth/sign-up с username из 1 символа => Тело ответа JSON с полем message (если статус 400)", func(t *testing.T) {
		softErrorBody(t, res, http.StatusBadRequest)
	})
}

// Гонка: 5 одновременных регистраций одного username. Должен быть ровно один 201, остальные 409.
func signUpRace(t *testing.T) {
	const parallel = 5
	raceAcc := newAccount()

	results := make([]*result, parallel)
	var wg sync.WaitGroup
	for i := 0; i < parallel; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = newClient().postJSON("/auth/sign-up", raceAcc)
		}(i)
	}
	wg.Wait()

	created, conflict, broken := 0, 0, 0
	summary := make([]string, 0, parallel)
	for _, r := range results {
		switch {
		case r.err != nil:
			broken++
			summary = append(summary, "ошибка: "+r.err.Error())
		case r.status == http.StatusCreated:
			created++
			summary = append(summary, "201")
		case r.status == http.StatusConflict:
			conflict++
			summary = append(summary, "409")
		case r.status >= 500:
			broken++
			summary = append(summary, fmt.Sprint(r.status))
		default:
			summary = append(summary, fmt.Sprint(r.status))
		}
	}
	text := strings.Join(summary, ", ")

	c := newCheckerDumps(t, results[0].reqDump, "Статусы пяти ответов: "+text+" (в запросе показан первый из пяти)")

	c.Assert("exactly_one_201", "5 параллельных POST /auth/sign-up одного username => ровно один ответ 201", func(t *testing.T) {
		if created != 1 {
			t.Errorf("Ожидался ровно один ответ 201, получено %d. Статусы: %s. "+
				"Подсказка: уникальность username должна гарантироваться на уровне БД (unique-индекс), а не только проверкой перед вставкой",
				created, text)
		}
	})
	c.Assert("others_409", "5 параллельных POST /auth/sign-up одного username => остальные четыре ответа 409", func(t *testing.T) {
		if conflict != parallel-1 {
			t.Errorf("Ожидалось %d ответов 409, получено %d. Статусы: %s", parallel-1, conflict, text)
		}
	})
	c.Assert("no_5xx", "5 параллельных POST /auth/sign-up одного username => ни одного 5xx и ни одной сетевой ошибки", func(t *testing.T) {
		if broken > 0 {
			t.Errorf("Получены ответы 5xx или ошибки запросов: %d из %d. Статусы: %s", broken, parallel, text)
		}
	})
}
