package cloudfilestorage_test

// Точка входа тестов CLOUD_FILE_STORAGE.
// Группы выполняются строго последовательно и в этом порядке: следующие группы используют
// пользователей A и B, которых регистрирует группа sign-up.

import "testing"

// Пользователи, общие для всех групп. Клиенты хранят сессии (cookiejar).
var (
	accA, accB       account
	clientA, clientB *client
)

// Создание данных не использует сеть, поэтому безопасно и в dry-run.
func init() {
	accA = newAccount()
	accB = newAccount()
	clientA = newClient()
	clientB = newClient()
}

// loginFixtures явно входит пользователями A и B (без проверок).
// Так остальные группы проверяют свою функциональность, даже если регистрация
// не создаёт сессию: об этом сообщит группа sign-up, а не десятки каскадных падений.
// Ошибки входа здесь не скрываются: группа sign-in проверяет вход отдельно,
// а при неудаче следующие запросы получат 401 и упадут с понятной подсказкой.
func loginFixtures() {
	clientA.postJSON("/auth/sign-in", accA)
	clientB.postJSON("/auth/sign-in", accB)
}

func TestMaster(t *testing.T) {
	deployIsReachable(t)

	t.Run("sign-up", signUpGroup)
	loginFixtures()
	t.Run("sign-in", signInGroup)
	t.Run("me", meGroup)
	t.Run("sign-out", signOutGroup)
	t.Run("unauth", unauthGroup)
	t.Run("directory", directoryGroup)
	t.Run("resource", resourceGroup)
	t.Run("upload", uploadGroup)
	t.Run("download", downloadGroup)
	t.Run("delete", deleteGroup)
	t.Run("move", moveGroup)
	t.Run("search", searchGroup)
	t.Run("isolation", isolationGroup)
	t.Run("frontend", frontendGroup)
	t.Run("leak", leakGroup) // всегда после остальных групп: проверяет ответы всего прогона

	cleanupTestData()
}
