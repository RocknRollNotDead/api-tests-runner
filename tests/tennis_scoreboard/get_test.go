package tennisscoreboard_test

// Группа get: GET /matches/{uuid}.
// Число assert'ов: 7 (начальный счёт 5, согласованность с POST /point 2).

import (
	"net/http"
	"testing"
)

func getGroup(t *testing.T) {
	t.Run("initial", getInitial)
	t.Run("consistency", getConsistency)
}

// Только что созданный матч: счёт 0-0, победителя нет, тай-брейка нет.
func getInitial(t *testing.T) {
	fx := startMatch()
	res := fx.get()
	c := newChecker(t, res)

	c.Assert("status_200", "GET /matches/{uuid} => HTTP статус код 200", func(t *testing.T) {
		expectStatus(t, res, http.StatusOK)
	})
	c.Assert("content_type_json", "GET /matches/{uuid} => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("player_names", "GET /matches/{uuid} => firstPlayer.name и secondPlayer.name равны именам из запроса создания матча", func(t *testing.T) {
		s := mustScore(t, res)
		if *s.FirstPlayer.Name != fx.first || *s.SecondPlayer.Name != fx.second {
			t.Errorf("Ожидались имена игроков %q и %q (в порядке из запроса создания). Получено: %q и %q",
				fx.first, fx.second, *s.FirstPlayer.Name, *s.SecondPlayer.Name)
		}
	})
	c.Assert("zero_score", "GET /matches/{uuid} => счёт нового матча: points \"0\", games 0, sets 0 у обоих игроков", func(t *testing.T) {
		expectPoints(t, res, "0", "0")
		expectGamesSets(t, res, 0, 0, 0, 0)
	})
	c.Assert("no_winner_no_tiebreak", "GET /matches/{uuid} => winnerName и tieBreakPoints равны null (или отсутствуют)", func(t *testing.T) {
		expectNoWinner(t, res)
		expectNoTieBreak(t, res)
	})
}

// Счёт из GET должен совпадать с ответом на последнее очко: состояние матча хранится на сервере.
func getConsistency(t *testing.T) {
	fx := startMatch()
	fx.point(fx.first)
	fx.point(fx.second)
	last := fx.point(fx.first) // 30:15
	res := fx.get()
	c := newChecker(t, res)

	c.Assert("status_200", "GET /matches/{uuid} после начисления очков => HTTP статус код 200", func(t *testing.T) {
		expectStatus(t, res, http.StatusOK)
	})
	c.Assert("same_as_point", "GET /matches/{uuid} после трёх очков (первый, второй, первый) => points \"30\" и \"15\", совпадает с ответом POST /matches/{uuid}/point", func(t *testing.T) {
		expectPoints(t, last, "30", "15")
		expectPoints(t, res, "30", "15")
	})
}
