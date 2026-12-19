package cloudfilestorage_test

// Группа upload: POST /resource?path=<папка> (загрузка файлов, multipart/form-data).
// Здесь первая часть группы (27 assert'ов): одиночная и пакетная загрузка, вложенные папки,
// дубликат, частичная загрузка, неверные запросы. Вторая часть (имена, бинарные и большие файлы)
// лежит в upload_content_test.go и вызывается из uploadGroup.
//
// Число assert'ов первой части: одиночная 7, несколько файлов 4, вложенные папки 6, дубликат 3,
// частичная загрузка 2, нет файла 1, пустое тело 1, неверный Content-Type 1, нет path 1, нет папки 1.

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"testing"
)

func uploadGroup(t *testing.T) {
	uploadBasic(t)
	uploadContent(t)
}

// mustCreatedList проверяет, что загрузка вернула 201, и возвращает массив ресурсов. Вызывать внутри assert.
func mustCreatedList(t *testing.T, r *result) []resourceObj {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusCreated {
		t.Fatalf("Ожидался статус код 201, получен %d%s%s", r.status, statusHint(r), uploadFieldHint(r))
	}
	list, err := r.resourceList()
	if err != nil {
		t.Fatalf("Тело ответа не соответствует массиву ресурсов: %v", err)
	}
	return list
}

// mustSingleCreated возвращает единственный элемент ответа загрузки. Вызывать внутри assert.
func mustSingleCreated(t *testing.T, r *result) resourceObj {
	t.Helper()
	list := mustCreatedList(t, r)
	if len(list) != 1 {
		t.Fatalf("Ожидался массив из одного элемента, получено %d. Имена: %s", len(list), namesOf(list))
	}
	return list[0]
}

// textOnlyMultipart собирает multipart без файла: только текстовое поле.
func textOnlyMultipart() (string, []byte) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("note", "hello")
	_ = w.Close()
	return w.FormDataContentType(), buf.Bytes()
}

func uploadBasic(t *testing.T) {
	base := groupFolder("up")
	clientA.mkdir(base)

	original := []byte("hello upload") // 12 байт

	// --- Запросы по порядку ---
	single := clientA.upload(base, []uploadFile{{name: "one.txt", content: original}})

	multi := clientA.upload(base, []uploadFile{
		{name: "a.txt", content: []byte("aaa")},
		{name: "b.txt", content: []byte("bbbb")},
	})
	listMulti := clientA.listDir(base)

	nested := clientA.upload(base, []uploadFile{{name: "sub/inner/x.txt", content: []byte("nested")}}) // 6 байт
	listSub := clientA.listDir(base + "sub/")
	listInner := clientA.listDir(base + "sub/inner/")
	infoNested := clientA.info(base + "sub/inner/x.txt")

	dup := clientA.upload(base, []uploadFile{{name: "one.txt", content: []byte("different content")}})
	dlOriginal := clientA.download(base + "one.txt")

	partial := clientA.upload(base, []uploadFile{
		{name: "one.txt", content: []byte("duplicate inside batch")},
		{name: "p1.txt", content: []byte("part one")},
		{name: "p2.txt", content: []byte("part two")},
	})
	dlP1 := clientA.download(base + "p1.txt")
	dlP2 := clientA.download(base + "p2.txt")
	dlOriginalAfterPartial := clientA.download(base + "one.txt")

	textType, textBody := textOnlyMultipart()
	noFilePart := clientA.do(reqSpec{
		method:      http.MethodPost,
		path:        "/resource",
		query:       pathQ("path", base),
		contentType: textType,
		body:        textBody,
	})
	emptyBody := clientA.do(reqSpec{method: http.MethodPost, path: "/resource", query: pathQ("path", base)})

	wrongType := clientA.do(reqSpec{
		method:      http.MethodPost,
		path:        "/resource",
		query:       pathQ("path", base),
		contentType: "application/json",
		body:        []byte(`{"a": 1}`),
	})

	nopathType, nopathBody := buildMultipart(*uploadField, []uploadFile{{name: "nopath.txt", content: []byte("x")}})
	missingPath := clientA.do(reqSpec{method: http.MethodPost, path: "/resource", contentType: nopathType, body: nopathBody})

	ghost := clientA.upload(base+"ghost/", []uploadFile{{name: "g.txt", content: []byte("g")}})

	t.Run("single", func(t *testing.T) {
		c := newChecker(t, single)
		c.Assert("status_201", "POST /resource (один файл) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, single, http.StatusCreated, uploadFieldHint(single))
		})
		c.Assert("content_type_json", "POST /resource (один файл) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, single)
		})
		c.Assert("is_array_len_1", "POST /resource (один файл) => Тело ответа JSON-массив из одного элемента", func(t *testing.T) {
			mustSingleCreated(t, single)
		})
		c.Assert("name", "POST /resource (один файл) => name равен one.txt", func(t *testing.T) {
			o := mustSingleCreated(t, single)
			if o.Name != "one.txt" {
				t.Errorf("Ожидался name %q, получен %q", "one.txt", o.Name)
			}
		})
		c.Assert("path", "POST /resource (один файл) => path это папка, в которую загружен файл", func(t *testing.T) {
			o := mustSingleCreated(t, single)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Assert("size", "POST /resource (один файл) => size равен длине файла (12)", func(t *testing.T) {
			o := mustSingleCreated(t, single)
			if !o.HasSize {
				t.Error("В ответе нет поля size")
				return
			}
			if o.Size != int64(len(original)) {
				t.Errorf("Ожидался size %d, получен %d", len(original), o.Size)
			}
		})
		c.Assert("type", "POST /resource (один файл) => type равен FILE", func(t *testing.T) {
			o := mustSingleCreated(t, single)
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
		})
	})

	t.Run("multiple", func(t *testing.T) {
		c := newChecker(t, multi)
		c.Assert("status_201", "POST /resource (два файла) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, multi, http.StatusCreated, uploadFieldHint(multi))
		})
		c.Assert("array_len_2", "POST /resource (два файла) => Тело ответа JSON-массив из двух элементов", func(t *testing.T) {
			list := mustCreatedList(t, multi)
			if len(list) != 2 {
				t.Errorf("Ожидалось 2 элемента, получено %d. Имена: %s", len(list), namesOf(list))
			}
		})
		c.Assert("names_match", "POST /resource (два файла) => в массиве есть a.txt и b.txt", func(t *testing.T) {
			list := mustCreatedList(t, multi)
			needByName(t, list, "a.txt")
			needByName(t, list, "b.txt")
		})

		cList := newChecker(t, listMulti)
		cList.Assert("in_listing", "GET /directory после загрузки двух файлов => в листинге есть a.txt и b.txt", func(t *testing.T) {
			list := mustResourceList(t, listMulti)
			needByName(t, list, "a.txt")
			needByName(t, list, "b.txt")
		})
	})

	t.Run("nested", func(t *testing.T) {
		c := newChecker(t, nested)
		c.Assert("status_201", "POST /resource (файл sub/inner/x.txt) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, nested, http.StatusCreated, uploadFieldHint(nested))
		})
		c.Assert("response_has_file", "POST /resource (файл sub/inner/x.txt) => в ответе есть файл x.txt с path равным sub/inner/ (внутри папки группы)", func(t *testing.T) {
			list := mustCreatedList(t, nested)
			o := needByName(t, list, "x.txt")
			if !samePath(o.Path, base+"sub/inner/") {
				t.Errorf("Ожидался path %q, получен %q", base+"sub/inner/", o.Path)
			}
		})

		cSub := newChecker(t, listSub)
		cSub.Assert("parent_dir_created", "GET /directory (sub/) после загрузки sub/inner/x.txt => в папке sub есть inner", func(t *testing.T) {
			needByName(t, mustResourceList(t, listSub), "inner")
		})
		cSub.Assert("dir_listing_type", "GET /directory (sub/) после загрузки sub/inner/x.txt => у inner type равен DIRECTORY", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, listSub), "inner")
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})

		cInner := newChecker(t, listInner)
		cInner.Assert("inner_dir_created", "GET /directory (sub/inner/) после загрузки sub/inner/x.txt => в папке есть x.txt", func(t *testing.T) {
			needByName(t, mustResourceList(t, listInner), "x.txt")
		})

		cInfo := newChecker(t, infoNested)
		cInfo.Assert("file_info", "GET /resource (sub/inner/x.txt) => файл доступен, size равен 6", func(t *testing.T) {
			o := mustInfo(t, infoNested)
			if !o.HasSize || o.Size != 6 {
				t.Errorf("Ожидался size 6, получен %d (поле size есть: %v)", o.Size, o.HasSize)
			}
		})
	})

	t.Run("duplicate", func(t *testing.T) {
		c := newChecker(t, dup)
		c.Assert("status_409", "POST /resource (файл уже существует) => HTTP статус код 409", func(t *testing.T) {
			expectStatus(t, dup, http.StatusConflict)
		})
		c.Assert("error_body", "POST /resource (файл уже существует) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, dup)
		})

		cOrig := newChecker(t, dlOriginal)
		cOrig.Assert("original_unchanged", "GET /resource/download после отклонённой повторной загрузки => содержимое исходного файла не изменилось", func(t *testing.T) {
			expectDownloadEquals(t, dlOriginal, original)
		})
	})

	// Загрузка неатомарна: если один файл из пакета отклонён как дубликат, остальные всё равно сохраняются.
	// Код ответа самого запроса не проверяем (ТЗ его не уточняет).
	t.Run("partial_batch", func(t *testing.T) {
		req, resp := joinDumps(partial, dlP1, dlP2)
		c := newCheckerDumps(t, req, resp)
		c.Assert("new_files_saved", "POST /resource (пакет из дубликата и двух новых файлов) => два новых файла сохранены (загрузка неатомарна)", func(t *testing.T) {
			expectDownloadEquals(t, dlP1, []byte("part one"))
			expectDownloadEquals(t, dlP2, []byte("part two"))
		})

		cOrig := newChecker(t, dlOriginalAfterPartial)
		cOrig.Assert("original_unchanged", "POST /resource (пакет с дубликатом) => содержимое существующего файла не изменилось", func(t *testing.T) {
			expectDownloadEquals(t, dlOriginalAfterPartial, original)
		})
	})

	t.Run("no_file_part", func(t *testing.T) {
		c := newChecker(t, noFilePart)
		c.Assert("status_400", "POST /resource (multipart без файла) => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, noFilePart, http.StatusBadRequest)
		})
	})

	t.Run("empty_body", func(t *testing.T) {
		c := newChecker(t, emptyBody)
		c.Assert("status_400", "POST /resource (пустое тело) => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, emptyBody, http.StatusBadRequest)
		})
	})

	t.Run("wrong_content_type", func(t *testing.T) {
		c := newChecker(t, wrongType)
		c.Soft().Assert("status", "POST /resource (тело application/json вместо multipart) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, wrongType, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusIn(http.StatusUnsupportedMediaType),
				passText:    "400",
				note:        "ТЗ не описывает неверный Content-Type, 415 тоже логичен",
			})
		})
	})

	t.Run("missing_path", func(t *testing.T) {
		c := newChecker(t, missingPath)
		c.Soft().Assert("status", "POST /resource (без параметра path) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, missingPath, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusIn(http.StatusCreated),
				passText:    "400",
				note:        "ТЗ не описывает загрузку без path: возможна загрузка в корень",
			})
		})
	})

	// Загрузка в несуществующую папку: ТЗ ошибку 404 для загрузки не описывает (только 400, 401, 409),
	// поэтому основной вариант 201 (папка создаётся неявно), 404 допустим.
	t.Run("nonexistent_folder", func(t *testing.T) {
		c := newChecker(t, ghost)
		c.Soft().Assert("status", "POST /resource (папки назначения нет) => HTTP статус код 201 (папка создаётся неявно)", func(t *testing.T) {
			applyStatusRule(t, ghost, statusRule{
				pass:        statusIn(http.StatusCreated),
				alternative: statusIn(http.StatusNotFound),
				passText:    "201",
				note:        "ТЗ не описывает ошибку 404 при загрузке: папка назначения может создаваться неявно",
			})
		})
	})
}
