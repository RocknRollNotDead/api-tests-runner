package cloudfilestorage_test

// Хелперы для работы с объектами ресурсов ({"path","name","size","type"}) и путями.
// Здесь нет вызовов Assert: функции вызываются из assert'ов или готовят данные.

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const (
	typeFile = "FILE"
	typeDir  = "DIRECTORY"
)

// resourceObj это объект ресурса из ответа сервера.
type resourceObj struct {
	Path    string
	Name    string
	Type    string
	HasSize bool  // true, если в JSON есть поле size со значением (null считаем отсутствием)
	Size    int64 // значение size, если HasSize
}

func parseResource(v any) (resourceObj, error) {
	var r resourceObj

	obj, ok := v.(map[string]any)
	if !ok {
		return r, errors.New("элемент не является JSON-объектом")
	}
	if r.Path, ok = obj["path"].(string); !ok {
		return r, errors.New("поле `path` отсутствует или не является строкой")
	}
	if r.Name, ok = obj["name"].(string); !ok {
		return r, errors.New("поле `name` отсутствует или не является строкой")
	}
	if r.Type, ok = obj["type"].(string); !ok {
		return r, errors.New("поле `type` отсутствует или не является строкой")
	}
	if sz, found := obj["size"]; found && sz != nil {
		f, isNum := sz.(float64)
		if !isNum {
			return r, errors.New("поле `size` не является числом")
		}
		r.HasSize = true
		r.Size = int64(f)
	}
	return r, nil
}

// resource разбирает тело ответа как один объект ресурса.
func (r *result) resource() (resourceObj, error) {
	v, err := r.jsonValue()
	if err != nil {
		return resourceObj{}, fmt.Errorf("тело ответа не является валидным JSON: %w", err)
	}
	return parseResource(v)
}

// resourceList разбирает тело ответа как массив объектов ресурсов.
func (r *result) resourceList() ([]resourceObj, error) {
	arr, err := r.jsonArray()
	if err != nil {
		return nil, err
	}
	list := make([]resourceObj, 0, len(arr))
	for i, item := range arr {
		o, err := parseResource(item)
		if err != nil {
			return nil, fmt.Errorf("элемент массива №%d: %w", i, err)
		}
		list = append(list, o)
	}
	return list, nil
}

// mustResource возвращает объект ресурса из ответа или прерывает assert.
func mustResource(t *testing.T, r *result) resourceObj {
	t.Helper()
	r.mustBeOK(t)
	o, err := r.resource()
	if err != nil {
		t.Fatalf("Тело ответа не соответствует объекту ресурса: %v", err)
	}
	return o
}

// mustResourceList возвращает список ресурсов из ответа 200 или прерывает assert.
func mustResourceList(t *testing.T, r *result) []resourceObj {
	t.Helper()
	r.mustBeOK(t)
	if r.status != 200 {
		t.Fatalf("Ожидался статус код 200, получен %d%s", r.status, statusHint(r))
	}
	list, err := r.resourceList()
	if err != nil {
		t.Fatalf("Тело ответа не соответствует списку ресурсов: %v", err)
	}
	return list
}

// findByName ищет ресурс по имени (завершающий / в имени не учитывается).
func findByName(list []resourceObj, name string) (resourceObj, bool) {
	want := strings.TrimSuffix(name, "/")
	for _, o := range list {
		if strings.TrimSuffix(o.Name, "/") == want {
			return o, true
		}
	}
	return resourceObj{}, false
}

// needByName возвращает ресурс из списка или прерывает assert с перечнем имён.
func needByName(t *testing.T, list []resourceObj, name string) resourceObj {
	t.Helper()
	if o, ok := findByName(list, name); ok {
		return o
	}
	t.Fatalf("В списке нет ресурса с именем %q. Имена в списке: %s", name, namesOf(list))
	return resourceObj{}
}

func namesOf(list []resourceObj) string {
	names := make([]string, 0, len(list))
	for i, o := range list {
		if i >= 20 {
			names = append(names, "...")
			break
		}
		names = append(names, o.Name)
	}
	return "[" + strings.Join(names, ", ") + "]"
}

// normPath убирает ведущий слеш: в ТЗ путь выглядит как "folder/", но допускаем "/folder/".
func normPath(p string) string {
	return strings.TrimPrefix(p, "/")
}

func samePath(got, want string) bool {
	return normPath(got) == normPath(want)
}

// ---------- Подготовка данных группы ----------

// groupFolder возвращает путь уникальной папки группы в корне пользователя: "t_<группа>_<случайная строка>/".
func groupFolder(group string) string {
	path := "t_" + group + "_" + randomString(lowerAlnum, 6) + "/"
	trackFolder(path) // запоминаем папку, чтобы удалить её в конце прогона
	return path
}

// pathQ собирает параметры запроса из одной пары.
func pathQ(key, value string) url.Values {
	return url.Values{key: {value}}
}

// mkdir создаёт папку: POST /directory?path=...
func (cl *client) mkdir(path string) *result {
	return cl.post("/directory", pathQ("path", path))
}

// listDir возвращает содержимое папки: GET /directory?path=...
func (cl *client) listDir(path string) *result {
	return cl.get("/directory", pathQ("path", path))
}
