package cloudfilestorage_test

// Очистка тестовых данных в конце прогона. Проверок здесь нет, ошибки удаления игнорируются.
// Пользователей удалить нельзя, остаются только их аккаунты.
//
// Флаг -keep-data оставляет данные в хранилище (полезно при отладке на своём приложении).

import (
	"flag"
	"sync"

	"github.com/zhukovsd/roadmap-projects-api-test-runner/tests"
)

var keepData = flag.Bool(
	"keep-data",
	false,
	"Не удалять тестовые файлы и папки в конце прогона (только для отладки, раннер этот флаг не передаёт)",
)

var (
	foldersMu      sync.Mutex
	createdFolders []string
)

// trackFolder запоминает папку группы, чтобы удалить её в конце.
func trackFolder(path string) {
	foldersMu.Lock()
	createdFolders = append(createdFolders, path)
	foldersMu.Unlock()
}

// cleanupTestData удаляет все папки групп пользователя A и папки shared/ обоих пользователей.
func cleanupTestData() {
	if tests.IsDryRun() || *keepData {
		return
	}

	foldersMu.Lock()
	folders := append([]string(nil), createdFolders...)
	foldersMu.Unlock()

	for _, f := range folders {
		clientA.del("/resource", pathQ("path", f))
	}
	clientA.del("/resource", pathQ("path", "shared/"))
	clientB.del("/resource", pathQ("path", "shared/"))
}
