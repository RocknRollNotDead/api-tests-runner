package tennisscoreboard_test

// Группа errors: ошибочные запросы к POST /matches/{uuid}/point и GET /matches/{uuid}.
// Число assert'ов: 7 (несуществующий матч 4, чужое имя игрока 1, битый JSON 1, некорректный uuid 1).

import (
	"net/http"
	"testing"
)

func errorsGroup(t *testing.T) {
	t.Run("point_unknown_match", errorsPointUnknownMatch)
	t.Run("get_unknown_match", errorsGetUnknownMatch)
	t.Run("point_unknown_player", errorsPointUnknownPlayer)
	t.Run("point_invalid_json", errorsPointInvalidJSON)
	t.Run("get_malformed_uuid", errorsGetMalformedUUID)
}

// Матч с таким uuid не найден: 404 и тело ошибки по ТЗ.
func errorsPointUnknownMatch(t *testing.T) {
	res := api.postJSON("/matches/"+randomUUID()+"/point", pointBody{Name: newPlayerName()})
	c := newChecker(t, res)

	c.Assert("status_404", "POST /matches/{uuid}/point с несуществующим uuid => HTTP статус код 404", func(t *testing.T) {
		expectStatus(t, res, http.StatusNotFound)
	})
	c.Assert("error_body", "POST /matches/{uuid}/point с несуществующим uuid => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
		checkErrorBody(t, res)
	})
}

func errorsGetUnknownMatch(t *testing.T) {
	res := api.get("/matches/"+randomUUID(), nil)
	c := newChecker(t, res)

	c.Assert("status_404", "GET /matches/{uuid} с несуществующим uuid => HTTP статус код 404", func(t *testing.T) {
		expectStatus(t, res, http.StatusNotFound)
	})
	c.Assert("error_body", "GET /matches/{uuid} с несуществующим uuid => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
		checkErrorBody(t, res)
	})
}

// Очко игроку, которого нет в матче: ТЗ код не называет, поэтому проверка мягкая.
// Ошибкой считаем только случай, когда сервер принял очко (2xx) или упал (5xx).
func errorsPointUnknownPlayer(t *testing.T) {
	fx := startMatch()
	var res *result
	if fx.id == "" {
		res = fx.missing()
	} else {
		res = api.postJSON("/matches/"+fx.id+"/point", pointBody{Name: newPlayerName()})
	}
	c := newChecker(t, res)

	c.Soft().Assert("status", "POST /matches/{uuid}/point с именем игрока, которого нет в матче => HTTP статус код 400", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:        statusIn(http.StatusBadRequest),
			alternative: statusIn(http.StatusNotFound, http.StatusUnprocessableEntity),
			passText:    "400",
			note:        "ТЗ не задаёт код для этого случая: 404 и 422 тоже логичны, но очко чужому игроку принимать нельзя",
		})
	})
}

// Битый JSON в запросе начисления очка: 4xx, любой 5xx это ошибка.
func errorsPointInvalidJSON(t *testing.T) {
	fx := startMatch()
	var res *result
	if fx.id == "" {
		res = fx.missing()
	} else {
		res = api.postRaw("/matches/"+fx.id+"/point", "application/json", []byte(`{"name": `))
	}
	c := newChecker(t, res)

	c.Assert("status", "POST /matches/{uuid}/point с синтаксически неверным JSON => HTTP статус код 4xx", func(t *testing.T) {
		expect4xx(t, res)
	})
}

// uuid неправильного формата: ТЗ код не называет. Основной вариант 404, 400 тоже допустим, 500 ошибка.
func errorsGetMalformedUUID(t *testing.T) {
	res := api.get("/matches/not-a-uuid", nil)
	c := newChecker(t, res)

	c.Soft().Assert("status", "GET /matches/not-a-uuid => HTTP статус код 404", func(t *testing.T) {
		applyStatusRule(t, res, statusRule{
			pass:        statusIn(http.StatusNotFound),
			alternative: statusIn(http.StatusBadRequest),
			passText:    "404",
			note:        "ТЗ не задаёт код для uuid неправильного формата: 400 тоже логичен, а вот 5xx ошибка",
		})
	})
}
