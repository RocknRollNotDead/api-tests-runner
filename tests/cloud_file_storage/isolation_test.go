package cloudfilestorage_test

// Группа isolation: пользователь B не должен видеть и менять ресурсы пользователя A.
// Число assert'ов: 29 (информация 3, листинг 2, скачивание 3, поиск 2, удаление 2, перемещение 2,
// загрузка 2, одинаковый путь у двух пользователей 4, корень B 1, пути с .. 8).
//
// Дополнительно: имена с .. и префиксом user-1-files не должны выводить за пределы пространства пользователя.

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// expectNotFoundOrBadRequest: путь с .. не должен выполняться (ответ 400 или 404, не 2xx и не 5xx).
func expectNotFoundOrBadRequest(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusBadRequest && r.status != http.StatusNotFound {
		t.Errorf("Ожидался статус 400 или 404, получен %d%s", r.status, statusHint(r))
	}
}

// expectNoDataLeak: пользователь B не получает данных чужой папки.
// 404 это правильный ответ. 200 с пустым архивом: данные не утекли, но по ТЗ ожидался 404.
func expectNoDataLeak(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	switch {
	case r.status == http.StatusNotFound:
		return
	case r.status == http.StatusOK:
		zc, err := readZip(r.body)
		if err != nil {
			t.Errorf("Получен статус 200, но тело не является zip-архивом: %v", err)
			return
		}
		if len(zc.files) > 0 {
			t.Errorf("Пользователь B получил файлы чужой папки: %v", zc.names)
			return
		}
		skipTolerated(t, "получен статус 200 с пустым архивом вместо 404: данные чужой папки не утекли, но по ТЗ ожидался 404")
	default:
		t.Errorf("Ожидался статус код 404, получен %d%s", r.status, statusHint(r))
	}
}

func isolationGroup(t *testing.T) {
	base := groupFolder("iso")
	tok := randomString(lowerAlnum, 10)
	secretName := tok + "secret.txt"
	secretData := []byte("A secret data")
	bFileName := tok + "bfile.txt"

	aSameData := []byte("content of A")
	bSameData := []byte("content of B, different")

	// Папка, которую создаёт только A и в которую B ничего не загружает: по ней проверяем корень B.
	aOnlyFolder := groupFolder("isoa")

	// --- Подготовка: у пользователя A есть файл и папка с файлом ---
	clientA.mkdir(aOnlyFolder)
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{
		{name: secretName, content: secretData},
		{name: "secretdir/c.txt", content: []byte("A child")},
	})

	// --- Попытки пользователя B ---
	bInfoFile := clientB.info(base + secretName)
	bInfoDir := clientB.info(base + "secretdir/")
	bList := clientB.listDir(base)
	bDlFile := clientB.download(base + secretName)
	bDlDir := clientB.download(base + "secretdir/")
	bSearch := clientB.search(secretName)

	bDelete := clientB.del("/resource", pathQ("path", base+secretName))
	aAfterDelete := clientA.download(base + secretName)

	bMove := clientB.move(base+secretName, base+"stolen.txt")
	aAfterMove := clientA.download(base + secretName)

	bUpload := clientB.upload(base, []uploadFile{{name: bFileName, content: []byte("B file")}})
	aListing := clientA.listDir(base)

	// --- Один и тот же путь shared/same.txt у двух пользователей ---
	clientA.mkdir("shared/")
	clientB.mkdir("shared/")
	aSame := clientA.upload("shared/", []uploadFile{{name: "same.txt", content: aSameData}})
	bSame := clientB.upload("shared/", []uploadFile{{name: "same.txt", content: bSameData}})
	aSameDl := clientA.download("shared/same.txt")
	bSameDl := clientB.download("shared/same.txt")

	// --- Корень пользователя B ---
	bRoot := clientB.listDir("")

	t.Run("info", func(t *testing.T) {
		cFile := newChecker(t, bInfoFile)
		cFile.Assert("file_404", "GET /resource (пользователь B, файл пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bInfoFile, http.StatusNotFound)
		})
		cFile.Assert("error_body", "GET /resource (пользователь B, файл пользователя A) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, bInfoFile)
		})
		cDir := newChecker(t, bInfoDir)
		cDir.Assert("dir_404", "GET /resource (пользователь B, папка пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bInfoDir, http.StatusNotFound)
		})
	})

	t.Run("directory", func(t *testing.T) {
		c := newChecker(t, bList)
		c.Assert("list_404", "GET /directory (пользователь B, папка пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bList, http.StatusNotFound)
		})
		c.Assert("error_body", "GET /directory (пользователь B, папка пользователя A) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, bList)
		})
	})

	t.Run("download", func(t *testing.T) {
		cFile := newChecker(t, bDlFile)
		cFile.Assert("file_404", "GET /resource/download (пользователь B, файл пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bDlFile, http.StatusNotFound)
		})
		cFile.Assert("error_body", "GET /resource/download (пользователь B, файл пользователя A) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, bDlFile)
		})
		cDir := newChecker(t, bDlDir)
		cDir.Assert("dir_no_leak", "GET /resource/download (пользователь B, папка пользователя A) => HTTP статус код 404 или пустой архив без файлов A", func(t *testing.T) {
			expectNoDataLeak(t, bDlDir)
		})
	})

	t.Run("search", func(t *testing.T) {
		c := newChecker(t, bSearch)
		c.Assert("status_200", "GET /resource/search (пользователь B ищет файл пользователя A) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, bSearch, http.StatusOK)
		})
		c.Assert("none_of_a", "GET /resource/search (пользователь B ищет файл пользователя A) => в результате нет ресурсов пользователя A", func(t *testing.T) {
			list := mustResourceList(t, bSearch)
			if _, found := findByName(list, secretName); found {
				t.Errorf("Поиск пользователя B вернул файл пользователя A. Имена: %s", namesOf(list))
			}
		})
	})

	t.Run("delete", func(t *testing.T) {
		c := newChecker(t, bDelete)
		c.Assert("status_404", "DELETE /resource (пользователь B, файл пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bDelete, http.StatusNotFound)
		})
		cA := newChecker(t, aAfterDelete)
		cA.Assert("a_intact", "GET /resource/download (пользователь A) после попытки удаления пользователем B => файл цел", func(t *testing.T) {
			expectDownloadEquals(t, aAfterDelete, secretData)
		})
	})

	t.Run("move", func(t *testing.T) {
		c := newChecker(t, bMove)
		c.Assert("status_404", "POST /resource/move (пользователь B, файл пользователя A) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, bMove, http.StatusNotFound)
		})
		cA := newChecker(t, aAfterMove)
		cA.Assert("a_intact", "GET /resource/download (пользователь A) после попытки перемещения пользователем B => файл цел", func(t *testing.T) {
			expectDownloadEquals(t, aAfterMove, secretData)
		})
	})

	// Загрузка B в путь папки A: либо 404, либо B создаёт такую папку в своём пространстве имён.
	t.Run("upload", func(t *testing.T) {
		c := newChecker(t, bUpload)
		c.Soft().Assert("status", "POST /resource (пользователь B в путь папки пользователя A) => HTTP статус код 201: папка создаётся в пространстве B, у A ничего не появляется", func(t *testing.T) {
			applyStatusRule(t, bUpload, statusRule{
				pass:        statusIn(http.StatusCreated),
				alternative: statusIn(http.StatusNotFound),
				passText:    "201",
				note:        "папка назначения не создаётся неявно: ТЗ это не требует, 404 допустим",
			})
		})
		cA := newChecker(t, aListing)
		cA.Assert("a_listing_clean", "GET /directory (пользователь A) после загрузки пользователем B => в папке A нет файла пользователя B", func(t *testing.T) {
			list := mustResourceList(t, aListing)
			if _, found := findByName(list, bFileName); found {
				t.Errorf("Файл пользователя B оказался в папке пользователя A. Имена: %s", namesOf(list))
			}
		})
	})

	t.Run("same_path", func(t *testing.T) {
		cA := newChecker(t, aSame)
		cA.Assert("a_upload_201", "POST /resource (пользователь A, shared/same.txt) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, aSame, http.StatusCreated, uploadFieldHint(aSame))
		})
		cB := newChecker(t, bSame)
		cB.Assert("b_upload_201", "POST /resource (пользователь B, тот же путь shared/same.txt) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, bSame, http.StatusCreated, uploadFieldHint(bSame))
		})
		cADl := newChecker(t, aSameDl)
		cADl.Assert("a_downloads_own", "GET /resource/download (пользователь A, shared/same.txt) => скачивается его содержимое", func(t *testing.T) {
			expectDownloadEquals(t, aSameDl, aSameData)
		})
		cBDl := newChecker(t, bSameDl)
		cBDl.Assert("b_downloads_own", "GET /resource/download (пользователь B, shared/same.txt) => скачивается его содержимое", func(t *testing.T) {
			expectDownloadEquals(t, bSameDl, bSameData)
		})
	})

	t.Run("root_listing", func(t *testing.T) {
		c := newChecker(t, bRoot)
		c.Soft().Assert("status", "GET /directory (пользователь B, пустой path) => в корне B нет папки, созданной только пользователем A", func(t *testing.T) {
			bRoot.mustBeOK(t)
			if bRoot.status == http.StatusBadRequest {
				skipAlternative(t, "листинг корня с пустым path отвечает 400: ТЗ такой запрос не описывает")
			}
			list := mustResourceList(t, bRoot)
			if _, found := findByName(list, strings.TrimSuffix(aOnlyFolder, "/")); found {
				t.Errorf("В корне пользователя B есть папка пользователя A. Имена: %s", namesOf(list))
			}
		})
	})

	// Пути с .. и префиксом user-1-files не должны выполняться.
	traversalInfo := []struct {
		name string
		raw  string
	}{
		{name: "dotdot_slash", raw: "path=..%2Fx"},
		{name: "nested_dotdot", raw: "path=" + url.QueryEscape(base+"../../x")},
		{name: "encoded_dots", raw: "path=%2e%2e%2Fx"},
	}
	t.Run("traversal_info", func(t *testing.T) {
		for _, tc := range traversalInfo {
			t.Run(tc.name, func(t *testing.T) {
				res := clientB.do(reqSpec{method: http.MethodGet, path: "/resource", rawQuery: tc.raw})
				c := newChecker(t, res)
				c.Assert("status", "GET /resource (путь "+tc.name+") => HTTP статус код 400 или 404, путь с .. не выполняется", func(t *testing.T) {
					expectNotFoundOrBadRequest(t, res)
				})
			})
		}
	})

	traversalDownload := []struct {
		name string
		raw  string
	}{
		{name: "dotdot_slash", raw: "path=..%2Fx"},
		{name: "dotdot_only", raw: "path=.."},
		{name: "nested_dotdot", raw: "path=" + url.QueryEscape(base+"../../x")},
		{name: "encoded_dots", raw: "path=%2e%2e%2Fx"},
		{name: "storage_prefix", raw: "path=user-1-files%2Fx"},
	}
	t.Run("traversal_download", func(t *testing.T) {
		for _, tc := range traversalDownload {
			t.Run(tc.name, func(t *testing.T) {
				res := clientB.do(reqSpec{method: http.MethodGet, path: "/resource/download", rawQuery: tc.raw})
				c := newChecker(t, res)
				c.Assert("status", "GET /resource/download (путь "+tc.name+") => HTTP статус код 400 или 404, путь с .. не выполняется", func(t *testing.T) {
					expectNotFoundOrBadRequest(t, res)
				})
			})
		}
	})
}
