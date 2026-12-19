package cloudfilestorage_test

// Группа leak: в ответах не должно быть корневой папки хранилища вида user-<число>-files.
// Число assert'ов: 3 (поля path и name, имена записей zip, тексты ошибок message).
//
// Группа должна идти после всех остальных: она проверяет JSON-ответы и имена записей zip,
// которые накопились за весь прогон (см. recordResult и recordZip).

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

var userFilesPattern = regexp.MustCompile(`user-\d+-files`)

// walkLeak обходит JSON и запоминает значения полей path, name и message, в которых есть user-<число>-files.
// В списке указывается и запрос, на который пришёл ответ.
func walkLeak(v any, req string, found map[string][]string) {
	switch x := v.(type) {
	case map[string]any:
		for key, val := range x {
			if s, ok := val.(string); ok && (key == "path" || key == "name" || key == "message") {
				if userFilesPattern.MatchString(s) {
					found[key] = append(found[key], fmt.Sprintf("поле %s = %q (ответ на %s)", key, s, req))
				}
			}
			walkLeak(val, req, found)
		}
	case []any:
		for _, item := range x {
			walkLeak(item, req, found)
		}
	}
}

// firstUnique возвращает до n разных значений из списка.
func firstUnique(list []string, n int) []string {
	seen := map[string]bool{}
	out := make([]string, 0, n)
	for _, s := range list {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= n {
			break
		}
	}
	return out
}

func leakGroup(t *testing.T) {
	collectMu.Lock()
	bodies := append([]collectedResponse(nil), collectedBodies...)
	zipNames := append([]collectedZipName(nil), collectedZipNames...)
	collectMu.Unlock()

	found := map[string][]string{}
	for _, item := range bodies {
		var v any
		if json.Unmarshal([]byte(item.body), &v) == nil {
			walkLeak(v, item.req, found)
		}
	}

	zipLeaks := make([]string, 0)
	for _, item := range zipNames {
		if userFilesPattern.MatchString(item.name) {
			zipLeaks = append(zipLeaks, fmt.Sprintf("запись zip %q (ответ на %s)", item.name, item.req))
		}
	}

	summary := fmt.Sprintf("Проверено JSON-ответов за прогон: %d, имён записей zip: %d", len(bodies), len(zipNames))
	c := newCheckerDumps(t, "", summary)

	c.Assert("path_fields", "Все JSON-ответы прогона => в полях path и name нет корневой папки хранилища вида user-<число>-files", func(t *testing.T) {
		leaks := append(append([]string(nil), found["path"]...), found["name"]...)
		if len(leaks) > 0 {
			t.Errorf("В ответах найдена корневая папка хранилища (всего %d значений). Где именно: %s. "+
				"В path и name не должно быть деталей хранилища: корень пользователя это пустой путь",
				len(leaks), strings.Join(firstUnique(leaks, 5), "; "))
		}
	})
	c.Assert("zip_entries", "Скачанные zip-архивы => в именах записей нет корневой папки хранилища вида user-<число>-files", func(t *testing.T) {
		if len(zipLeaks) > 0 {
			t.Errorf("В именах записей zip найдена корневая папка хранилища. Где именно: %s", strings.Join(firstUnique(zipLeaks, 5), "; "))
		}
	})
	c.Assert("error_messages", "Все JSON-ответы прогона => в текстах ошибок message нет корневой папки хранилища вида user-<число>-files", func(t *testing.T) {
		if len(found["message"]) > 0 {
			t.Errorf("В текстах ошибок найдена корневая папка хранилища. Где именно: %s", strings.Join(firstUnique(found["message"], 5), "; "))
		}
	})
}
