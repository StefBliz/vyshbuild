package main

import (
	"archive/zip"
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path"
	"strings"

	"vyshbuild/internal/api"
)

func check(name string, data []byte) (bool, string) {
	if len(bytes.TrimSpace(data)) == 0 {
		return false, "Файл пуст"
	}
	switch path.Ext(name) {
	case ".go":
		if strings.HasSuffix(name, "_test.go") {
			return false, "Тестовый файл не входит в сборку"
		}
		found, err := hasMain(name, data)
		if err != nil {
			return false, err.Error()
		}
		if !found {
			return false, "Нужны package main и func main() без параметров и результата"
		}
		return true, "Синтаксис Go корректен, найдена func main()"
	case ".zip", ".ZIP":
		return checkZip(data)
	default:
		return false, "Ожидался файл .go или .zip"
	}
}

func hasMain(name string, data []byte) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	if file.Name.Name != "main" {
		return false, nil
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil || fn.Body == nil {
			continue
		}
		if fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 && fn.Type.TypeParams == nil {
			return true, nil
		}
	}
	return false, nil
}

func checkZip(data []byte) (bool, string) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false, "Не удалось открыть ZIP"
	}
	if len(z.File) > 500 {
		return false, "В архиве больше 500 записей"
	}
	remaining := int64(api.Limit)
	found := false
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ".go") || strings.HasSuffix(f.Name, "_test.go") {
			continue
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return false, "Исходники превышают 8 МиБ"
		}
		src, err := f.Open()
		if err != nil {
			return false, "Не удалось открыть исходник"
		}
		b, err := io.ReadAll(io.LimitReader(src, remaining+1))
		src.Close()
		remaining -= int64(len(b))
		if err != nil || remaining < 0 {
			return false, "Повреждён или слишком велик исходник"
		}
		ok, err := hasMain(f.Name, b)
		if err != nil {
			return false, err.Error()
		}
		found = found || ok
	}
	if !found {
		return false, "В ZIP нет программы Go с функцией main"
	}
	return true, "ZIP проверен. Синтаксис Go корректен, найдена точка входа"
}
