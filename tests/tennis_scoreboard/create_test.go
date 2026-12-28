package tennisscoreboard_test

// Группа create: POST /matches.
// Число assert'ов: 11 (успех 3, одинаковые имена 2, валидация 4, слишком длинное имя 1, битый JSON 1).

import (
	"net/http"
	"strings"
	"testing"
)

func createGroup(t *testing.T) {
	t.Run("success", createSuccess)
	t.Run("same_names", createSameNames)
	t.Run("validation", createValidation)
	t.Run("too_long_name", createTooLongName)
	t.Run("invalid_json", createInvalidJSON)
}

func createSuccess(t *testing.T) {
	res := api.postJSON("/matches.html", createBody{FirstPlayerName: newPlayerName(), SecondPlayerName: newPlayerName()})
	c := newChecker(t, res)

	c.Assert("status_201", "POST /matches => HTTP статус код 201", func(t *testing.T) {
		expectStatus(t, res, http.StatusCreated)
	})
	c.Assert("content_type_json", "POST /matches => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("body_id_uuid", "POST /matches => Тело ответа JSON с полем id, это строка в формате UUID", func(t *testing.T) {
		res.mustBeOK(t)
		obj, err := res.jsonObject()
		if err != nil {
			t.Fatal(err)
		}
		id, ok := obj["id"].(string)
		if !ok {
			t.Fatalf("Поле `id` отсутствует или не является строкой: %v", obj["id"])
		}
		if !uuidRe.MatchString(id) {
			t.Errorf("Поле `id` не является UUID: %q", id)
		}
	})
}

// Имена игроков не могут совпадать: пример ошибки из ТЗ.
func createSameNames(t *testing.T) {
	name := newPlayerName()
	res := api.postJSON("/matches.html", createBody{FirstPlayerName: name, SecondPlayerName: name})
	c := newChecker(t, res)

	c.Assert("status_400", "POST /matches с одинаковыми именами игроков => HTTP статус код 400", func(t *testing.T) {
		expectStatus(t, res, http.StatusBadRequest)
	})
	c.Assert("error_body", "POST /matches с одинаковыми именами игроков => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
		checkErrorBody(t, res)
	})
}

// Невалидные запросы: каждый обязан дать 400.
func createValidation(t *testing.T) {
	valid := newPlayerName()

	cases := []struct {
		name string
		body string
	}{
		{"empty_first_name", mustJSON(createBody{FirstPlayerName: "", SecondPlayerName: valid})},
		{"empty_second_name", mustJSON(createBody{FirstPlayerName: valid, SecondPlayerName: ""})},
		{"missing_first_name", `{"secondPlayerName": "` + valid + `"}`},
		{"missing_second_name", `{"firstPlayerName": "` + valid + `"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := api.postRaw("/matches.html", "application/json", []byte(tc.body))
			c := newChecker(t, res)

			c.Assert("status_400", "POST /matches ("+tc.name+") => HTTP статус код 400", func(t *testing.T) {
				expectStatus(t, res, http.StatusBadRequest)
			})
		})
	}
}

// Слишком длинное имя: максимальная длина в ТЗ не задана, поэтому проверка мягкая.
// Главное, чтобы приложение не упало с 500 на ограничении длины колонки в БД.
func createTooLongName(t *testing.T) {
	long := strings.Repeat("A", 1000)
	res := api.postJSON("/matches.html", createBody{FirstPlayerName: long, SecondPlayerName: newPlayerName()})
	c := newChecker(t, res)

	c.Soft().Assert("status", "POST /matches с именем игрока из 1000 символов => HTTP статус код 400", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:        statusIn(http.StatusBadRequest),
			alternative: statusClass(4),
			tolerated:   statusClass(2),
			passText:    "400",
			note:        "максимальная длина имени в ТЗ не задана: другой код 4xx или принятое имя не ошибка, а вот 5xx ошибка",
		})
	})
}

// Битый JSON: обязателен ответ 4xx, любой 5xx это ошибка.
// Текст ошибки не проверяется: фронтенд не может отправить битый JSON.
func createInvalidJSON(t *testing.T) {
	res := api.postRaw("/matches.html", "application/json", []byte(`{"firstPlayerName": "abc", `))
	c := newChecker(t, res)

	c.Assert("status", "POST /matches с синтаксически неверным JSON => HTTP статус код 4xx", func(t *testing.T) {
		res.mustBeOK(t)
		if res.status/100 != 4 {
			t.Errorf("Ожидался статус код 4xx, получен %d%s. Невалидный JSON от клиента не должен приводить к ошибке сервера", res.status, statusHint(res))
		}
	})
}
