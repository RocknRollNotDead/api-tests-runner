package tennisscoreboard_test

// Группа points: POST /matches/{uuid}/point, счёт внутри одного гейма.
// Число assert'ов: 12 (последовательность очков 5, второй игрок 1, победа в гейме 2, ровно и преимущество 4).

import (
	"net/http"
	"testing"
)

func pointsGroup(t *testing.T) {
	t.Run("progression", pointsProgression)
	t.Run("second_player", pointsSecondPlayer)
	t.Run("game_win", pointsGameWin)
	t.Run("deuce", pointsDeuce)
}

// Очки в гейме идут 0, 15, 30, 40.
func pointsProgression(t *testing.T) {
	fx := startMatch()
	r1 := fx.point(fx.first)
	r2 := fx.point(fx.first)
	r3 := fx.point(fx.first)

	c1 := newChecker(t, r1)
	c1.Assert("status_200", "POST /matches/{uuid}/point => HTTP статус код 200", func(t *testing.T) {
		expectStatus(t, r1, http.StatusOK)
	})
	c1.Assert("content_type_json", "POST /matches/{uuid}/point => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, r1)
	})
	c1.Assert("first_point_15", "POST /matches/{uuid}/point (1-е очко первого игрока) => points \"15\" у первого игрока и \"0\" у второго", func(t *testing.T) {
		expectPoints(t, r1, "15", "0")
	})

	newChecker(t, r2).Assert("second_point_30", "POST /matches/{uuid}/point (2-е очко первого игрока) => points \"30\" и \"0\"", func(t *testing.T) {
		expectPoints(t, r2, "30", "0")
	})
	newChecker(t, r3).Assert("third_point_40", "POST /matches/{uuid}/point (3-е очко первого игрока) => points \"40\" и \"0\"", func(t *testing.T) {
		expectPoints(t, r3, "40", "0")
	})
}

// Очко второго игрока достаётся именно второму игроку, а не первому.
func pointsSecondPlayer(t *testing.T) {
	fx := startMatch()
	res := fx.point(fx.second)
	c := newChecker(t, res)

	c.Assert("second_player_15", "POST /matches/{uuid}/point (очко второго игрока) => points \"0\" у первого игрока и \"15\" у второго", func(t *testing.T) {
		expectPoints(t, res, "0", "15")
	})
}

// Выигрыш очка при счёте 40-0 завершает гейм: геймы растут, очки сбрасываются.
func pointsGameWin(t *testing.T) {
	fx := startMatch()
	fx.points(fx.first, 3)
	res := fx.point(fx.first) // 4-е очко: гейм выигран
	c := newChecker(t, res)

	c.Assert("games_1_0", "POST /matches/{uuid}/point (4-е очко первого игрока подряд) => games 1 у первого игрока и 0 у второго, sets 0", func(t *testing.T) {
		expectGamesSets(t, res, 1, 0, 0, 0)
	})
	c.Assert("points_reset", "POST /matches/{uuid}/point (4-е очко первого игрока подряд) => очки нового гейма сброшены: points \"0\" у обоих", func(t *testing.T) {
		expectPoints(t, res, "0", "0")
	})
}

// Равно (40-40) и преимущество (AD): гейм при 40-40 не заканчивается, нужен отрыв в 2 очка.
func pointsDeuce(t *testing.T) {
	fx := startMatch()
	var deuce *result
	for i := 0; i < 3; i++ {
		fx.point(fx.first)
		deuce = fx.point(fx.second) // 15-0, 15-15, 30-15, 30-30, 40-30, 40-40
	}
	advFirst := fx.point(fx.first)   // AD у первого
	backDeuce := fx.point(fx.second) // снова 40-40
	fx.point(fx.first)               // снова AD у первого
	gameWon := fx.point(fx.first)    // гейм у первого

	newChecker(t, deuce).Assert("deuce_40_40", "POST /matches/{uuid}/point (по три очка у каждого) => points \"40\" и \"40\", гейм не закончен", func(t *testing.T) {
		expectPoints(t, deuce, "40", "40")
		expectGamesSets(t, deuce, 0, 0, 0, 0)
	})
	newChecker(t, advFirst).Assert("advantage_first", "POST /matches/{uuid}/point (очко первого игрока при 40-40) => points \"AD\" у первого и \"40\" у второго", func(t *testing.T) {
		expectPoints(t, advFirst, "AD", "40")
	})
	newChecker(t, backDeuce).Assert("back_to_deuce", "POST /matches/{uuid}/point (очко второго игрока при AD у первого) => снова \"40\" и \"40\"", func(t *testing.T) {
		expectPoints(t, backDeuce, "40", "40")
	})
	newChecker(t, gameWon).Assert("game_after_advantage", "POST /matches/{uuid}/point (очко игрока с преимуществом) => гейм выигран: games 1:0, points \"0\" и \"0\"", func(t *testing.T) {
		expectGamesSets(t, gameWon, 1, 0, 0, 0)
		expectPoints(t, gameWon, "0", "0")
	})
}
