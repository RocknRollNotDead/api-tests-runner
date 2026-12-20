package tennisscoreboard_test

// Матч-фикстура: создаёт матч и разыгрывает в нём очки. Вызовов Assert здесь нет.
//
// Фикстура не падает сама: если матч создать не удалось, все следующие запросы фикстуры
// возвращают результат «фикстуры нет», и проверки группы получают исход NOT_APPLICABLE.
// О самой проблеме сообщит группа create, а не десятки каскадных падений.

import (
	"errors"
	"fmt"
	"net/http"
)

// api это клиент для всех запросов тестов.
var api *client

func init() {
	api = newClient() // создание клиента не использует сеть, поэтому безопасно и в dry-run
}

type matchFixture struct {
	first, second string // имена игроков
	id            string // uuid матча; пустой, если создать матч не удалось
	createRes     *result

	// failed хранит первый неудачный ответ на очко: дальше запросы не отправляются,
	// чтобы не сыпать десятками одинаковых ошибок и не тратить время.
	failed *result
}

// startMatch создаёт матч с двумя случайными игроками.
func startMatch() *matchFixture {
	return startMatchWith(newPlayerName(), newPlayerName())
}

func startMatchWith(first, second string) *matchFixture {
	fx := &matchFixture{first: first, second: second}
	fx.createRes = api.postJSON("/matches", createBody{FirstPlayerName: first, SecondPlayerName: second})

	if fx.createRes.err == nil && fx.createRes.status == http.StatusCreated {
		if obj, err := fx.createRes.jsonObject(); err == nil {
			if id, ok := obj["id"].(string); ok && uuidRe.MatchString(id) {
				fx.id = id
			}
		}
	}
	return fx
}

// missing возвращает результат «матча нет» для запросов фикстуры без матча.
func (fx *matchFixture) missing() *result {
	return &result{
		header:         http.Header{},
		fixtureMissing: true,
		err: errors.New("не удалось создать матч для этой проверки (POST /matches не вернул 201 и корректный id). " +
			"Причина видна в группе create"),
	}
}

// get запрашивает счёт: GET /matches/{uuid}.
func (fx *matchFixture) get() *result {
	if fx.id == "" {
		return fx.missing()
	}
	return api.get("/matches/"+fx.id, nil)
}

// point начисляет очко игроку с именем name: POST /matches/{uuid}/point.
func (fx *matchFixture) point(name string) *result {
	if fx.id == "" {
		return fx.missing()
	}
	if fx.failed != nil {
		return fx.failed
	}
	r := api.postJSON("/matches/"+fx.id+"/point", pointBody{Name: name})
	if r.err != nil || r.status != http.StatusOK {
		fx.failed = r
	}
	return r
}

// points начисляет n очков подряд игроку name и возвращает ответ на последнее из них.
func (fx *matchFixture) points(name string, n int) *result {
	var r *result
	for i := 0; i < n; i++ {
		r = fx.point(name)
		if fx.failed != nil {
			return r
		}
	}
	return r
}

// game разыгрывает гейм «всухую» (4 очка подряд) в пользу name. Вызывать при счёте 0-0 в гейме.
func (fx *matchFixture) game(name string) *result {
	return fx.points(name, 4)
}

// set разыгрывает сет 6-0 в пользу name (24 очка). Вызывать в начале сета.
func (fx *matchFixture) set(name string) *result {
	return fx.points(name, 24)
}

// toFiveFive доводит текущий сет до счёта 5-5 по геймам: игроки по очереди выигрывают геймы (40 очков).
func (fx *matchFixture) toFiveFive() *result {
	var r *result
	for i := 0; i < 5; i++ {
		fx.game(fx.first)
		r = fx.game(fx.second)
	}
	return r
}

// win разыгрывает весь матч 6-0, 6-0 в пользу name (48 очков).
func (fx *matchFixture) win(name string) *result {
	fx.set(name)
	return fx.set(name)
}

func (fx *matchFixture) String() string {
	return fmt.Sprintf("матч %s (%s против %s)", fx.id, fx.first, fx.second)
}
