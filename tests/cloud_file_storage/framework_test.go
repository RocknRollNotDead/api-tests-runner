package cloudfilestorage_test

// Каркас тестов CLOUD_FILE_STORAGE.
//
// Здесь живёт всё, что нужно любой группе проверок:
//   - checker с методом Assert (аналог tests.Checker из общего пакета, но со своими дампами);
//   - HTTP-клиент с cookiejar и метод do(), который выполняет запрос и готовит безопасный дамп;
//   - проверка доступности деплоя (аналог tests.DeployIsReachable).
//
// ВАЖНО: счётчик total_counter.go считает вызовы метода с именем "Assert" по AST.
// Поэтому метод Assert вызывается только из функций, которые выполняются ровно один раз,
// либо из циклов по слайс-литералам.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/zhukovsd/roadmap-projects-api-test-runner/tests"
)

// ---------- Флаги ----------
// Раннер эти флаги не передаёт, поэтому в проде всегда действуют значения по умолчанию.

var allowPrivate = flag.Bool(
	"allow-private",
	false,
	"Разрешить локальные и приватные адреса деплоя (localhost и т.п.). Только для отладки, раннер этот флаг не передаёт",
)

var uploadField = flag.String(
	"upload-field",
	"object",
	"Имя multipart-поля с файлом при загрузке (POST /resource)",
)

// ---------- Константы ----------

const (
	apiPrefix      = "/api"           // все эндпоинты проекта находятся под этим префиксом
	defaultTimeout = 30 * time.Second // таймаут обычного запроса
	bigTimeout     = 90 * time.Second // таймаут запроса с большим файлом
	timeBudget     = 10 * time.Minute // общий бюджет времени на все запросы прогона
	maxDumpBody    = 2048             // сколько байт тела показываем в дампе запроса/ответа
	maxReadBody    = 64 << 20         // больше этого размера тело ответа не читаем (защита памяти)
)

// ---------- Глобальное состояние ----------

var (
	// deployAvailable становится false, если деплой недоступен: тогда все проверки пропускаются.
	deployAvailable = true

	// Общий бюджет времени: отсчёт начинается с первого запроса.
	budgetOnce sync.Once
	budgetEnd  time.Time

	// Всё, что нужно группе leak (утечка деталей хранилища): тела JSON-ответов и имена записей zip
	// вместе с запросом, на который пришёл ответ (чтобы показать, где именно найдена утечка).
	collectMu         sync.Mutex
	collectedBodies   []collectedResponse
	collectedZipNames []collectedZipName
)

// collectedResponse это JSON-ответ и первая строка запроса, на который он пришёл.
type collectedResponse struct {
	req  string
	body string
}

// collectedZipName это имя записи в zip-архиве и первая строка запроса скачивания.
type collectedZipName struct {
	req  string
	name string
}

// firstLine возвращает первую строку текста (для дампа запроса это «GET /api/... HTTP/1.1»).
func firstLine(s string) string {
	if i := strings.Index(s, "\n"); i >= 0 {
		return s[:i]
	}
	return s
}

func baseURL() string {
	f := flag.Lookup("base-url") // флаг зарегистрирован в общем пакете tests
	if f == nil {
		return ""
	}
	return strings.TrimRight(f.Value.String(), "/")
}

func markUnavailable() {
	deployAvailable = false
}

func budgetError() error {
	budgetOnce.Do(func() {
		budgetEnd = time.Now().Add(timeBudget)
	})
	if time.Now().After(budgetEnd) {
		return fmt.Errorf("превышен общий лимит времени на запросы (%v), запрос не отправлялся", timeBudget)
	}
	return nil
}

// ---------- Результат запроса ----------

type result struct {
	status   int
	header   http.Header
	body     []byte
	err      error  // ошибка транспорта или подготовки запроса
	reqDump  string // безопасный дамп запроса для отчёта
	respDump string // безопасный дамп ответа для отчёта

	jsonDone bool
	jsonVal  any
	jsonErr  error
}

// mustBeOK прерывает текущий assert, если запрос не удалось выполнить.
// Вызывать только внутри assert.
func (r *result) mustBeOK(t *testing.T) {
	t.Helper()
	if r == nil {
		t.Fatal("Внутренняя ошибка теста: нет результата запроса")
	}
	if r.err != nil {
		t.Fatalf("Запрос не выполнен: %v", r.err)
	}
}

// jsonValue разбирает тело ответа как JSON (один раз).
func (r *result) jsonValue() (any, error) {
	if !r.jsonDone {
		r.jsonDone = true
		if len(r.body) == 0 {
			r.jsonErr = errors.New("тело ответа пустое")
		} else {
			r.jsonErr = json.Unmarshal(r.body, &r.jsonVal)
		}
	}
	return r.jsonVal, r.jsonErr
}

// jsonObject возвращает тело ответа как JSON-объект.
func (r *result) jsonObject() (map[string]any, error) {
	v, err := r.jsonValue()
	if err != nil {
		return nil, fmt.Errorf("тело ответа не является валидным JSON: %w", err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("тело ответа не является JSON-объектом")
	}
	return obj, nil
}

// jsonArray возвращает тело ответа как JSON-массив.
func (r *result) jsonArray() ([]any, error) {
	v, err := r.jsonValue()
	if err != nil {
		return nil, fmt.Errorf("тело ответа не является валидным JSON: %w", err)
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, errors.New("тело ответа не является JSON-массивом")
	}
	return arr, nil
}

// ---------- HTTP-клиент ----------

type client struct {
	http *http.Client
}

// newClient создаёт клиента со своим cookiejar. Редиректы не выполняются.
func newClient() *client {
	jar, _ := cookiejar.New(nil)
	return &client{
		http: &http.Client{
			Jar: jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// reqSpec описывает один запрос.
type reqSpec struct {
	method      string
	path        string            // путь БЕЗ префикса /api, например "/auth/sign-up"
	query       url.Values        // параметры запроса (кодируются автоматически)
	rawQuery    string            // готовая строка запроса; если задана, query игнорируется
	contentType string            // заголовок Content-Type (если нужен)
	body        []byte            // тело запроса
	headers     map[string]string // дополнительные заголовки
	timeout     time.Duration     // 0 = defaultTimeout
	noPrefix    bool              // true = не добавлять /api (например, для GET /)
}

func (cl *client) get(path string, query url.Values) *result {
	return cl.do(reqSpec{method: http.MethodGet, path: path, query: query})
}

func (cl *client) postJSON(path string, v any) *result {
	return cl.do(reqSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: "application/json",
		body:        []byte(mustJSON(v)),
	})
}

func (cl *client) postRaw(path, contentType string, body []byte) *result {
	return cl.do(reqSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: contentType,
		body:        body,
	})
}

// post отправляет POST без тела (например, для sign-out).
func (cl *client) post(path string, query url.Values) *result {
	return cl.do(reqSpec{method: http.MethodPost, path: path, query: query})
}

// cookieHeader возвращает значения кук клиента в формате заголовка Cookie.
func (cl *client) cookieHeader() string {
	u, err := url.Parse(baseURL() + apiPrefix + "/")
	if err != nil {
		return ""
	}
	parts := make([]string, 0)
	for _, ck := range cl.http.Jar.Cookies(u) {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	return strings.Join(parts, "; ")
}

// do выполняет запрос. В dry-run сеть не используется: возвращается заглушка со статусом 418.
func (cl *client) do(spec reqSpec) *result {
	res := &result{header: http.Header{}}

	if tests.IsDryRun() {
		res.status = http.StatusTeapot
		return res
	}
	if !deployAvailable {
		res.err = errors.New("деплой недоступен, запрос не отправлялся")
		return res
	}
	if err := budgetError(); err != nil {
		res.err = err
		return res
	}

	target := baseURL()
	if !spec.noPrefix {
		target += apiPrefix
	}
	target += spec.path

	rawQuery := spec.rawQuery
	if rawQuery == "" && spec.query != nil {
		rawQuery = spec.query.Encode()
	}
	if rawQuery != "" {
		target += "?" + rawQuery
	}

	timeout := spec.timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var bodyReader io.Reader
	if spec.body != nil {
		bodyReader = bytes.NewReader(spec.body)
	}

	req, err := http.NewRequestWithContext(ctx, spec.method, target, bodyReader)
	if err != nil {
		res.err = fmt.Errorf("ошибка при создании запроса: %w", err)
		return res
	}
	if spec.contentType != "" {
		req.Header.Set("Content-Type", spec.contentType)
	}
	for k, v := range spec.headers {
		req.Header.Set(k, v)
	}

	res.reqDump = dumpRequest(req, spec.body, cl.http.Jar)

	resp, err := cl.http.Do(req)
	if err != nil {
		res.err = fmt.Errorf("ошибка при отправке запроса: %w", err)
		return res
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxReadBody))
	res.status = resp.StatusCode
	res.header = resp.Header
	res.body = body
	res.respDump = dumpResponse(resp, body)
	if readErr != nil {
		res.err = fmt.Errorf("не удалось прочитать тело ответа: %w", readErr)
	}

	recordResult(res)
	return res
}

// recordResult запоминает JSON-ответы для группы leak.
func recordResult(res *result) {
	if len(res.body) == 0 || len(res.body) > 1<<20 {
		return
	}
	ct := strings.ToLower(res.header.Get("Content-Type"))
	if !strings.HasPrefix(ct, "application/json") {
		return
	}
	collectMu.Lock()
	collectedBodies = append(collectedBodies, collectedResponse{req: firstLine(res.reqDump), body: string(res.body)})
	collectMu.Unlock()
}

// ---------- Безопасные дампы ----------
// Сырой дамп из net/http/httputil для нас опасен: тело целиком раздувает отчёт,
// а байт 0x00 в тексте ломает сохранение отчёта в PostgreSQL (JSONB не принимает \u0000).
// Поэтому тело показываем урезанным, а бинарные данные заменяем на размер и sha256.

func dumpRequest(req *http.Request, body []byte, jar http.CookieJar) string {
	var b strings.Builder
	b.WriteString(req.Method + " " + req.URL.RequestURI() + " HTTP/1.1\n")
	b.WriteString("Host: " + req.URL.Host + "\n")
	b.WriteString(headerLines(req.Header))
	if jar != nil {
		cookies := jar.Cookies(req.URL)
		if len(cookies) > 0 {
			parts := make([]string, 0, len(cookies))
			for _, ck := range cookies {
				parts = append(parts, ck.Name+"="+ck.Value)
			}
			b.WriteString("Cookie: " + strings.Join(parts, "; ") + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(bodyForDump(body))
	return b.String()
}

func dumpResponse(resp *http.Response, body []byte) string {
	var b strings.Builder
	b.WriteString(resp.Proto + " " + resp.Status + "\n")
	b.WriteString(headerLines(resp.Header))
	b.WriteString("\n")
	b.WriteString(bodyForDump(body))
	return b.String()
}

func headerLines(h http.Header) string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for _, k := range keys {
		for _, v := range h[k] {
			b.WriteString(k + ": " + escapeControl(v) + "\n")
		}
	}
	return b.String()
}

// bodyForDump готовит тело для отчёта: текст урезается, бинарные данные заменяются описанием.
func bodyForDump(body []byte) string {
	if len(body) == 0 {
		return ""
	}

	sample := body
	truncated := false
	if len(sample) > maxDumpBody {
		sample = sample[:maxDumpBody]
		truncated = true
	}
	if truncated {
		// При обрезке мы могли разрезать многобайтовый символ UTF-8: отрезаем хвост.
		for i := 0; i < 3 && !utf8.Valid(sample); i++ {
			sample = sample[:len(sample)-1]
		}
	}

	if bytes.IndexByte(sample, 0) >= 0 || !utf8.Valid(sample) {
		return fmt.Sprintf("[бинарные данные: %d байт, sha256=%s]", len(body), sha256Hex(body))
	}

	text := escapeControl(string(sample))
	if truncated {
		text += fmt.Sprintf("\n[обрезано: показано %d байт из %d]", len(sample), len(body))
	}
	return text
}

// escapeControl заменяет управляющие символы (кроме перевода строки и табуляции).
func escapeControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' {
			return -1 // перевод каретки не нужен: оставляем только перевод строки
		}
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			return '·'
		}
		return r
	}, s)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ---------- checker ----------

// checker привязан к одному запросу: его дампы попадают в отчёт каждого assert'а.
type checker struct {
	t    *testing.T
	req  string
	resp string
	soft bool
}

func newChecker(t *testing.T, res *result) *checker {
	c := &checker{t: t}
	if res != nil {
		c.req = res.reqDump
		c.resp = res.respDump
	}
	return c
}

// newCheckerDumps нужен, когда запросов несколько (например, гонка) и дамп собирается вручную.
func newCheckerDumps(t *testing.T, req, resp string) *checker {
	return &checker{t: t, req: req, resp: resp}
}

// Soft возвращает копию checker'а для мягких проверок: c.Soft().Assert(...).
func (c *checker) Soft() *checker {
	cp := *c
	cp.soft = true
	return &cp
}

// Assert регистрирует одну проверку. Внутри fn разрешены t.Error, t.Fatal, t.Skip.
// Вне fn ничего проверять нельзя.
func (c *checker) Assert(name string, desc string, fn func(t *testing.T)) {
	c.t.Helper()

	c.t.Run(name, func(t *testing.T) {
		kind := "STRICT"
		label := "[С] "
		if c.soft {
			kind = "SOFT"
			label = "[М] "
		}
		t.Attr(tests.TestDescriptionAttr, label+desc)
		t.Attr("kind", kind)

		// Дампы в том же формате, что и в общем пакете tests: раннер вырезает их по маркерам.
		t.Log(tests.TestRequestStartMarker)
		t.Log(c.req)
		t.Log(tests.TestRequestEndMarker)
		t.Log(tests.TestResponseStartMarker)
		t.Log(c.resp)
		t.Log(tests.TestResponseEndMarker)

		if tests.IsDryRun() {
			t.SkipNow()
		}
		if !deployAvailable {
			t.Skip("деплой недоступен")
		}
		fn(t)
	})
}

// ---------- Проверка доступности деплоя ----------

// deployIsReachable аналог tests.DeployIsReachable. Отличия: умеет работать с localhost
// при флаге -allow-private и не использует закрытые поля общего пакета.
func deployIsReachable(t *testing.T) {
	var hostErr error
	var res *result

	if !tests.IsDryRun() {
		hostErr = checkHostIsPublic(baseURL())
		if hostErr == nil {
			res = newClient().do(reqSpec{method: http.MethodGet, path: "/", noPrefix: true})
		}
	}

	c := newChecker(t, res)
	c.Assert("deploy is reachable", "Деплой доступен для проверки т.е. имеет публичный IP адрес", func(t *testing.T) {
		if hostErr != nil {
			markUnavailable()
			t.Fatal(hostErr)
		}
		if res == nil {
			markUnavailable()
			t.Fatal("Внутренняя ошибка теста: проверочный запрос не выполнялся")
		}
		if res.err != nil {
			markUnavailable()
			t.Fatal(res.err)
		}
	})
}

// checkHostIsPublic не пускает тесты на локальные и приватные адреса (защита раннера от SSRF).
// При -allow-private проверяется только корректность URL.
func checkHostIsPublic(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("Не удалось разобрать URL: %v", err)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("В URL %q не указан хост", raw)
	}
	if *allowPrivate {
		return nil
	}

	addrs, err := net.LookupHost(host)
	if err != nil {
		return fmt.Errorf("Не найдено адресов для хоста %q: %v", host, err)
	}
	for _, a := range addrs {
		ip := net.ParseIP(a)
		if ip == nil {
			return fmt.Errorf("Недопустимый адрес %q для хоста %q", a, host)
		}
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsPrivate() || ip.IsUnspecified() {
			return fmt.Errorf("Адрес %q недоступен из публичного интернета", a)
		}
	}
	return nil
}
