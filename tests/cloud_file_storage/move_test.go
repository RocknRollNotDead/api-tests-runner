package cloudfilestorage_test

// Группа move: POST /resource/move?from=...&to=... (переименование и перемещение).
// Число assert'ов: 51 (переименование файла 9, перемещение файла 5, переименование папки 8,
// конфликт файлов 4, конфликт папок 3, префикс dir10 2, нет from 2, нет параметров 4,
// папка в себя 2, в несуществующую папку 3, файл в путь со / 2, from равен to 2,
// папка в путь без / 2, файл и папка с одним именем 3).
//
// Все данные группы создаются одним запросом загрузки, затем запросы выполняются по порядку,
// а проверки идут после.

import (
	"bytes"
	"net/http"
	"net/url"
	"testing"
)

// move перемещает или переименовывает ресурс.
func (cl *client) move(from, to string) *result {
	return cl.post("/resource/move", url.Values{"from": {from}, "to": {to}})
}

// fileIntactAt: по этому пути скачивается файл с ожидаемым содержимым.
func fileIntactAt(r *result, want []byte) bool {
	return r != nil && r.err == nil && r.status == http.StatusOK && bytes.Equal(r.body, want)
}

func moveGroup(t *testing.T) {
	base := groupFolder("mv")

	renameData := []byte("rename me")
	moveData := []byte("move me")
	selfData := []byte("self data")
	tmData := []byte("to missing folder")
	fsData := []byte("file to slash path")
	spData := []byte("same path")
	dtfData := []byte("dir to file path")
	cxData := []byte("coexist data")

	// --- Подготовка: все данные группы ---
	clientA.mkdir(base)
	clientA.upload(base, []uploadFile{
		{name: "old.txt", content: renameData},
		{name: "m.txt", content: moveData},
		{name: "fa/x.txt", content: []byte("fa x")},
		{name: "fa/s/y.txt", content: []byte("fa y")},
		{name: "1", content: []byte("one")},
		{name: "2", content: []byte("two")},
		{name: "d1/c1.txt", content: []byte("c1")},
		{name: "d2/c2.txt", content: []byte("c2")},
		{name: "dir1/p.txt", content: []byte("p")},
		{name: "dir10/q.txt", content: []byte("q")},
		{name: "self/f.txt", content: selfData},
		{name: "tm.txt", content: tmData},
		{name: "fs.txt", content: fsData},
		{name: "sp.txt", content: spData},
		{name: "dtf/c.txt", content: dtfData},
		{name: "cx.txt", content: cxData},
	})
	clientA.mkdir(base + "target/")
	clientA.mkdir(base + "cname/")

	// --- Запросы по порядку ---
	// 1. Переименование файла
	mvRename := clientA.move(base+"old.txt", base+"new.txt")
	renameNewInfo := clientA.info(base + "new.txt")
	renameNewDl := clientA.download(base + "new.txt")
	renameOldInfo := clientA.info(base + "old.txt")

	// 2. Перемещение файла в другую папку
	mvMove := clientA.move(base+"m.txt", base+"target/m.txt")
	moveNewDl := clientA.download(base + "target/m.txt")
	moveOldInfo := clientA.info(base + "m.txt")

	// 3. Переименование папки с вложенными файлами
	mvDir := clientA.move(base+"fa/", base+"fb/")
	dirChildNew := clientA.download(base + "fb/x.txt")
	dirNestedNew := clientA.download(base + "fb/s/y.txt")
	dirOldInfo := clientA.info(base + "fa/")
	dirOldChild := clientA.info(base + "fa/x.txt")

	// 4. Конфликт файлов: перемещение 2 в 1
	mvConflictFiles := clientA.move(base+"2", base+"1")
	srcFile2 := clientA.download(base + "2")
	dstFile1 := clientA.download(base + "1")

	// 5. Конфликт папок: перемещение d2/ в d1/
	mvConflictDirs := clientA.move(base+"d2/", base+"d1/")
	dstDirChild := clientA.download(base + "d1/c1.txt")
	srcDirChild := clientA.download(base + "d2/c2.txt")

	// 6. Переименование dir1/ не затрагивает dir10/
	clientA.move(base+"dir1/", base+"dirX/")
	sibInfo := clientA.info(base + "dir10/")
	sibChild := clientA.download(base + "dir10/q.txt")

	// 7. Нет ресурса from
	mvFromMissing := clientA.move(base+"ghost.txt", base+"ghost2.txt")

	// 8. Нет параметров
	mvNoParams := clientA.post("/resource/move", nil)
	mvOnlyFrom := clientA.post("/resource/move", pathQ("from", base+"sp.txt"))
	mvOnlyTo := clientA.post("/resource/move", pathQ("to", base+"sp2.txt"))

	// 9. Папка внутрь самой себя
	mvSelf := clientA.move(base+"self/", base+"self/inner/")
	selfOld := clientA.download(base + "self/f.txt")
	selfNew := clientA.download(base + "self/inner/f.txt")

	// 10. Перемещение в несуществующую папку
	mvMissingFolder := clientA.move(base+"tm.txt", base+"newfolder/tm.txt")
	tmNew := clientA.download(base + "newfolder/tm.txt")
	tmOld := clientA.download(base + "tm.txt")

	// 11. Файл на путь со / на конце
	mvFileToSlash := clientA.move(base+"fs.txt", base+"somedir/")
	fsOld := clientA.download(base + "fs.txt")
	fsNew := clientA.download(base + "somedir/fs.txt")

	// 12. from равен to
	mvSamePath := clientA.move(base+"sp.txt", base+"sp.txt")
	spDl := clientA.download(base + "sp.txt")

	// 13. Папка на путь без / на конце
	mvDirToFile := clientA.move(base+"dtf/", base+"dtfile")
	dtfDl := clientA.download(base + "dtf/c.txt")

	// 14. Файл переименован в имя, которое занято папкой
	mvCoexist := clientA.move(base+"cx.txt", base+"cname")
	coexistDir := clientA.info(base + "cname/")
	coexistFile := clientA.download(base + "cname")

	t.Run("rename_file", func(t *testing.T) {
		c := newChecker(t, mvRename)
		c.Assert("status_200", "POST /resource/move (переименование файла) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, mvRename, http.StatusOK)
		})
		c.Assert("content_type_json", "POST /resource/move (переименование файла) => HTTP заголовок Content-Type начинается с application/json", func(t *testing.T) {
			expectJSONContentType(t, mvRename)
		})
		c.Assert("body_name", "POST /resource/move (переименование файла) => name равен new.txt", func(t *testing.T) {
			o := mustInfo(t, mvRename)
			if o.Name != "new.txt" {
				t.Errorf("Ожидался name %q, получен %q", "new.txt", o.Name)
			}
		})
		c.Assert("body_path", "POST /resource/move (переименование файла) => path не изменился (папка группы)", func(t *testing.T) {
			o := mustInfo(t, mvRename)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})
		c.Assert("body_type", "POST /resource/move (переименование файла) => type равен FILE", func(t *testing.T) {
			o := mustInfo(t, mvRename)
			if o.Type != typeFile {
				t.Errorf("Ожидался type %q, получен %q", typeFile, o.Type)
			}
		})
		c.Assert("body_size", "POST /resource/move (переименование файла) => size сохранился", func(t *testing.T) {
			o := mustInfo(t, mvRename)
			if !o.HasSize || o.Size != int64(len(renameData)) {
				t.Errorf("Ожидался size %d, получен %d (поле size есть: %v)", len(renameData), o.Size, o.HasSize)
			}
		})

		cInfo := newChecker(t, renameNewInfo)
		cInfo.Assert("new_info_200", "GET /resource (новое имя файла) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, renameNewInfo, http.StatusOK)
		})
		cDl := newChecker(t, renameNewDl)
		cDl.Assert("new_content", "GET /resource/download (новое имя файла) => содержимое сохранилось", func(t *testing.T) {
			expectDownloadEquals(t, renameNewDl, renameData)
		})
		cOld := newChecker(t, renameOldInfo)
		cOld.Assert("old_404", "GET /resource (старое имя файла) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, renameOldInfo, http.StatusNotFound)
		})
	})

	t.Run("move_file", func(t *testing.T) {
		c := newChecker(t, mvMove)
		c.Assert("status_200", "POST /resource/move (файл в другую папку) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, mvMove, http.StatusOK)
		})
		c.Assert("body_path", "POST /resource/move (файл в другую папку) => path равен новой папке target/", func(t *testing.T) {
			o := mustInfo(t, mvMove)
			if !samePath(o.Path, base+"target/") {
				t.Errorf("Ожидался path %q, получен %q", base+"target/", o.Path)
			}
		})
		c.Assert("body_name", "POST /resource/move (файл в другую папку) => name не изменился", func(t *testing.T) {
			o := mustInfo(t, mvMove)
			if o.Name != "m.txt" {
				t.Errorf("Ожидался name %q, получен %q", "m.txt", o.Name)
			}
		})

		cDl := newChecker(t, moveNewDl)
		cDl.Assert("content_at_new", "GET /resource/download (новое место файла) => содержимое сохранилось", func(t *testing.T) {
			expectDownloadEquals(t, moveNewDl, moveData)
		})
		cOld := newChecker(t, moveOldInfo)
		cOld.Assert("old_404", "GET /resource (старое место файла) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, moveOldInfo, http.StatusNotFound)
		})
	})

	t.Run("rename_dir", func(t *testing.T) {
		c := newChecker(t, mvDir)
		c.Assert("status_200", "POST /resource/move (переименование папки) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, mvDir, http.StatusOK)
		})
		c.Assert("body_type", "POST /resource/move (переименование папки) => type равен DIRECTORY", func(t *testing.T) {
			o := mustInfo(t, mvDir)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		c.Soft().Assert("body_name", "POST /resource/move (переименование папки) => name равен fb (без / на конце)", func(t *testing.T) {
			o := mustInfo(t, mvDir)
			switch o.Name {
			case "fb":
				return
			case "fb/":
				skipAlternative(t, "name папки содержит / на конце, основной вариант: без /")
			default:
				t.Errorf("Ожидался name %q, получен %q", "fb", o.Name)
			}
		})
		c.Assert("body_path", "POST /resource/move (переименование папки) => path не изменился (папка группы)", func(t *testing.T) {
			o := mustInfo(t, mvDir)
			if !samePath(o.Path, base) {
				t.Errorf("Ожидался path %q, получен %q", base, o.Path)
			}
		})

		cChild := newChecker(t, dirChildNew)
		cChild.Assert("child_at_new", "GET /resource/download (fb/x.txt) после переименования папки => файл доступен, содержимое то же", func(t *testing.T) {
			expectDownloadEquals(t, dirChildNew, []byte("fa x"))
		})
		cNested := newChecker(t, dirNestedNew)
		cNested.Assert("nested_child_at_new", "GET /resource/download (fb/s/y.txt) после переименования папки => вложенный файл доступен", func(t *testing.T) {
			expectDownloadEquals(t, dirNestedNew, []byte("fa y"))
		})
		cOldDir := newChecker(t, dirOldInfo)
		cOldDir.Assert("old_dir_404", "GET /resource (fa/) после переименования папки => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, dirOldInfo, http.StatusNotFound)
		})
		cOldChild := newChecker(t, dirOldChild)
		cOldChild.Assert("old_child_404", "GET /resource (fa/x.txt) после переименования папки => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, dirOldChild, http.StatusNotFound)
		})
	})

	// Файлы 1 и 2: переименование 2 в 1 не должно затирать оригинал 1.
	t.Run("conflict_files", func(t *testing.T) {
		c := newChecker(t, mvConflictFiles)
		c.Assert("status_409", "POST /resource/move (файл 2 в существующий файл 1) => HTTP статус код 409", func(t *testing.T) {
			expectStatus(t, mvConflictFiles, http.StatusConflict)
		})
		c.Assert("error_body", "POST /resource/move (файл 2 в существующий файл 1) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, mvConflictFiles)
		})

		cSrc := newChecker(t, srcFile2)
		cSrc.Assert("src_intact", "GET /resource/download (файл 2) после отклонённого перемещения => файл цел", func(t *testing.T) {
			expectDownloadEquals(t, srcFile2, []byte("two"))
		})
		cDst := newChecker(t, dstFile1)
		cDst.Assert("dst_intact", "GET /resource/download (файл 1) после отклонённого перемещения => оригинал не затёрт", func(t *testing.T) {
			expectDownloadEquals(t, dstFile1, []byte("one"))
		})
	})

	t.Run("conflict_dirs", func(t *testing.T) {
		c := newChecker(t, mvConflictDirs)
		c.Assert("status_409", "POST /resource/move (папка d2/ в существующую d1/) => HTTP статус код 409", func(t *testing.T) {
			expectStatus(t, mvConflictDirs, http.StatusConflict)
		})

		cDst := newChecker(t, dstDirChild)
		cDst.Assert("dst_children_intact", "GET /resource/download (d1/c1.txt) после отклонённого перемещения => содержимое d1/ цело", func(t *testing.T) {
			expectDownloadEquals(t, dstDirChild, []byte("c1"))
		})
		cSrc := newChecker(t, srcDirChild)
		cSrc.Assert("src_children_intact", "GET /resource/download (d2/c2.txt) после отклонённого перемещения => содержимое d2/ цело", func(t *testing.T) {
			expectDownloadEquals(t, srcDirChild, []byte("c2"))
		})
	})

	t.Run("prefix_dir10", func(t *testing.T) {
		cInfo := newChecker(t, sibInfo)
		cInfo.Assert("dir10_info_200", "GET /resource (dir10/) после переименования dir1/ => папка с похожим именем цела", func(t *testing.T) {
			expectStatus(t, sibInfo, http.StatusOK)
		})
		cChild := newChecker(t, sibChild)
		cChild.Assert("dir10_child_intact", "GET /resource/download (dir10/q.txt) после переименования dir1/ => файл цел", func(t *testing.T) {
			expectDownloadEquals(t, sibChild, []byte("q"))
		})
	})

	t.Run("from_missing", func(t *testing.T) {
		c := newChecker(t, mvFromMissing)
		c.Assert("status_404", "POST /resource/move (from не существует) => HTTP статус код 404", func(t *testing.T) {
			expectStatus(t, mvFromMissing, http.StatusNotFound)
		})
		c.Assert("error_body", "POST /resource/move (from не существует) => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, mvFromMissing)
		})
	})

	t.Run("no_params", func(t *testing.T) {
		c := newChecker(t, mvNoParams)
		c.Assert("status_400", "POST /resource/move без параметров => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, mvNoParams, http.StatusBadRequest)
		})
		c.Assert("error_body", "POST /resource/move без параметров => Тело ответа JSON с полем message (строка)", func(t *testing.T) {
			checkErrorBody(t, mvNoParams)
		})

		cFrom := newChecker(t, mvOnlyFrom)
		cFrom.Assert("only_from_status_400", "POST /resource/move только с from => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, mvOnlyFrom, http.StatusBadRequest)
		})
		cTo := newChecker(t, mvOnlyTo)
		cTo.Assert("only_to_status_400", "POST /resource/move только с to => HTTP статус код 400", func(t *testing.T) {
			expectStatus(t, mvOnlyTo, http.StatusBadRequest)
		})
	})

	// Папку нельзя переместить внутрь самой себя.
	t.Run("into_itself", func(t *testing.T) {
		c := newChecker(t, mvSelf)
		c.Soft().Assert("status", "POST /resource/move (папка внутрь самой себя) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, mvSelf, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusEither(statusIn(http.StatusConflict), statusClass(4)),
				passText:    "400",
				note:        "папку нельзя переместить внутрь самой себя: 409 или другой 4xx тоже логичны",
			})
		})

		req, resp := joinDumps(selfOld, selfNew)
		cData := newCheckerDumps(t, req, resp)
		cData.Assert("data_not_lost", "GET /resource/download после перемещения папки в себя => файл self/f.txt не потерян (по старому или новому пути)", func(t *testing.T) {
			selfOld.mustBeOK(t)
			selfNew.mustBeOK(t)
			if !fileIntactAt(selfOld, selfData) && !fileIntactAt(selfNew, selfData) {
				t.Errorf("Файл self/f.txt потерян: по старому пути статус %d, по новому %d", selfOld.status, selfNew.status)
			}
		})
	})

	// Перемещение в несуществующую папку: автор ожидает неявное создание папки.
	t.Run("to_missing_folder", func(t *testing.T) {
		c := newChecker(t, mvMissingFolder)
		c.Soft().Assert("status", "POST /resource/move (в несуществующую папку) => HTTP статус код 200 (папка создаётся неявно)", func(t *testing.T) {
			applyStatusRule(t, mvMissingFolder, statusRule{
				pass:        statusIn(http.StatusOK),
				alternative: statusIn(http.StatusNotFound),
				passText:    "200",
				note:        "по ответу автора папка назначения создаётся неявно, 404 тоже логичен",
			})
		})

		cNew := newChecker(t, tmNew)
		cNew.Soft().Assert("new_path_content", "GET /resource/download (newfolder/tm.txt) после перемещения => файл доступен по новому пути", func(t *testing.T) {
			mvMissingFolder.mustBeOK(t)
			if mvMissingFolder.status != http.StatusOK {
				skipNotApplicable(t, "статус перемещения %d, а не 200: новый путь не проверяется", mvMissingFolder.status)
			}
			expectDownloadEquals(t, tmNew, tmData)
		})

		req, resp := joinDumps(tmOld, tmNew)
		cData := newCheckerDumps(t, req, resp)
		cData.Assert("source_not_lost", "GET /resource/download после перемещения в несуществующую папку => файл не потерян (по старому или новому пути)", func(t *testing.T) {
			tmOld.mustBeOK(t)
			tmNew.mustBeOK(t)
			if !fileIntactAt(tmOld, tmData) && !fileIntactAt(tmNew, tmData) {
				t.Errorf("Файл tm.txt потерян: по старому пути статус %d, по новому %d", tmOld.status, tmNew.status)
			}
		})
	})

	// Файл нельзя превратить в папку: путь назначения со / на конце.
	t.Run("file_to_slash_path", func(t *testing.T) {
		c := newChecker(t, mvFileToSlash)
		c.Soft().Assert("status", "POST /resource/move (файл на путь со / на конце) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, mvFileToSlash, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusClass(4),
				passText:    "400",
				note:        "превращать файл в папку нельзя: другой 4xx тоже логичен",
			})
		})

		req, resp := joinDumps(fsOld, fsNew)
		cData := newCheckerDumps(t, req, resp)
		cData.Assert("source_not_lost", "GET /resource/download после перемещения файла на путь со / на конце => файл не потерян", func(t *testing.T) {
			fsOld.mustBeOK(t)
			fsNew.mustBeOK(t)
			if !fileIntactAt(fsOld, fsData) && !fileIntactAt(fsNew, fsData) {
				t.Errorf("Файл fs.txt потерян: по старому пути статус %d, в somedir/ статус %d", fsOld.status, fsNew.status)
			}
		})
	})

	t.Run("same_path", func(t *testing.T) {
		c := newChecker(t, mvSamePath)
		c.Soft().Assert("status", "POST /resource/move (from равен to) => HTTP статус код 409", func(t *testing.T) {
			applyStatusRule(t, mvSamePath, statusRule{
				pass:        statusIn(http.StatusConflict),
				alternative: statusIn(http.StatusOK),
				passText:    "409",
				note:        "перемещение на самого себя: 200 тоже допустим",
			})
		})

		cData := newChecker(t, spDl)
		cData.Assert("file_intact", "GET /resource/download после перемещения на тот же путь => файл цел", func(t *testing.T) {
			expectDownloadEquals(t, spDl, spData)
		})
	})

	// Папку нельзя превратить в файл: путь назначения без / на конце.
	t.Run("dir_to_file_path", func(t *testing.T) {
		c := newChecker(t, mvDirToFile)
		c.Soft().Assert("status", "POST /resource/move (папка на путь без / на конце) => HTTP статус код 400", func(t *testing.T) {
			applyStatusRule(t, mvDirToFile, statusRule{
				pass:        statusIn(http.StatusBadRequest),
				alternative: statusClass(4),
				passText:    "400",
				note:        "превращать папку в файл нельзя: другой 4xx тоже логичен",
			})
		})

		cData := newChecker(t, dtfDl)
		cData.Assert("source_not_lost", "GET /resource/download (dtf/c.txt) после перемещения папки на путь без / => файл папки цел", func(t *testing.T) {
			expectDownloadEquals(t, dtfDl, dtfData)
		})
	})

	// Файл cx.txt переименован в cname, а папка cname/ уже есть: это не конфликт.
	t.Run("coexist", func(t *testing.T) {
		c := newChecker(t, mvCoexist)
		c.Assert("status_200", "POST /resource/move (файл в имя, занятое папкой cname/) => HTTP статус код 200", func(t *testing.T) {
			expectStatus(t, mvCoexist, http.StatusOK)
		})

		cDir := newChecker(t, coexistDir)
		cDir.Assert("dir_intact", "GET /resource (cname/) после переименования файла в cname => папка цела", func(t *testing.T) {
			o := mustInfo(t, coexistDir)
			if o.Type != typeDir {
				t.Errorf("Ожидался type %q, получен %q", typeDir, o.Type)
			}
		})
		cFile := newChecker(t, coexistFile)
		cFile.Assert("file_at_new", "GET /resource/download (cname) после переименования => файл доступен с прежним содержимым", func(t *testing.T) {
			expectDownloadEquals(t, coexistFile, cxData)
		})
	})
}
