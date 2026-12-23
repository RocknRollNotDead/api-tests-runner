package cloudfilestorage_test

// Группа download: GET /resource/download?path=... (скачивание файла и папки в виде zip).
// Число assert'ов: 16 (файл 3, папка 6, пустая папка 2, нет файла 2, нет папки 1, без path 1, файл как папка 1).
//
// Содержимое архива сопоставляется по суффиксу пути: тест не предполагает, лежат ли файлы
// в архиве от корня содержимого или внутри каталога с именем папки.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// zipContent это разобранный zip-архив.
type zipContent struct {
	files map[string][]byte // только файлы (записи-папки пропущены)
	names []string          // имена всех записей, включая папки
}

func readZip(body []byte) (*zipContent, error) {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	zc := &zipContent{files: map[string][]byte{}}
	for _, f := range zr.File {
		zc.names = append(zc.names, f.Name)
		// Записи-папки и запись с пустым именем (так приложение отдаёт саму папку) файлами не считаем.
		if f.Name == "" || strings.HasSuffix(f.Name, "/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("не удалось открыть запись %q: %w", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("не удалось прочитать запись %q: %w", f.Name, err)
		}
		zc.files[f.Name] = data
	}
	return zc, nil
}

// find ищет файл в архиве по суффиксу пути ("a.txt" найдёт и "a.txt", и "sub/a.txt").
func (zc *zipContent) find(suffix string) ([]byte, bool) {
	for name, data := range zc.files {
		if name == suffix || strings.HasSuffix(name, "/"+suffix) {
			return data, true
		}
	}
	return nil, false
}

// mustZip проверяет статус 200 и разбирает тело как zip. Вызывать внутри assert.
func mustZip(t *testing.T, r *result) *zipContent {
	t.Helper()
	r.mustBeOK(t)
	if r.status != http.StatusOK {
		t.Fatalf("Ожидался статус код 200, получен %d%s", r.status, statusHint(r))
	}
	zc, err := readZip(r.body)
	if err != nil {
		t.Fatalf("Тело ответа не является валидным zip-архивом: %v (размер тела %d байт)", err, len(r.body))
	}
	return zc
}

// recordZip запоминает имена записей архива для группы leak.
func recordZip(r *result) {
	if r.err != nil || r.status != http.StatusOK {
		return
	}
	zc, err := readZip(r.body)
	if err != nil {
		return
	}
	req := firstLine(r.reqDump)
	collectMu.Lock()
	for _, name := range zc.names {
		collectedZipNames = append(collectedZipNames, collectedZipName{req: req, name: name})
	}
	collectMu.Unlock()
}

func downloadGroup(t *testing.T) {
	base := groupFolder("dl")
	fileData := []byte("download me: содержимое для скачивания")

	// --- Подготовка: файл, папка sub/ с вложенной inner/ и пустая папка ---
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{
		{name: "dl.txt", content: fileData},
		{name: "sub/a.txt", content: []byte("aaa")},
		{name: "sub/inner/b.txt", content: []byte("bbb inner")},
	})
	clientA.mkdir(base + "emptyd/")

	// --- Запросы ---
	fileDl := clientA.download(base + "dl.txt")
	dirDl := clientA.download(base + "sub/")
	recordZip(dirDl)
	emptyDirDl := clientA.download(base + "emptyd/")
	notFound := clientA.download(base + "nope.txt")
	dirNotFound := clientA.download(base + "nopedir/")
	missingPath := clientA.get("/resource/download", nil)
	fileAsDir := clientA.download(base + "dl.txt/")

	t.Run("file", func(t *testing.T) {
		c := newChecker(t, fileDl)
		c.Assert("status_200", "GET /resource/download (файл) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, fileDl, http.StatusOK)
		})
		c.Assert("content_type_octet", "GET /resource/download (файл) => HTTP заголовок Content-Type начинается с application/octet-stream", func(t *testing.T) {
			fileDl.mustBeOK(t)
			ct := fileDl.header.Get("Content-Type")
			if !strings.HasPrefix(strings.ToLower(ct), "application/octet-stream") {
				t.Errorf("Ожидался Content-Type %q, получен %q", "application/octet-stream", ct)
			}
		})
		c.Assert("bytes_sha256", "GET /resource/download (файл) => скачанные байты совпадают с загруженными (sha256)", func(t *testing.T) {
			expectDownloadEquals(t, fileDl, fileData)
		})
	})

	t.Run("dir", func(t *testing.T) {
		c := newChecker(t, dirDl)
		c.Assert("status_200", "GET /resource/download (папка) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, dirDl, http.StatusOK)
		})
		c.Assert("content_type", "GET /resource/download (папка) => Content-Type равен application/octet-stream или application/zip", func(t *testing.T) {
			dirDl.mustBeOK(t)
			ct := strings.ToLower(dirDl.header.Get("Content-Type"))
			if !strings.HasPrefix(ct, "application/octet-stream") && !strings.HasPrefix(ct, "application/zip") {
				t.Errorf("Ожидался Content-Type application/octet-stream или application/zip, получен %q", dirDl.header.Get("Content-Type"))
			}
		})
		c.Assert("valid_zip", "GET /resource/download (папка) => тело ответа валидный zip-архив", func(t *testing.T) {
			mustZip(t, dirDl)
		})
		c.Assert("file_a_content", "GET /resource/download (папка) => в архиве есть a.txt с верным содержимым", func(t *testing.T) {
			zc := mustZip(t, dirDl)
			data, ok := zc.find("a.txt")
			if !ok {
				t.Fatalf("В архиве нет файла a.txt. Записи: %v", zc.names)
			}
			if string(data) != "aaa" {
				t.Errorf("Содержимое a.txt в архиве %q, ожидалось %q", string(data), "aaa")
			}
		})
		c.Assert("file_nested_content", "GET /resource/download (папка) => в архиве есть inner/b.txt с верным содержимым", func(t *testing.T) {
			zc := mustZip(t, dirDl)
			data, ok := zc.find("inner/b.txt")
			if !ok {
				t.Fatalf("В архиве нет файла inner/b.txt. Записи: %v", zc.names)
			}
			if string(data) != "bbb inner" {
				t.Errorf("Содержимое inner/b.txt в архиве %q, ожидалось %q", string(data), "bbb inner")
			}
		})
		c.Assert("no_extra_files", "GET /resource/download (папка) => в архиве ровно два файла, лишних нет", func(t *testing.T) {
			zc := mustZip(t, dirDl)
			if len(zc.files) != 2 {
				t.Errorf("Ожидалось 2 файла в архиве, найдено %d. Записи: %v", len(zc.files), zc.names)
			}
		})
	})

	// Пустая папка: правильный ответ 200 и пустой архив, 404 логичен, но не соответствует ответу автора.
	t.Run("empty_dir", func(t *testing.T) {
		c := newChecker(t, emptyDirDl)
		c.Soft().Assert("status", "GET /resource/download (пустая папка) => HTTP статус код 200", func(t *testing.T) {
			applyStatusRule(t, emptyDirDl, statusRule{
				pass:      statusIn(http.StatusOK),
				tolerated: statusIn(http.StatusNotFound),
				passText:  "200",
				note:      "по ответу автора пустая папка скачивается как пустой архив",
			})
		})
		c.Soft().Assert("valid_zip", "GET /resource/download (пустая папка) => при 200 тело валидный zip без файлов", func(t *testing.T) {
			emptyDirDl.mustBeOK(t)
			if emptyDirDl.status != http.StatusOK {
				skipNotApplicable(t, "статус ответа %d, а не 200: архив не проверяется", emptyDirDl.status)
			}
			zc := mustZip(t, emptyDirDl)
			if len(zc.files) != 0 {
				t.Errorf("В архиве пустой папки не должно быть файлов, найдено %d: %v", len(zc.files), zc.names)
			}
		})
	})

	t.Run("not_found", func(t *testing.T) {
		c := newChecker(t, notFound)
		c.Assert("status_404", "GET /resource/download (файла нет) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, notFound, http.StatusNotFound)
		})
		c.Assert("error_body", "GET /resource/download (файла нет) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, notFound)
		})
	})

	t.Run("dir_not_found", func(t *testing.T) {
		c := newChecker(t, dirNotFound)
		c.Assert("status_404", "GET /resource/download (папки нет) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, dirNotFound, http.StatusNotFound)
		})
	})

	t.Run("missing_path", func(t *testing.T) {
		c := newChecker(t, missingPath)
		c.Assert("status_400", "GET /resource/download без параметра path => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, missingPath, http.StatusBadRequest)
		})
	})

	// Путь со / на конце это путь папки: папка скачивается как архив. Для пути файла со / ТЗ ничего не уточняет,
	// поэтому 200 (архив) и 404 оба считаются нормой.
	t.Run("file_as_dir", func(t *testing.T) {
		c := newChecker(t, fileAsDir)
		c.Soft().Assert("status", "GET /resource/download (путь файла со / на конце) => HTTP статус код 200 или 404", func(t *testing.T) {
			applyStatusRule(t, fileAsDir, statusRule{
				pass:        statusEither(statusIn(http.StatusOK), statusIn(http.StatusNotFound)),
				alternative: statusClass(4),
				passText:    "200 или 404",
				note:        "ТЗ не описывает скачивание по пути файла со / на конце",
			})
		})
	})
}
