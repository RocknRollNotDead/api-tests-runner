package tennisscoreboard_test

// Группа race: параллельные запросы к одному матчу.
// Число assert'ов: 2.
//
// 20 одновременных очков первому игроку дают ровно 5 выигранных геймов (20 / 4). Если счёт матча
// обновляется без защиты от гонок (обычная HashMap, нет синхронизации), часть очков потеряется.

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func raceGroup(t *testing.T) {
	t.Run("parallel_points", raceParallelPoints)
}

func raceParallelPoints(t *testing.T) {
	const parallel = 20
	fx := startMatch()

	results := make([]*result, parallel)
	if fx.id == "" {
		for i := range results {
			results[i] = fx.missing()
		}
	} else {
		var wg sync.WaitGroup
		for i := 0; i < parallel; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = api.postJSON("/matches/"+fx.id+"/point", pointBody{Name: fx.first})
			}(i)
		}
		wg.Wait()
	}
	final := fx.get()

	ok, summary := 0, make([]string, 0, parallel)
	for _, r := range results {
		switch {
		case r.err != nil:
			summary = append(summary, "ошибка")
		case r.status == http.StatusOK:
			ok++
			summary = append(summary, "200")
		default:
			summary = append(summary, fmt.Sprint(r.status))
		}
	}
	text := strings.Join(summary, ", ")

	cAll := newCheckerDumps(t, results[0].reqDump, "Статусы двадцати ответов: "+text+" (в запросе показан первый из двадцати)")
	cAll.Assert("all_200", "20 параллельных POST /matches/{uuid}/point одного игрока => все ответы 200", func(t *testing.T) {
		results[0].mustBeOK(t)
		if ok != parallel {
			t.Errorf("Ожидались %d ответов 200, получено %d. Статусы: %s", parallel, ok, text)
		}
	})

	cFinal := newChecker(t, final)
	cFinal.Assert("no_lost_points", "GET /matches/{uuid} после 20 параллельных очков первого игрока => games 5:0, sets 0:0, points \"0\" и \"0\" (ни одно очко не потеряно)", func(t *testing.T) {
		s := mustScore(t, final)
		if *s.FirstPlayer.Games != 5 || *s.SecondPlayer.Games != 0 || *s.FirstPlayer.Sets != 0 ||
			pointsOf(s.FirstPlayer) != "0" || pointsOf(s.SecondPlayer) != "0" {
			t.Errorf("Ожидалось games 5:0, sets 0:0, points \"0\" и \"0\" (20 очков = 5 геймов). Получено: %s. "+
				"Подсказка: счёт текущего матча должен обновляться потокобезопасно (ConcurrentHashMap плюс синхронизация самого матча)", s)
		}
	})
}
