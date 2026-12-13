package cloudfilestorage_test

// Группа resource: GET /resource?path=... (информация о файле или папке).
// Число assert'ов: 23 (файл 7, папка 5, файл и папка с одним именем 4, не найден 2,
// папка не найдена 1, без path 2, пустой path 1, файл как папка 1).

import (
	"net/http"
	"strings"
	"testing"
)

func resourceGroup(t *testing.T) {
	base := groupFolder("res")

	// Подготовка: папка группы, файл info.txt (5 байт) и пустая папка dirinfo/.
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{{name: "info.txt", content: []byte("hello")}})
	clientA.mkdir(base + "dirinfo/")

	infoFile := clientA.info(base + "info.txt")
	infoDir := clientA.info(base + "dirinfo/")

	// Файл и папка с одинаковым именем "same" сосуществуют.
	sameFile := clientA.upload(base, []uploadFile{{name: "same", content: []byte("file")}})
	sameDir := clientA.mkdir(base + "same/")
	lookupFile := clientA.info(base + "same")
	lookupDir := clientA.info(base + "same/")

	notFound := clientA.info(base + "missing.txt")
	dirNotFound := clientA.info(base + "missingdir/")
	missingPath := clientA.get("/resource", nil)
	emptyPath := clientA.info("")
	fileAsDir := clientA.info(base + "info.txt/")

	t.Run("file", func(t *testing.T) {
		c := newChecker(t, infoFile)
		c.Assert("status_200", "GET /resource (файл) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, infoFile, http.StatusOK)
		})
		c.Assert("content_type_json", "GET /resource (файл) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, infoFile)
		})
		c.Assert("name", "GET /resource (файл) => name равен info.txt", func(t *testing.T) {
			o := mustInfo(t, infoFile)
			if o.Name != "info.txt" {
				t.Errorf("Ожидался name %q, получен %q", "info.txt", o.Name)
			}
		})
		c.Assert("path", "GET /resource (файл) => path это путь папки, в которой лежит файл", func(t *testing.T) {
			o := mustInfo(t, infoFile)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Soft().Assert("path_format", "GET /resource (файл) => path без ведущего / (формат из ТЗ: folder/)", func(t *testing.T) {
			o := mustInfo(t, infoFile)
			if strings.HasPrefix(o.Path, "/") {
				skipAlternative(t, "path %q начинается с /; в ТЗ пути пишутся без ведущего /", o.Path)
			}
		})
		c.Assert("size", "GET /resource (файл) => size равен 5", func(t *testing.T) {
			o := mustInfo(t, infoFile)
			if !o.HasSize {
				t.Error("У файла нет поля size")
				return
			}
			if o.Size != 5 {
				t.Errorf("Ожидался size 5, получен %d", o.Size)
			}
		})
		c.Assert("type", "GET /resource (файл) => type равен FILE", func(t *testing.T) {
			o := mustInfo(t, infoFile)
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
		})
	})

	t.Run("dir", func(t *testing.T) {
		c := newChecker(t, infoDir)
		c.Assert("status_200", "GET /resource (папка, путь с / на конце) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, infoDir, http.StatusOK)
		})
		c.Assert("type", "GET /resource (папка) => type равен DIRECTORY", func(t *testing.T) {
			o := mustInfo(t, infoDir)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Soft().Assert("name", "GET /resource (папка) => name равен dirinfo (без / на конце)", func(t *testing.T) {
			o := mustInfo(t, infoDir)
			switch o.Name {
			case "dirinfo":
				return
			case "dirinfo/":
				skipAlternative(t, "name папки содержит / на конце, основной вариант: без /")
			default:
				t.Errorf("Ожидался name %q, получен %q", "dirinfo", o.Name)
			}
		})
		c.Assert("path", "GET /resource (папка) => path это путь папки, в которой лежит папка", func(t *testing.T) {
			o := mustInfo(t, infoDir)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Assert("no_size", "GET /resource (папка) => у папки нет поля size", func(t *testing.T) {
			o := mustInfo(t, infoDir)
			if o.HasSize {
				t.Errorf("У папки не должно быть поля size, получено %d", o.Size)
			}
		})
	})

	t.Run("same_name", func(t *testing.T) {
		cFile := newChecker(t, sameFile)
		cFile.Assert("file_created", "POST /resource (файл same) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, sameFile, http.StatusCreated, uploadFieldHint(sameFile))
		})

		cDir := newChecker(t, sameDir)
		cDir.Assert("dir_created", "POST /directory (папка same/ рядом с файлом same) => HTTP статус код 201", func(t *testing.T) {
			expectStatus(t, sameDir, http.StatusCreated)
		})

		cLookupFile := newChecker(t, lookupFile)
		cLookupFile.Assert("lookup_file", "GET /resource (путь без /) => это файл (type FILE)", func(t *testing.T) {
			o := mustInfo(t, lookupFile)
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
		})

		cLookupDir := newChecker(t, lookupDir)
		cLookupDir.Assert("lookup_dir", "GET /resource (путь с / на конце) => это папка (type DIRECTORY)", func(t *testing.T) {
			o := mustInfo(t, lookupDir)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
	})

	t.Run("not_found", func(t *testing.T) {
		c := newChecker(t, notFound)
		c.Assert("status_404", "GET /resource (файла нет) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, notFound, http.StatusNotFound)
		})
		c.Assert("error_body", "GET /resource (файла нет) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, notFound)
		})
	})

	t.Run("dir_not_found", func(t *testing.T) {
		c := newChecker(t, dirNotFound)
		c.Assert("status_404", "GET /resource (папки нет, путь с / на конце) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, dirNotFound, http.StatusNotFound)
		})
	})

	t.Run("missing_path", func(t *testing.T) {
		c := newChecker(t, missingPath)
		c.Assert("status_400", "GET /resource без параметра path => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, missingPath, http.StatusBadRequest)
		})
		c.Assert("error_body", "GET /resource без параметра path => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, missingPath)
		})
	})

	// Пустой path: в ТЗ не описан отдельно от отсутствующего.
	t.Run("empty_path", func(t *testing.T) {
		c := newChecker(t, emptyPath)
		c.Soft().Assert("status", "GET /resource?path= (пустой path) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, emptyPath, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusEither(statusClass(2), statusClass(4)),
				passText:    "400",
				note:        "в ТЗ пустой path не описан отдельно от отсутствующего",
			})
		})
	})

	// Путь существующего файла со / на конце это уже путь папки: ресурса нет, ответ 404.
	t.Run("file_as_dir", func(t *testing.T) {
		c := newChecker(t, fileAsDir)
		c.Assert("status_404", "GET /resource (путь файла со / на конце) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, fileAsDir, http.StatusNotFound)
		})
	})
}
