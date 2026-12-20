package cloudfilestorage_test

// Хелперы загрузки файлов: POST /resource?path=<папка> с телом multipart/form-data.

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/url"
)

// uploadFile это один файл для загрузки.
type uploadFile struct {
	name    string // имя файла в multipart; может содержать подпапки: "sub/inner/x.txt"
	content []byte
}

// buildMultipart собирает тело multipart/form-data. Каждый файл идёт в поле с именем field.
// Возвращает значение заголовка Content-Type (с boundary) и тело.
func buildMultipart(field string, files []uploadFile) (string, []byte) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range files {
		part, err := w.CreateFormFile(field, f.name)
		if err != nil {
			continue
		}
		_, _ = part.Write(f.content)
	}
	_ = w.Close()
	return w.FormDataContentType(), buf.Bytes()
}

// upload загружает файлы в папку folder (путь заканчивается на /).
// Имя multipart-поля берётся из флага -upload-field (по умолчанию object).
func (cl *client) upload(folder string, files []uploadFile) *result {
	contentType, body := buildMultipart(*uploadField, files)
	return cl.do(reqSpec{
		method:      http.MethodPost,
		path:        "/resource",
		query:       url.Values{"path": {folder}},
		contentType: contentType,
		body:        body,
	})
}
