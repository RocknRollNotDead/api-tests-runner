package cloudfilestorage_test

// Группа directory: POST /directory (создание папки) и GET /directory (листинг).
// Число assert'ов: 39.
//
// Все запросы выполняются сразу, по порядку, а проверки идут потом: порядок запросов
// не зависит от результатов проверок. Все папки создаются в уникальной подпапке группы.

import (
	"net/http"
	"strings"
	"testing"
)

func directoryGroup(t *testing.T) {
	base := groupFolder("dir") // например "t_dir_ab12cd/"
	const unicodeName = "Папка с пробелом"

	// --- Создание папок ---
	createRoot := clientA.mkdir(base)
	createSub1 := clientA.mkdir(base + "sub1/")
	listAfterSub1 := clientA.listDir(base)
	parentMissing := clientA.mkdir(base + "nope/child/")
	parentNotCreated := clientA.listDir(base + "nope/")
	duplicate := clientA.mkdir(base + "sub1/")
	createNoPath := clientA.post("/directory", nil)
	noSlash := clientA.mkdir(base + "noslash")
	doubleSlash := clientA.mkdir(base + "/x/")
	clientA.mkdir(base + "sub2/") // пустая папка для проверки листинга, ответ не нужен
	emptyList := clientA.listDir(base + "sub2/")
	ghostList := clientA.listDir(base + "ghost/")
	listNoPath := clientA.get("/directory", nil)
	unicodeCreate := clientA.mkdir(base + unicodeName + "/")

	// --- Подготовка к проверкам листинга: вложенная папка и файл ---
	clientA.mkdir(base + "sub1/deep/")
	clientA.upload(base, []uploadFile{{name: "f.txt", content: []byte("12345")}})
	finalList := clientA.listDir(base)

	// Листинг корня пользователя (пустой path)
	rootList := clientA.listDir("")

	t.Run("create_root", func(t *testing.T) {
		c := newChecker(t, createRoot)
		c.Assert("status_201", "POST /directory (папка в корне) => HTTP статус код 201", func(t *testing.T) {
			expectStatus(t, createRoot, http.StatusCreated)
		})
		c.Assert("type_directory", "POST /directory (папка в корне) => type равен DIRECTORY", func(t *testing.T) {
			o := mustResource(t, createRoot)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Soft().Assert("root_path_empty", "POST /directory (папка в корне) => path объекта равен пустой строке", func(t *testing.T) {
			o := mustResource(t, createRoot)
			switch o.Path {
			case "":
				return
			case "/":
				skipAlternative(t, "path корня равен \"/\", основной вариант: пустая строка")
			default:
				t.Errorf("Для папки в корне ожидался path \"\", получен %q", o.Path)
			}
		})
	})

	t.Run("create_nested", func(t *testing.T) {
		c := newChecker(t, createSub1)
		c.Assert("status_201", "POST /directory (вложенная папка) => HTTP статус код 201", func(t *testing.T) {
			expectStatus(t, createSub1, http.StatusCreated)
		})
		c.Assert("content_type_json", "POST /directory (вложенная папка) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, createSub1)
		})
		c.Assert("type_directory", "POST /directory (вложенная папка) => type равен DIRECTORY", func(t *testing.T) {
			o := mustResource(t, createSub1)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Assert("path_is_parent", "POST /directory (вложенная папка) => path это путь папки, в которой лежит ресурс", func(t *testing.T) {
			o := mustResource(t, createSub1)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Soft().Assert("name", "POST /directory (вложенная папка) => name равен sub1 (без / на конце)", func(t *testing.T) {
			o := mustResource(t, createSub1)
			switch o.Name {
			case "sub1":
				return
			case "sub1/":
				skipAlternative(t, "name папки содержит / на конце, основной вариант: без /")
			default:
				t.Errorf("Ожидался name \"sub1\", получен %q", o.Name)
			}
		})
		c.Assert("no_size", "POST /directory (вложенная папка) => у папки нет поля size", func(t *testing.T) {
			o := mustResource(t, createSub1)
			if o.HasSize {
				t.Errorf("У папки не должно быть поля size, получено %d", o.Size)
			}
		})
	})

	t.Run("list_contains", func(t *testing.T) {
		c := newChecker(t, listAfterSub1)
		c.Assert("status_200", "GET /directory (папка группы) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, listAfterSub1, http.StatusOK)
		})
		c.Assert("content_type_json", "GET /directory (папка группы) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, listAfterSub1)
		})
		c.Assert("is_array", "GET /directory (папка группы) => Тело ответа JSON-массив", func(t *testing.T) {
			listAfterSub1.mustBeOK(t)
			if _, err := listAfterSub1.jsonArray(); err != nil {
				t.Error(err)
			}
		})
		c.Assert("contains_created", "GET /directory (папка группы) => в массиве есть созданная папка sub1 типа DIRECTORY", func(t *testing.T) {
			list := mustResourceList(t, listAfterSub1)
			o := needByName(t, list, "sub1")
			if o.Type != typeDir {
				t.Errorf("У ресурса sub1 ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
	})

	t.Run("parent_missing", func(t *testing.T) {
		c := newChecker(t, parentMissing)
		c.Assert("status_404", "POST /directory без родительской папки => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, parentMissing, http.StatusNotFound)
		})
		c.Assert("error_body", "POST /directory без родительской папки => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, parentMissing)
		})

		cNot := newChecker(t, parentNotCreated)
		cNot.Assert("not_created", "GET /directory для родителя, которого не было => HTTP статус код 404 (родитель не создан неявно)", func(t *testing.T) {
			expectStatus(t, parentNotCreated, http.StatusNotFound)
		})
	})

	t.Run("duplicate", func(t *testing.T) {
		c := newChecker(t, duplicate)
		c.Assert("status_409", "POST /directory для существующей папки => HTTP статус код 409", func(t *testing.T) {
			expectStatus(t, duplicate, http.StatusConflict)
		})
		c.Assert("error_body", "POST /directory для существующей папки => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, duplicate)
		})
	})

	t.Run("create_missing_path", func(t *testing.T) {
		c := newChecker(t, createNoPath)
		c.Assert("status_400", "POST /directory без параметра path => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, createNoPath, http.StatusBadRequest)
		})
		c.Assert("error_body", "POST /directory без параметра path => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, createNoPath)
		})
	})

	// Путь папки без / на конце: автор допускает и 201, и 404.
	t.Run("no_trailing_slash", func(t *testing.T) {
		c := newChecker(t, noSlash)
		c.Soft().Assert("status", "POST /directory (путь без / на конце) => HTTP статус код 201 или 404", func(t *testing.T) {
			applyStatusRule(t, noSlash, statusRule{
				pass:        statusIn(http.StatusCreated, http.StatusNotFound),
				alternative: statusIn(http.StatusBadRequest),
				passText:    "201 или 404",
				note:        "по ТЗ путь папки должен заканчиваться на /, поэтому 400 тоже логичен",
			})
		})
	})

	// Двойной слеш в пути: ТЗ не описывает.
	t.Run("double_slash", func(t *testing.T) {
		c := newChecker(t, doubleSlash)
		c.Soft().Assert("status", "POST /directory (путь с двойным слешем) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, doubleSlash, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusEither(statusClass(2), statusClass(4)),
				passText:    "400",
				note:        "ТЗ не описывает пути с двойным слешем; главное, чтобы не было 5xx",
			})
		})
	})

	t.Run("empty_list", func(t *testing.T) {
		c := newChecker(t, emptyList)
		c.Assert("status_200", "GET /directory (пустая папка) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, emptyList, http.StatusOK)
		})
		c.Assert("content_type_json", "GET /directory (пустая папка) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, emptyList)
		})
		c.Assert("is_empty_array", "GET /directory (пустая папка) => Тело ответа ровно [] (не null)", func(t *testing.T) {
			emptyList.mustBeOK(t)
			arr, err := emptyList.jsonArray()
			if err != nil {
				t.Errorf("Ожидался пустой массив [], но %v", err)
				return
			}
			if len(arr) != 0 {
				t.Errorf("Ожидался пустой массив, получено %d элементов", len(arr))
			}
		})
	})

	t.Run("list_nonexistent", func(t *testing.T) {
		c := newChecker(t, ghostList)
		c.Assert("status_404", "GET /directory (папки нет) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, ghostList, http.StatusNotFound)
		})
		c.Assert("error_body", "GET /directory (папки нет) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, ghostList)
		})
	})

	t.Run("list_missing_path", func(t *testing.T) {
		c := newChecker(t, listNoPath)
		c.Assert("status_400", "GET /directory без параметра path => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, listNoPath, http.StatusBadRequest)
		})
		c.Assert("error_body", "GET /directory без параметра path => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, listNoPath)
		})
	})

	t.Run("non_recursive", func(t *testing.T) {
		c := newChecker(t, finalList)
		c.Assert("no_nested", "GET /directory (папка группы) => листинг нерекурсивный: вложенная папка sub1/deep/ в нём отсутствует", func(t *testing.T) {
			list := mustResourceList(t, finalList)
			if _, found := findByName(list, "deep"); found {
				t.Errorf("В листинге папки есть ресурс deep из вложенной папки sub1/. Имена: %s", namesOf(list))
			}
		})
	})

	t.Run("list_fields", func(t *testing.T) {
		c := newChecker(t, finalList)
		c.Assert("file_type", "GET /directory => у файла f.txt type равен FILE", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, finalList), "f.txt")
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
		})
		c.Assert("file_size", "GET /directory => у файла f.txt size равен 5", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, finalList), "f.txt")
			if !o.HasSize {
				t.Error("У файла нет поля size")
				return
			}
			if o.Size != 5 {
				t.Errorf("Ожидался size 5, получен %d", o.Size)
			}
		})
		c.Assert("file_path", "GET /directory => у файла f.txt path это путь папки группы", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, finalList), "f.txt")
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Assert("dir_type", "GET /directory => у папки sub1 type равен DIRECTORY", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, finalList), "sub1")
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Assert("dir_no_size", "GET /directory => у папки sub1 нет поля size", func(t *testing.T) {
			o := needByName(t, mustResourceList(t, finalList), "sub1")
			if o.HasSize {
				t.Errorf("У папки не должно быть поля size, получено %d", o.Size)
			}
		})
	})

	// Листинг корня: ТЗ не уточняет, допустим ли пустой path.
	t.Run("root_list", func(t *testing.T) {
		c := newChecker(t, rootList)
		c.Soft().Assert("status", "GET /directory (пустой path, корень) => HTTP статус код 200", func(t *testing.T) {
			applyStatusRule(t, rootList, statusRule{
				pass:        statusIn(http.StatusOK),
				alternative: statusIn(http.StatusBadRequest),
				passText:    "200",
				note:        "в ТЗ пустой path для листинга корня не описан",
			})
		})
		c.Soft().Assert("contains_group", "GET /directory (пустой path, корень) => в корне есть папка группы", func(t *testing.T) {
			rootList.mustBeOK(t)
			if rootList.status != http.StatusOK {
				skipNotApplicable(t, "статус ответа %d, а не 200: содержимое корня не проверяется", rootList.status)
			}
			list := mustResourceList(t, rootList)
			needByName(t, list, strings.TrimSuffix(base, "/"))
		})
	})

	t.Run("unicode", func(t *testing.T) {
		c := newChecker(t, unicodeCreate)
		c.Assert("status_201", "POST /directory (кириллица и пробелы в имени) => HTTP статус код 201", func(t *testing.T) {
			expectStatus(t, unicodeCreate, http.StatusCreated)
		})
		c.Soft().Assert("name", "POST /directory (кириллица и пробелы в имени) => name совпадает с созданным", func(t *testing.T) {
			o := mustResource(t, unicodeCreate)
			switch o.Name {
			case unicodeName:
				return
			case unicodeName + "/":
				skipAlternative(t, "name папки содержит / на конце, основной вариант: без /")
			default:
				t.Errorf("Ожидался name %q, получен %q", unicodeName, o.Name)
			}
		})
	})
}
