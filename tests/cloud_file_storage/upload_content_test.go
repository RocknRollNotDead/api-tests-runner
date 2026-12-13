package cloudfilestorage_test

// Группа upload, часть 2: имена файлов, бинарные и большие файлы.
// Число assert'ов: 18 (юникод 3, спецсимволы 3, бинарный файл 3, 2 МБ 3, 10 МБ 2,
// пустой файл 2, имя с ../ 1, очень длинное имя 1).
//
// О размерах. Ответ 413 от nginx не считается ошибкой приложения: такой лимит часто стоит
// перед приложением, и ТЗ максимум не задаёт. Файл 2 МБ обязан загружаться (у Spring по умолчанию
// лимит 1 МБ), а файл 10 МБ проверяется мягко.

import (
	crand "crypto/rand"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zhukovsd/roadmap-projects-api-test-runner/tests"
)

// randomBytes возвращает n случайных байт. В dry-run память не тратим: возвращается nil.
func randomBytes(n int) []byte {
	if tests.IsDryRun() {
		return nil
	}
	b := make([]byte, n)
	_, _ = crand.Read(b)
	return b
}

// uploadTimeout то же, что upload, но с заданным таймаутом (для больших файлов).
func (cl *client) uploadTimeout(folder string, files []uploadFile, timeout time.Duration) *result {
	contentType, body := buildMultipart(*uploadField, files)
	return cl.do(reqSpec{
		method:      http.MethodPost,
		path:        "/resource",
		query:       url.Values{"path": {folder}},
		contentType: contentType,
		body:        body,
		timeout:     timeout,
	})
}

// downloadTimeout то же, что download, но с заданным таймаутом.
func (cl *client) downloadTimeout(path string, timeout time.Duration) *result {
	return cl.do(reqSpec{
		method:  http.MethodGet,
		path:    "/resource/download",
		query:   pathQ("path", path),
		timeout: timeout,
	})
}

// serverIsProxy: заголовок Server говорит, что ответ дал прокси, а не приложение.
func serverIsProxy(r *result) bool {
	server := strings.ToLower(r.header.Get("Server"))
	return strings.Contains(server, "nginx") || strings.Contains(server, "envoy") || strings.Contains(server, "cloudflare")
}

// uploadRejectedByProxy: ответ 413 дал прокси (nginx отвечает HTML-страницей и заголовком Server).
func uploadRejectedByProxy(r *result) bool {
	if r == nil || r.err != nil || r.status != http.StatusRequestEntityTooLarge {
		return false
	}
	isHTML := strings.HasPrefix(strings.ToLower(r.header.Get("Content-Type")), "text/html")
	return serverIsProxy(r) || isHTML
}

// expectLargeUpload: файл 2 МБ обязан загружаться. 413 от прокси это «не определено».
func expectLargeUpload(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	switch {
	case r.status == http.StatusCreated:
		return
	case uploadRejectedByProxy(r):
		skipUndetermined(t, "ответ 413 от прокси (Server: %q): лимит размера тела настроен перед приложением, это не ошибка приложения", r.header.Get("Server"))
	default:
		t.Errorf("Ожидался статус код 201, получен %d%s. Подсказка: файл 2 МБ должен загружаться; "+
			"у Spring по умолчанию лимит 1 МБ (настройки spring.servlet.multipart.max-file-size и spring.servlet.multipart.max-request-size)%s",
			r.status, statusHint(r), uploadFieldHint(r))
	}
}

// bigUploadOutcome: для файла 10 МБ любой отказ 4xx это «не определено», 5xx не от прокси это ошибка.
func bigUploadOutcome(t *testing.T, r *result) {
	t.Helper()
	r.mustBeOK(t)
	switch {
	case r.status == http.StatusCreated:
		return
	case r.status >= 400 && r.status < 500:
		skipUndetermined(t, "получен статус %d: максимальный размер файла в ТЗ не задан (лимит приложения или прокси), ошибкой не считаем", r.status)
	case r.status >= 500 && serverIsProxy(r):
		skipUndetermined(t, "получен статус %d от прокси (Server: %q), это не ошибка приложения", r.status, r.header.Get("Server"))
	default:
		t.Errorf("Получен статус %d%s. Ожидалось 201 (или 4xx, если размер ограничен)", r.status, statusHint(r))
	}
}

func uploadContent(t *testing.T) {
	base := groupFolder("upc")
	clientA.mkdir(base)

	// --- Данные ---
	const unicodeName = "Файл тест.txt"
	unicodeData := []byte("содержимое файла с кириллицей в имени")

	const specialName = "a+b#c%d&e;f.txt"
	specialData := []byte("special chars in name")

	binData := make([]byte, 256) // все возможные значения байта
	for i := range binData {
		binData[i] = byte(i)
	}

	mediumData := randomBytes(2 << 20) // 2 МБ
	bigData := randomBytes(10 << 20)   // 10 МБ

	longName := strings.Repeat("a", 296) + ".txt" // 300 символов

	// --- Запросы по порядку ---
	uniUp := clientA.upload(base, []uploadFile{{name: unicodeName, content: unicodeData}})
	uniDl := clientA.download(base + unicodeName)

	spUp := clientA.upload(base, []uploadFile{{name: specialName, content: specialData}})
	spDl := clientA.download(base + specialName)

	binUp := clientA.upload(base, []uploadFile{{name: "all-bytes.bin", content: binData}})
	binDl := clientA.download(base + "all-bytes.bin")

	mediumUp := clientA.uploadTimeout(base, []uploadFile{{name: "medium.bin", content: mediumData}}, bigTimeout)
	mediumDl := clientA.downloadTimeout(base+"medium.bin", bigTimeout)

	bigUp := clientA.uploadTimeout(base, []uploadFile{{name: "big.bin", content: bigData}}, bigTimeout)
	bigDl := clientA.downloadTimeout(base+"big.bin", bigTimeout)

	emptyUp := clientA.upload(base, []uploadFile{{name: "empty.txt", content: []byte{}}})
	emptyDl := clientA.download(base + "empty.txt")

	travUp := clientA.upload(base, []uploadFile{{name: "../evil.txt", content: []byte("x")}})

	longUp := clientA.upload(base, []uploadFile{{name: longName, content: []byte("x")}})

	t.Run("unicode_name", func(t *testing.T) {
		c := newChecker(t, uniUp)
		c.Assert("status_201", "POST /resource (файл с кириллицей и пробелом в имени) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, uniUp, http.StatusCreated, uploadFieldHint(uniUp))
		})
		c.Assert("name", "POST /resource (файл с кириллицей и пробелом в имени) => name совпадает с именем файла", func(t *testing.T) {
			o := mustSingleCreated(t, uniUp)
			if o.Name != unicodeName {
				t.Errorf("Ожидался name %q, получен %q", unicodeName, o.Name)
			}
		})

		cDl := newChecker(t, uniDl)
		cDl.Assert("roundtrip", "GET /resource/download (файл с кириллицей в имени) => скачанные байты совпадают с загруженными", func(t *testing.T) {
			expectDownloadEquals(t, uniDl, unicodeData)
		})
	})

	t.Run("special_chars", func(t *testing.T) {
		c := newChecker(t, spUp)
		c.Assert("status_201", "POST /resource (файл a+b#c%d&e;f.txt) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, spUp, http.StatusCreated, uploadFieldHint(spUp))
		})
		c.Assert("name", "POST /resource (файл a+b#c%d&e;f.txt) => name совпадает с именем файла", func(t *testing.T) {
			o := mustSingleCreated(t, spUp)
			if o.Name != specialName {
				t.Errorf("Ожидался name %q, получен %q", specialName, o.Name)
			}
		})

		cDl := newChecker(t, spDl)
		cDl.Assert("roundtrip", "GET /resource/download (файл a+b#c%d&e;f.txt) => скачанные байты совпадают с загруженными", func(t *testing.T) {
			expectDownloadEquals(t, spDl, specialData)
		})
	})

	t.Run("binary", func(t *testing.T) {
		c := newChecker(t, binUp)
		c.Assert("status_201", "POST /resource (файл со всеми 256 значениями байта) => HTTP статус код 201", func(t *testing.T) {
			expectStatusHint(t, binUp, http.StatusCreated, uploadFieldHint(binUp))
		})
		c.Assert("size", "POST /resource (файл со всеми 256 значениями байта) => size равен 256", func(t *testing.T) {
			o := mustSingleCreated(t, binUp)
			if !o.HasSize || o.Size != 256 {
				t.Errorf("Ожидался size 256, получен %d (поле size есть: %v)", o.Size, o.HasSize)
			}
		})

		cDl := newChecker(t, binDl)
		cDl.Assert("sha256", "GET /resource/download (файл со всеми 256 значениями байта) => sha256 совпадает с загруженным", func(t *testing.T) {
			expectDownloadEquals(t, binDl, binData)
		})
	})

	t.Run("medium_2mb", func(t *testing.T) {
		c := newChecker(t, mediumUp)
		c.Assert("status_201", "POST /resource (файл 2 МБ) => HTTP статус код 201", func(t *testing.T) {
			expectLargeUpload(t, mediumUp)
		})
		c.Assert("size", "POST /resource (файл 2 МБ) => size равен 2 МБ", func(t *testing.T) {
			if uploadRejectedByProxy(mediumUp) {
				skipNotApplicable(t, "файл 2 МБ отклонён прокси (413), размер не проверяется")
			}
			o := mustSingleCreated(t, mediumUp)
			if !o.HasSize || o.Size != int64(len(mediumData)) {
				t.Errorf("Ожидался size %d, получен %d (поле size есть: %v)", len(mediumData), o.Size, o.HasSize)
			}
		})

		cDl := newChecker(t, mediumDl)
		cDl.Assert("sha256", "GET /resource/download (файл 2 МБ) => sha256 совпадает с загруженным", func(t *testing.T) {
			if uploadRejectedByProxy(mediumUp) {
				skipNotApplicable(t, "файл 2 МБ отклонён прокси (413), скачивать нечего")
			}
			expectDownloadEquals(t, mediumDl, mediumData)
		})
	})

	t.Run("big_10mb", func(t *testing.T) {
		c := newChecker(t, bigUp)
		c.Soft().Assert("status", "POST /resource (файл 10 МБ) => HTTP статус код 201 (отказ 4xx из-за лимита размера не считается ошибкой)", func(t *testing.T) {
			bigUploadOutcome(t, bigUp)
		})

		cDl := newChecker(t, bigDl)
		cDl.Soft().Assert("sha256", "GET /resource/download (файл 10 МБ) => если файл загрузился, sha256 совпадает с загруженным", func(t *testing.T) {
			bigUp.mustBeOK(t)
			if bigUp.status != http.StatusCreated {
				skipNotApplicable(t, "файл 10 МБ не загружен (статус %d): сравнивать нечего", bigUp.status)
			}
			expectDownloadEquals(t, bigDl, bigData)
		})
	})

	t.Run("empty_file", func(t *testing.T) {
		c := newChecker(t, emptyUp)
		c.Soft().Assert("status", "POST /resource (файл 0 байт) => HTTP статус код 201", func(t *testing.T) {
			applyStatusRule(t, emptyUp, statusRule{
				pass:      statusIn(http.StatusCreated),
				tolerated: statusIn(http.StatusBadRequest),
				passText:  "201",
				note:      "по ответу автора пустой файл допустим, отказ 400 логичен, но не соответствует ТЗ",
			})
		})

		cDl := newChecker(t, emptyDl)
		cDl.Soft().Assert("size_zero", "POST /resource и GET /resource/download (файл 0 байт) => size равен 0 и скачивается пустой файл", func(t *testing.T) {
			emptyUp.mustBeOK(t)
			if emptyUp.status != http.StatusCreated {
				skipNotApplicable(t, "пустой файл не загружен (статус %d): размер не проверяется", emptyUp.status)
			}
			o := mustSingleCreated(t, emptyUp)
			if !o.HasSize || o.Size != 0 {
				t.Errorf("Ожидался size 0, получен %d (поле size есть: %v)", o.Size, o.HasSize)
			}
			expectDownloadEquals(t, emptyDl, []byte{})
		})
	})

	t.Run("traversal_name", func(t *testing.T) {
		c := newChecker(t, travUp)
		c.Soft().Assert("safe", "POST /resource (имя файла ../evil.txt) => при отказе 4xx, а при успехе path не содержит ..", func(t *testing.T) {
			travUp.mustBeOK(t)
			if travUp.status >= 500 {
				skipTolerated(t, "получен статус %d: ТЗ не описывает имена с .., но лучше ответить 4xx, а не падать с 5xx", travUp.status)
			}
			if travUp.status/100 != 2 {
				return // отказ 4xx допустим
			}
			list, err := travUp.resourceList()
			if err != nil {
				t.Errorf("Тело ответа не соответствует массиву ресурсов: %v", err)
				return
			}
			for _, o := range list {
				if strings.Contains(o.Path, "..") || strings.Contains(o.Name, "..") {
					t.Errorf("Файл с именем ../evil.txt сохранён с подозрительным путём: path %q, name %q", o.Path, o.Name)
				}
			}
		})
	})

	t.Run("long_name", func(t *testing.T) {
		c := newChecker(t, longUp)
		c.Soft().Assert("status", "POST /resource (имя файла 300 символов) => HTTP статус код 201 или 4xx", func(t *testing.T) {
			applyStatusRule(t, longUp, statusRule{
				pass:      statusEither(statusIn(http.StatusCreated), statusClass(4)),
				tolerated: statusClass(5),
				passText:  "201 или 4xx",
				note:      "ТЗ не задаёт максимальную длину имени, но лучше ответить 400, а не падать с 5xx",
			})
		})
	})
}
