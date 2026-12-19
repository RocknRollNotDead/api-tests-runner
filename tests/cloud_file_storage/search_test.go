package cloudfilestorage_test

// Группа search: GET /resource/search?query=... (поиск файлов и папок).
// Число assert'ов: 22 (по имени 5, папка 4, вложенный файл 2, ничего не найдено 2,
// пустой query 1, нет query 1, подстрока 1, регистр 1, пробел и кириллица 2, спецсимволы 3).
//
// По ответам автора: поиск идёт по имени, по подстроке, без учёта регистра, находит файлы и папки.
// Рекурсивность поиска автор явно не подтвердил, поэтому вложенный файл проверяется мягко.

import (
	"net/http"
	"strings"
	"testing"
)

// search ищет ресурсы по запросу: GET /resource/search?query=...
func (cl *client) search(query string) *result {
	return cl.get("/resource/search", pathQ("query", query))
}

func searchGroup(t *testing.T) {
	base := groupFolder("se")
	tok := randomString(lowerAlnum, 10) // уникальная строка без _ и %, чтобы запросы не цеплялись за чужие ресурсы

	docName := tok + "doc.txt"
	docData := []byte("search doc") // 10 байт
	dirName := tok + "dir"
	nestedName := tok + "nested.txt"
	uniName := "Мой файл " + tok + ".txt"

	// --- Подготовка ---
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{
		{name: docName, content: docData},
		{name: "deep/" + nestedName, content: []byte("nested")},
		{name: uniName, content: []byte("unicode")},
	})
	clientA.mkdir(base + dirName + "/")

	// --- Запросы ---
	byName := clientA.search(docName)
	dirQ := clientA.search(dirName)
	nestedQ := clientA.search(nestedName)
	nothing := clientA.search("zz" + randomString(lowerAlnum, 12))
	emptyQ := clientA.search("")
	missingQ := clientA.get("/resource/search", nil)
	substrQ := clientA.search(tok + "doc")
	caseQ := clientA.search(strings.ToUpper(tok) + "DOC.TXT")
	uniQ := clientA.search("Мой файл " + tok)

	t.Run("by_name", func(t *testing.T) {
		c := newChecker(t, byName)
		c.Assert("status_200", "GET /resource/search (имя файла) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, byName, http.StatusOK)
		})
		c.Assert("content_type_json", "GET /resource/search (имя файла) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, byName)
		})
		c.Assert("is_array", "GET /resource/search (имя файла) => Тело ответа JSON-массив", func(t *testing.T) {
			byName.mustBeOK(t)
			if _, err := byName.jsonArray(); err != nil {
				t.Error(err)
			}
		})
		c.Assert("found", "GET /resource/search (имя файла) => в массиве есть загруженный файл", func(t *testing.T) {
			needByName(t, mustResourceList(t, byName), docName)
		})
		c.Assert("fields", "GET /resource/search (имя файла) => у найденного файла верные name, path, type и size", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, byName), docName)
			if o.Name != docName {
				t.Errorf("Ожидался name %q, получен %q", docName, o.Name)
			}
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
			if !o.HasSize || o.Size != int64(len(docData)) {
				t.Errorf("Ожидался size %d, получен %d (поле size есть: %v)", len(docData), o.Size, o.HasSize)
			}
		})
	})

	t.Run("dir", func(t *testing.T) {
		c := newChecker(t, dirQ)
		c.Assert("status_200", "GET /resource/search (имя папки) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, dirQ, http.StatusOK)
		})
		c.Assert("found", "GET /resource/search (имя папки) => в массиве есть папка", func(t *testing.T) {
			needByName(t, mustResourceList(t, dirQ), dirName)
		})
		c.Assert("type_directory", "GET /resource/search (имя папки) => у найденной папки type равен DIRECTORY", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, dirQ), dirName)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Assert("no_size", "GET /resource/search (имя папки) => у найденной папки нет поля size", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, dirQ), dirName)
			if o.HasSize {
				t.Errorf("У папки не должно быть поля size, получено %d", o.Size)
			}
		})
	})

	// Рекурсивность поиска автор явно не подтвердил, поэтому «не найден» это не ошибка.
	t.Run("nested", func(t *testing.T) {
		c := newChecker(t, nestedQ)
		c.Soft().Assert("found", "GET /resource/search (имя вложенного файла) => файл из вложенной папки найден", func(t *testing.T) {
			list := mustResourceList(t, nestedQ)
			if _, found := findByName(list, nestedName); !found {
				skipUndetermined(t, "вложенный файл не найден: рекурсивность поиска ТЗ и автор явно не подтверждают")
			}
		})
		c.Soft().Assert("path", "GET /resource/search (имя вложенного файла) => path найденного файла равен deep/ внутри папки группы", func(t *testing.T) {
			list := mustResourceList(t, nestedQ)
			o, found := findByName(list, nestedName)
			if !found {
				skipUndetermined(t, "вложенный файл не найден: путь не проверяется")
			}
			if !samePath(o.Path, base+"deep/") {
				t.Errorf("Ожидался path %q, получен %q", base+"deep/", o.Path)
			}
		})
	})

	t.Run("nothing", func(t *testing.T) {
		c := newChecker(t, nothing)
		c.Assert("status_200", "GET /resource/search (ничего не найдено) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, nothing, http.StatusOK)
		})
		c.Assert("empty_array", "GET /resource/search (ничего не найдено) => Тело ответа ровно [] (не null)", func(t *testing.T) {
			nothing.mustBeOK(t)
			arr, err := nothing.jsonArray()
			if err != nil {
				t.Errorf("Ожидался пустой массив [], но %v", err)
				return
			}
			if len(arr) != 0 {
				t.Errorf("Ожидался пустой массив, получено %d элементов", len(arr))
			}
		})
	})

	// Пустой query: 200 (поиск без ограничения) и 400 оба допустимы.
	t.Run("empty_query", func(t *testing.T) {
		c := newChecker(t, emptyQ)
		c.Assert("status", "GET /resource/search (пустой query) => HTTP статус код 200 или 400", func(t *testing.T) {
			emptyQ.mustBeOK(t)
			if emptyQ.status != http.StatusOK && emptyQ.status != http.StatusBadRequest {
				t.Errorf("Ожидался статус код 200 или 400, получен %d%s", emptyQ.status, statusHint(emptyQ))
			}
		})
	})

	t.Run("missing_query", func(t *testing.T) {
		c := newChecker(t, missingQ)
		c.Assert("status_400", "GET /resource/search без параметра query => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, missingQ, http.StatusBadRequest)
		})
	})

	t.Run("substring", func(t *testing.T) {
		c := newChecker(t, substrQ)
		c.Assert("found", "GET /resource/search (часть имени) => поиск по подстроке находит файл", func(t *testing.T) {
			needByName(t, mustResourceList(t, substrQ), docName)
		})
	})

	// Регистр в ТЗ не оговорён: найден это PASSED, не найден это допустимый вариант (не ошибка).
	t.Run("case_insensitive", func(t *testing.T) {
		c := newChecker(t, caseQ)
		c.Soft().Assert("found", "GET /resource/search (имя в верхнем регистре) => файл найден (регистр в ТЗ не оговорён)", func(t *testing.T) {
			list := mustResourceList(t, caseQ)
			if _, found := findByName(list, docName); !found {
				skipAlternative(t, "поиск учитывает регистр: ТЗ его не оговаривает, поэтому это не ошибка")
			}
		})
	})

	t.Run("unicode_space", func(t *testing.T) {
		c := newChecker(t, uniQ)
		c.Assert("no_5xx", "GET /resource/search (кириллица и пробел в запросе) => нет 5xx, при 200 тело JSON-массив", func(t *testing.T) {
			uniQ.mustBeOK(t)
			if uniQ.status >= 500 {
				t.Errorf("Получен статус %d%s", uniQ.status, statusHint(uniQ))
				return
			}
			if uniQ.status == http.StatusOK {
				if _, err := uniQ.jsonArray(); err != nil {
					t.Error(err)
				}
			}
		})
		c.Soft().Assert("found", "GET /resource/search (кириллица и пробел в запросе) => файл с таким именем найден", func(t *testing.T) {
			uniQ.mustBeOK(t)
			if uniQ.status != http.StatusOK {
				skipNotApplicable(t, "статус ответа %d, а не 200: результат не проверяется", uniQ.status)
			}
			if _, found := findByName(mustResourceList(t, uniQ), uniName); !found {
				skipUndetermined(t, "файл %q не найден по запросу с кириллицей и пробелом", uniName)
			}
		})
	})

	// Спецсимволы %, _ и * в ТЗ не описаны: проверяем только, что сервер не падает.
	wildcards := []struct {
		name  string
		query string
	}{
		{name: "wildcard_percent", query: "%"},
		{name: "wildcard_underscore", query: "_"},
		{name: "wildcard_star", query: "*"},
	}
	for _, tc := range wildcards {
		t.Run(tc.name, func(t *testing.T) {
			res := clientA.search(tc.query)
			c := newChecker(t, res)
			c.Soft().Assert("no_5xx", "GET /resource/search (запрос "+tc.query+") => сервер не падает с 5xx", func(t *testing.T) {
				applyStatusRule(t, res, statusRule{
					pass:      statusEither(statusIn(http.StatusOK), statusClass(4)),
					tolerated: statusClass(5),
					passText:  "200 или 4xx",
					note:      "ТЗ не описывает спецсимволы в запросе, но лучше отвечать без 5xx",
				})
			})
		})
	}
}
