package tennisscoreboard_test

// Группа sets: сеты и победа в матче (до двух выигранных сетов, best of 3).
// Число assert'ов: 7 (сет 6-0 и победа в матче 5, правило «больше-меньше» 7-5 2).

import "testing"

func setsGroup(t *testing.T) {
	t.Run("six_zero_and_match", setsSixZeroAndMatch)
	t.Run("seven_five", setsSevenFive)
}

// Первый игрок выигрывает все геймы: сначала 5-0 (сет идёт), потом 6-0 (сет выигран),
// затем второй сет и победа в матче.
func setsSixZeroAndMatch(t *testing.T) {
	fx := startMatch()

	fx.points(fx.first, 19)
	fiveZero := fx.point(fx.first) // 20-е очко: пять геймов выиграно, счёт 5-0
	fx.points(fx.first, 3)
	setWon := fx.point(fx.first) // 24-е очко: шестой гейм, сет выигран
	secondSet := fx.set(fx.first)

	newChecker(t, fiveZero).Assert("five_zero_set_continues", "POST /matches/{uuid}/point (пять геймов подряд у первого игрока) => games 5:0, sets 0:0, сет ещё не выигран", func(t *testing.T) {
		expectGamesSets(t, fiveZero, 5, 0, 0, 0)
	})

	cSet := newChecker(t, setWon)
	cSet.Assert("set_won", "POST /matches/{uuid}/point (шестой гейм подряд у первого игрока) => sets 1:0, games сброшены на 0:0", func(t *testing.T) {
		expectGamesSets(t, setWon, 0, 0, 1, 0)
	})
	cSet.Assert("no_winner_after_first_set", "POST /matches/{uuid}/point (выигран первый сет) => winnerName равен null: матч идёт до двух сетов", func(t *testing.T) {
		expectNoWinner(t, setWon)
	})

	cMatch := newChecker(t, secondSet)
	cMatch.Assert("match_winner", "POST /matches/{uuid}/point (выигран второй сет) => winnerName равен имени первого игрока", func(t *testing.T) {
		expectWinner(t, secondSet, fx.first)
	})
	cMatch.Assert("match_sets_2_0", "POST /matches/{uuid}/point (выигран второй сет) => sets 2:0", func(t *testing.T) {
		expectGamesSets(t, secondSet, 0, 0, 2, 0)
	})
}

// Правило «больше-меньше»: при счёте 6-5 по геймам сет не заканчивается, он заканчивается при 7-5.
func setsSevenFive(t *testing.T) {
	fx := startMatch()
	fx.toFiveFive()
	sixFive := fx.game(fx.first)
	sevenFive := fx.game(fx.first)

	newChecker(t, sixFive).Assert("six_five_continues", "POST /matches/{uuid}/point (счёт по геймам 6:5) => games 6:5, sets 0:0, сет не закончен", func(t *testing.T) {
		expectGamesSets(t, sixFive, 6, 5, 0, 0)
	})
	newChecker(t, sevenFive).Assert("seven_five_set_won", "POST /matches/{uuid}/point (счёт по геймам 7:5) => сет выигран: sets 1:0, games 0:0", func(t *testing.T) {
		expectGamesSets(t, sevenFive, 0, 0, 1, 0)
	})
}
