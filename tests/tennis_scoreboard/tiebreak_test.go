package tennisscoreboard_test

// Группа tiebreak: тай-брейк при счёте 6-6 по геймам (до 7 очков с отрывом в 2).
// Число assert'ов: 7.

import "testing"

func tieBreakGroup(t *testing.T) {
	t.Run("flow", tieBreakFlow)
}

// Доводим сет до 6-6, играем тай-брейк до 6-6 по очкам, проверяем, что при 7-6 он не заканчивается,
// и заканчивается при 8-6.
func tieBreakFlow(t *testing.T) {
	fx := startMatch()
	fx.toFiveFive()
	fx.game(fx.first)
	sixSix := fx.game(fx.second) // 6-6 по геймам, дальше тай-брейк

	firstPoint := fx.point(fx.first) // тай-брейк 1:0
	for i := 0; i < 5; i++ {
		fx.point(fx.second)
		fx.point(fx.first) // 2:1, 3:2, 4:3, 5:4, 6:5
	}
	tbSixSix := fx.point(fx.second) // 6:6
	sevenSix := fx.point(fx.first)  // 7:6, тай-брейк продолжается
	won := fx.point(fx.first)       // 8:6, сет выигран

	newChecker(t, sixSix).Assert("six_six_games", "POST /matches/{uuid}/point (счёт по геймам 6:6) => games 6:6, sets 0:0, сет не закончен", func(t *testing.T) {
		expectGamesSets(t, sixSix, 6, 6, 0, 0)
	})

	cFirst := newChecker(t, firstPoint)
	cFirst.Assert("first_point_counts", "POST /matches/{uuid}/point (первое очко первого игрока в тай-брейке) => tieBreakPoints 1:0, games остаются 6:6", func(t *testing.T) {
		expectTieBreak(t, firstPoint, 1, 0)
		expectGamesSets(t, firstPoint, 6, 6, 0, 0)
	})
	cFirst.Assert("points_null", "POST /matches/{uuid}/point (в тай-брейке) => поле points равно null (или отсутствует)", func(t *testing.T) {
		expectNoGamePoints(t, firstPoint)
	})

	newChecker(t, tbSixSix).Assert("tiebreak_six_six", "POST /matches/{uuid}/point (по 6 очков у каждого в тай-брейке) => tieBreakPoints 6:6", func(t *testing.T) {
		expectTieBreak(t, tbSixSix, 6, 6)
	})
	newChecker(t, sevenSix).Assert("tiebreak_seven_six_continues", "POST /matches/{uuid}/point (7:6 в тай-брейке) => тай-брейк продолжается: tieBreakPoints 7:6, sets 0:0, нужен отрыв в 2 очка", func(t *testing.T) {
		expectTieBreak(t, sevenSix, 7, 6)
		expectGamesSets(t, sevenSix, 6, 6, 0, 0)
	})

	cWon := newChecker(t, won)
	cWon.Assert("tiebreak_set_won", "POST /matches/{uuid}/point (8:6 в тай-брейке) => сет выигран: sets 1:0, games сброшены на 0:0", func(t *testing.T) {
		expectGamesSets(t, won, 0, 0, 1, 0)
	})
	cWon.Assert("tiebreak_cleared", "POST /matches/{uuid}/point (после тай-брейка) => tieBreakPoints равны null, points нового гейма \"0\" и \"0\"", func(t *testing.T) {
		expectNoTieBreak(t, won)
		expectPoints(t, won, "0", "0")
	})
}
