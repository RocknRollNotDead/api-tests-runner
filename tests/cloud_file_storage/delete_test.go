package cloudfilestorage_test

// Группа delete: DELETE /resource?path=... (удаление файла или папки).
// Число assert'ов: 16 (файл 3, папка 6, нет ресурса 2, без path 2, файл и папка с одним именем 2, корень 1).
//
// Удаление корня проверяется на отдельном одноразовом пользователе C, чтобы не стереть данные A и B.

import (
	"net/http"
	"net/url"
	"testing"
)

// del удаляет ресурс: DELETE /resource?path=...
func (cl *client) del(path string, query url.Values) *result {
	return cl.do(reqSpec{method: http.MethodDelete, path: path, query: query})
}

func deleteGroup(t *testing.T) {
	base := groupFolder("del")

	// --- Подготовка ---
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{
		{name: "f1.txt", content: []byte("f1")},
		{name: "dir1/c.txt", content: []byte("child1")},
		{name: "dir10/c.txt", content: []byte("child10")},
		{name: "x", content: []byte("xfile")},
	})
	clientA.mkdir(base + "x/") // папка x/ рядом с файлом x

	// --- Запросы по порядку ---
	delFile := clientA.del("/resource", pathQ("path", base+"f1.txt"))
	afterFile := clientA.info(base + "f1.txt")

	delDir := clientA.del("/resource", pathQ("path", base+"dir1/"))
	dirGone := clientA.info(base + "dir1/")
	childGone := clientA.info(base + "dir1/c.txt")
	sibDir := clientA.info(base + "dir10/")
	sibChild := clientA.download(base + "dir10/c.txt")
	listBase := clientA.listDir(base)

	delNotFound := clientA.del("/resource", pathQ("path", base+"nope.txt"))
	delNoPath := clientA.del("/resource", nil)

	delSameFile := clientA.del("/resource", pathQ("path", base+"x"))
	sameDirAfter := clientA.info(base + "x/")

	// Пользователь C: регистрация, вход и удаление корня (path пустой).
	accC := newAccount()
	clientC := newClient()
	clientC.postJSON("/auth/sign-up", accC)
	clientC.postJSON("/auth/sign-in", accC)
	rootDel := clientC.del("/resource", pathQ("path", ""))

	t.Run("file", func(t *testing.T) {
		c := newChecker(t, delFile)
		c.Assert("status_204", "DELETE /resource (файл) => HTTP статус код 204", func(t *testing.T) {
			expectStatus(t, delFile, http.StatusNoContent)
		})
		c.Assert("empty_body", "DELETE /resource (файл) => Тело ответа пустое", func(t *testing.T) {
			delFile.mustBeOK(t)
			if len(delFile.body) != 0 {
				t.Errorf("Ожидалось пустое тело ответа, получено %d байт", len(delFile.body))
			}
		})

		cAfter := newChecker(t, afterFile)
		cAfter.Assert("then_404", "GET /resource после удаления файла => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, afterFile, http.StatusNotFound)
		})
	})

	t.Run("dir", func(t *testing.T) {
		c := newChecker(t, delDir)
		c.Assert("status_204", "DELETE /resource (папка с содержимым) => HTTP статус код 204", func(t *testing.T) {
			expectStatus(t, delDir, http.StatusNoContent)
		})

		cGone := newChecker(t, dirGone)
		cGone.Assert("dir_404", "GET /resource после удаления папки dir1/ => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, dirGone, http.StatusNotFound)
		})

		cChild := newChecker(t, childGone)
		cChild.Assert("child_404", "GET /resource (dir1/c.txt) после удаления папки => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, childGone, http.StatusNotFound)
		})

		cSib := newChecker(t, sibDir)
		cSib.Assert("sibling_dir_intact", "GET /resource (dir10/) после удаления dir1/ => папка с похожим именем цела", func(t *testing.T) {
			o := mustInfo(t, sibDir)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})

		cSibChild := newChecker(t, sibChild)
		cSibChild.Assert("sibling_child_intact", "GET /resource/download (dir10/c.txt) после удаления dir1/ => файл цел, содержимое то же", func(t *testing.T) {
			expectDownloadEquals(t, sibChild, []byte("child10"))
		})

		cList := newChecker(t, listBase)
		cList.Assert("listing_clean", "GET /directory после удаления dir1/ => в листинге нет dir1, но есть dir10", func(t *testing.T) {
			list := mustResourceList(t, listBase)
			if _, found := findByName(list, "dir1"); found {
				t.Errorf("Удалённая папка dir1 осталась в листинге. Имена: %s", namesOf(list))
			}
			needByName(t, list, "dir10")
		})
	})

	t.Run("not_found", func(t *testing.T) {
		c := newChecker(t, delNotFound)
		c.Assert("status_404", "DELETE /resource (ресурса нет) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, delNotFound, http.StatusNotFound)
		})
		c.Assert("error_body", "DELETE /resource (ресурса нет) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, delNotFound)
		})
	})

	t.Run("missing_path", func(t *testing.T) {
		c := newChecker(t, delNoPath)
		c.Assert("status_400", "DELETE /resource без параметра path => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, delNoPath, http.StatusBadRequest)
		})
		c.Assert("error_body", "DELETE /resource без параметра path => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, delNoPath)
		})
	})

	// Файл x и папка x/ сосуществуют: удаление файла не должно задеть папку.
	t.Run("same_name", func(t *testing.T) {
		c := newChecker(t, delSameFile)
		c.Assert("file_204", "DELETE /resource (файл x при существующей папке x/) => HTTP статус код 204", func(t *testing.T) {
			expectStatus(t, delSameFile, http.StatusNoContent)
		})

		cDir := newChecker(t, sameDirAfter)
		cDir.Assert("folder_survives", "GET /resource (x/) после удаления файла x => папка осталась", func(t *testing.T) {
			o := mustInfo(t, sameDirAfter)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
	})

	// Удаление корня ТЗ не описывает: 400 считаем правильным, любой другой ответ ошибкой не считаем.
	t.Run("root", func(t *testing.T) {
		c := newChecker(t, rootDel)
		c.Soft().Assert("status", "DELETE /resource (пустой path, корень пользователя) => HTTP статус код 400", func(t *testing.T) {
			rootDel.mustBeOK(t)
			if rootDel.status != http.StatusBadRequest {
				skipUndetermined(t, "получен статус %d: удаление корня ТЗ не описывает (желательно 400), ошибкой не считаем", rootDel.status)
			}
		})
	})
}
