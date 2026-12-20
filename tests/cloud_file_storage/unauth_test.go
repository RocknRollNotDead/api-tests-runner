package cloudfilestorage_test

// Группа unauth: все защищённые эндпоинты без сессии должны отвечать 401.
// Число assert'ов: 16 (8 эндпоинтов по 2 проверки).
//
// Параметры запросов валидные, чтобы отличить 401 от 400.
// Тело ответа 401 проверяется мягко: подходит и формат ТЗ, и стандартный ответ Spring Security.

import (
	"net/http"
	"net/url"
	"testing"
)

func unauthGroup(t *testing.T) {
	uploadType, uploadBody := buildMultipart(*uploadField, []uploadFile{{name: "x.txt", content: []byte("x")}})

	cases := []struct {
		name        string
		method      string
		path        string
		query       url.Values
		contentType string
		body        []byte
	}{
		{name: "get_resource", method: http.MethodGet, path: "/resource", query: pathQ("path", "x.txt")},
		{name: "delete_resource", method: http.MethodDelete, path: "/resource", query: pathQ("path", "x.txt")},
		{name: "download", method: http.MethodGet, path: "/resource/download", query: pathQ("path", "x.txt")},
		{name: "move", method: http.MethodPost, path: "/resource/move", query: url.Values{"from": {"a.txt"}, "to": {"b.txt"}}},
		{name: "search", method: http.MethodGet, path: "/resource/search", query: pathQ("query", "x")},
		{name: "upload", method: http.MethodPost, path: "/resource", query: pathQ("path", "x/"), contentType: uploadType, body: uploadBody},
		{name: "get_directory", method: http.MethodGet, path: "/directory", query: pathQ("path", "x/")},
		{name: "create_directory", method: http.MethodPost, path: "/directory", query: pathQ("path", "x/")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := newClient().do(reqSpec{
				method:      tc.method,
				path:        tc.path,
				query:       tc.query,
				contentType: tc.contentType,
				body:        tc.body,
			})
			c := newChecker(t, res)

			c.Assert("status_401", tc.method+" "+tc.path+" без авторизации => HTTP статус код 401", func(t *testing.T) {
				expectStatus(t, res, http.StatusUnauthorized)
			})
			c.Soft().Assert("error_body", tc.method+" "+tc.path+" без авторизации => Тело 401: пустое или любой JSON (формат ТЗ или Spring)", func(t *testing.T) {
				checkAuthErrorBody(t, res)
			})
		})
	}
}
