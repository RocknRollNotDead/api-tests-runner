package tennisscoreboard_test

// Точка входа тестов TENNIS_SCOREBOARD.
// Группы выполняются последовательно. Каждая группа сама создаёт матчи, которые ей нужны,
// поэтому порядок групп не важен для результата. Только проверка списка завершённых матчей
// (list) самая долгая: она разыгрывает два матча до конца.

import "testing"

func TestMaster(t *testing.T) {
	deployIsReachable(t)

	t.Run("create", createGroup)
	t.Run("get", getGroup)
	t.Run("points", pointsGroup)
	t.Run("sets", setsGroup)
	t.Run("tiebreak", tieBreakGroup)
	t.Run("errors", errorsGroup)
	t.Run("race", raceGroup)
	t.Run("list", listGroup)
	t.Run("frontend", frontendGroup)
}
