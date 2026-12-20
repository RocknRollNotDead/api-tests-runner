package tennisscoreboard_test

// Группа list: GET /matches (завершённые матчи, фильтр player_name, параметр page).
// Число assert'ов: 9 (формат ответа 3, фильтр по игроку 4, игрок без матчей 1, незавершённый матч 1).
//
// Группа разыгрывает до конца два матча с общим игроком X:
//   - X (первый) против Y (второй), побеждает Y: проверяем, что победитель сохраняется верно, а не «всегда первый»;
//   - X (первый) против Z (второй), побеждает X: игрок X уже есть в БД, а имена игроков уникальны,
//     поэтому приложение обязано переиспользовать запись игрока, а не пытаться вставить дубль.
// Третий матч (W1 против W2) остаётся незавершённым: в списке завершённых его быть не должно.

import (
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"testing"
)

func listGroup(t *testing.T) {
	x, y, z := newPlayerName(), newPlayerName(), newPlayerName()
	w1, w2 := newPlayerName(), newPlayerName()

	fxXY := startMatchWith(x, y)
	fxXZ := startMatchWith(x, z)
	fxW := startMatchWith(w1, w2)

	// Матчи независимы, поэтому разыгрываем их параллельно: так группа заканчивается быстрее.
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); fxXY.win(y) }()
	go func() { defer wg.Done(); fxXZ.win(x) }()
	go func() { defer wg.Done(); fxW.points(w1, 2) }()
	wg.Wait()

	// Если матчи не удалось создать или доиграть, список проверять бессмысленно.
	finished := fxXY.id != "" && fxXZ.id != "" && fxXY.failed == nil && fxXZ.failed == nil

	t.Run("format", func(t *testing.T) { listFormat(t) })
	t.Run("filter_by_player", func(t *testing.T) { listFilterByPlayer(t, x, y, z, finished) })
	t.Run("filter_unknown_player", func(t *testing.T) { listFilterUnknownPlayer(t) })
	t.Run("unfinished_not_listed", func(t *testing.T) { listUnfinishedNotListed(t, w1, fxW) })
}

// listItem это один завершённый матч в списке.
type listItem struct {
	First  string
	Second string
	Winner string
}

// listPage это разобранный ответ GET /matches.
type listPage struct {
	Items []listItem
}

func listQuery(playerName string, page string) url.Values {
	q := url.Values{}
	if playerName != "" {
		q.Set("player_name", playerName)
	}
	if page != "" {
		q.Set("page", page)
	}
	return q
}

// parseList разбирает ответ: JSON-объект с полями matches (массив), currentPage и totalPages (числа).
// Вызывать внутри assert. При несоответствии формату assert прерывается.
func parseList(t *testing.T, r *result) listPage {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusOK {
		t.Fatalf("Ожидался статус код 200, получен %d%s", r.status, statusHint(r))
	}
	obj, err := r.jsonObject()
	if err != nil {
		t.Fatal(err)
	}

	arr, ok := obj["matches"].([]any)
	if !ok {
		t.Fatalf("Поле `matches` отсутствует или не является массивом: %v", obj["matches"])
	}
	for _, field := range []string{"currentPage", "totalPages"} {
		if _, ok := obj[field].(float64); !ok {
			t.Fatalf("Поле `%s` отсутствует или не является числом: %v", field, obj[field])
		}
	}

	page := listPage{Items: make([]listItem, 0, len(arr))}
	for i, raw := range arr {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("Элемент matches[%d] не является JSON-объектом", i)
		}
		item := listItem{}
		for field, dst := range map[string]*string{
			"firstPlayerName":  &item.First,
			"secondPlayerName": &item.Second,
			"winnerName":       &item.Winner,
		} {
			s, ok := m[field].(string)
			if !ok {
				t.Fatalf("В matches[%d] поле `%s` отсутствует или не является строкой: %v", i, field, m[field])
			}
			*dst = s
		}
		page.Items = append(page.Items, item)
	}
	return page
}

func describeItems(items []listItem) string {
	if len(items) == 0 {
		return "[]"
	}
	s := ""
	for _, it := range items {
		s += fmt.Sprintf("{%q против %q, победитель %q} ", it.First, it.Second, it.Winner)
	}
	return s
}

// Формат ответа списка: matches, currentPage, totalPages.
func listFormat(t *testing.T) {
	res := api.get("/matches", nil)
	c := newChecker(t, res)

	c.Assert("status_200", "GET /matches => HTTP статус код 200", func(t *testing.T) {
		expectStatus(t, res, http.StatusOK)
	})
	c.Assert("content_type_json", "GET /matches => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
		expectJSONContentType(t, res)
	})
	c.Assert("body_format", "GET /matches => Тело ответа JSON: matches (массив объектов с firstPlayerName, secondPlayerName, winnerName), currentPage и totalPages (числа)", func(t *testing.T) {
		parseList(t, res)
	})
}

// Фильтр player_name возвращает только завершённые матчи этого игрока.
func listFilterByPlayer(t *testing.T, x, y, z string, finished bool) {
	resX := api.get("/matches", listQuery(x, ""))
	resY := api.get("/matches", listQuery(y, ""))
	resPage := api.get("/matches", listQuery(x, "1"))

	cX := newChecker(t, resX)
	cX.Assert("finished_matches_listed", "GET /matches?player_name=X => в списке ровно два завершённых матча игрока X (с Y и с Z)", func(t *testing.T) {
		if !finished {
			skipNotApplicable(t, "не удалось создать и доиграть матчи для этой проверки: причина видна в группах create и points")
		}
		page := parseList(t, resX)
		if len(page.Items) != 2 {
			t.Fatalf("Ожидалось 2 матча игрока %q, получено %d: %s", x, len(page.Items), describeItems(page.Items))
		}
	})
	cX.Assert("winner_is_saved", "GET /matches?player_name=X => матч X против Y выиграл Y, матч X против Z выиграл X, имена в порядке создания матча", func(t *testing.T) {
		if !finished {
			skipNotApplicable(t, "не удалось создать и доиграть матчи для этой проверки: причина видна в группах create и points")
		}
		page := parseList(t, resX)
		want := map[listItem]bool{
			{First: x, Second: y, Winner: y}: false,
			{First: x, Second: z, Winner: x}: false,
		}
		for _, it := range page.Items {
			if _, expected := want[it]; expected {
				want[it] = true
			}
		}
		for it, found := range want {
			if !found {
				t.Errorf("В списке нет матча {%q против %q, победитель %q}. Получено: %s",
					it.First, it.Second, it.Winner, describeItems(page.Items))
			}
		}
	})

	newChecker(t, resY).Assert("filter_excludes_others", "GET /matches?player_name=Y => в списке только матч с участием Y (X против Y), матчи других игроков отфильтрованы", func(t *testing.T) {
		if !finished {
			skipNotApplicable(t, "не удалось создать и доиграть матчи для этой проверки: причина видна в группах create и points")
		}
		page := parseList(t, resY)
		if len(page.Items) != 1 || page.Items[0].First != x || page.Items[0].Second != y {
			t.Errorf("Ожидался один матч {%q против %q}. Получено: %s", x, y, describeItems(page.Items))
		}
	})

	newChecker(t, resPage).Assert("page_param", "GET /matches?player_name=X&page=1 => HTTP статус код 200 и тот же формат ответа (matches, currentPage, totalPages)", func(t *testing.T) {
		parseList(t, resPage)
	})
}

// Игрока с таким именем нет: пустой список, а не ошибка.
func listFilterUnknownPlayer(t *testing.T) {
	res := api.get("/matches", listQuery(newPlayerName(), ""))
	c := newChecker(t, res)

	c.Assert("empty_list", "GET /matches?player_name=<несуществующее имя> => HTTP статус код 200 и пустой массив matches", func(t *testing.T) {
		page := parseList(t, res)
		if len(page.Items) != 0 {
			t.Errorf("Ожидался пустой список, получено: %s", describeItems(page.Items))
		}
	})
}

// Незавершённый матч в список завершённых не попадает: в БД сохраняются только доигранные матчи.
func listUnfinishedNotListed(t *testing.T, w1 string, fx *matchFixture) {
	res := api.get("/matches", listQuery(w1, ""))
	c := newChecker(t, res)

	c.Assert("unfinished_not_listed", "GET /matches?player_name=W (игрок идущего матча) => идущий матч в списке завершённых отсутствует", func(t *testing.T) {
		if fx.id == "" || fx.failed != nil {
			skipNotApplicable(t, "не удалось создать матч или начислить в нём очки: причина видна в группах create и points")
		}
		page := parseList(t, res)
		if len(page.Items) != 0 {
			t.Errorf("Матч ещё идёт, но попал в список завершённых: %s", describeItems(page.Items))
		}
	})
}
