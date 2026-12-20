package cloudfilestorage_test

// Операции с ресурсами, общие для нескольких групп: информация о ресурсе, скачивание,
// сравнение содержимого. Вызовов Assert здесь нет.

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// info возвращает информацию о ресурсе: GET /resource?path=...
func (cl *client) info(path string) *result {
	return cl.get("/resource", pathQ("path", path))
}

// download скачивает ресурс: GET /resource/download?path=...
func (cl *client) download(path string) *result {
	return cl.get("/resource/download", pathQ("path", path))
}

// mustInfo проверяет, что ответ 200, и возвращает объект ресурса. Вызывать внутри assert.
func mustInfo(t *testing.T, r *result) resourceObj {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusOK {
		t.Fatalf("Ожидался статус код 200, получен %d%s", r.status, statusHint(r))
	}
	return mustResource(t, r)
}

// expectDownloadEquals проверяет, что скачанные байты совпадают с ожидаемыми. Вызывать внутри assert.
func expectDownloadEquals(t *testing.T, r *result, want []byte) {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusOK {
		t.Fatalf("Ожидался статус код 200 при скачивании, получен %d%s", r.status, statusHint(r))
	}
	if !bytes.Equal(r.body, want) {
		t.Errorf("Содержимое скачанного файла не совпадает с загруженным: ожидалось %d байт (sha256 %s), получено %d байт (sha256 %s)",
			len(want), sha256Hex(want), len(r.body), sha256Hex(r.body))
	}
}

// joinDumps склеивает дампы нескольких запросов для checker'а, у которого проверка опирается на несколько ответов.
func joinDumps(results ...*result) (string, string) {
	reqs := make([]string, 0, len(results))
	resps := make([]string, 0, len(results))
	for _, r := range results {
		reqs = append(reqs, r.reqDump)
		resps = append(resps, r.respDump)
	}
	const sep = "\n--- следующий запрос ---\n"
	return strings.Join(reqs, sep), strings.Join(resps, sep)
}

// uploadFieldHint возвращает подсказку про имя multipart-поля, если загрузка отклонена как 400.
func uploadFieldHint(r *result) string {
	if r != nil && r.status == http.StatusBadRequest {
		return fmt.Sprintf(". Подсказка: тест отправляет файл в multipart-поле %q (флаг -upload-field). Если приложение ждёт другое имя поля, укажите его при запуске", *uploadField)
	}
	return ""
}
