package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
)

// configPlaceholder это маркер в cmd/web/index.html, на место которого подставляется конфигурация.
// В самом файле на этом месте стоит null, поэтому страница остаётся валидным JS, если её открыть напрямую.
const configPlaceholder = "/*__APP_CONFIG__*/ null"

// frontendConfig это то, что приложение сообщает фронтенду: базовый путь API и токен для него.
type frontendConfig struct {
	APIBase string `json:"apiBase"`
	Token   string `json:"token"`
}

// newIndexHandler отдаёт index.html с подставленным конфигом.
// json.Marshal экранирует <, > и &, поэтому значение безопасно вставлять внутрь <script>.
func newIndexHandler(static fs.FS, apiBase, token string) (http.Handler, error) {
	page, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(page, []byte(configPlaceholder)) {
		return nil, errors.New("в index.html не найден маркер " + configPlaceholder)
	}

	cfg, err := json.Marshal(frontendConfig{APIBase: apiBase, Token: token})
	if err != nil {
		return nil, err
	}
	page = bytes.Replace(page, []byte(configPlaceholder), cfg, 1)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store") // в странице лежит токен: не кэшируем
		_, _ = w.Write(page)
	}), nil
}
