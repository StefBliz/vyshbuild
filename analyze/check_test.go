package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"vyshbuild/internal/api"
)

const program = "package main; func main() {}"

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		label, name, src string
		want             bool
	}{
		{"valid", "main.go", program, true},
		{"test file", "main_test.go", program, false},
		{"library", "lib.go", "package lib; func main() {}", false},
		{"comment", "main.go", "package main; // func main() {}", false},
		{"method", "main.go", "package main; type T int; func (T) main() {}", false},
		{"parameter", "main.go", "package main; func main(x int) {}", false},
		{"result", "main.go", "package main; func main() int { return 1 }", false},
		{"no body", "main.go", "package main; func main()", false},
		{"generic", "main.go", "package main; func main[T any]() {}", false},
		{"syntax", "main.go", "package main; func main(){", false},
		{"empty", "main.go", "", false},
		{"whitespace", "main.go", "  \n", false},
		{"broken zip", "a.zip", "broken", false},
		{"unsupported", "a.txt", program, false},
	} {
		t.Run(c.label, func(t *testing.T) {
			ok, msg := check(c.name, []byte(c.src))
			if ok != c.want || msg == "" {
				t.Fatalf("success=%v: %s", ok, msg)
			}
		})
	}
}

func TestZip(t *testing.T) {
	many := map[string]string{"main.go": program}
	for i := 0; i < 500; i++ {
		many[fmt.Sprint(i)] = ""
	}
	for _, c := range []struct {
		label string
		files map[string]string
		want  bool
	}{
		{"nested", map[string]string{"src/main.go": program, "src/lib.go": "package main"}, true},
		{"ignore tests", map[string]string{"main.go": program, "bad_test.go": "broken"}, true},
		{"only tests", map[string]string{"main_test.go": program}, false},
		{"readme", map[string]string{"README.md": program}, false},
		{"syntax in second file", map[string]string{"main.go": program, "bad.go": "broken"}, false},
		{"empty", nil, false},
		{"too many entries", many, false},
		{"unpacked limit", map[string]string{"main.go": program, "lib.go": "package main" + strings.Repeat(" ", api.Limit)}, false},
	} {
		t.Run(c.label, func(t *testing.T) {
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for name, src := range c.files {
				f, err := z.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Write([]byte(src)); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if ok, msg := check("task.zip", buf.Bytes()); ok != c.want || msg == "" {
				t.Fatalf("success=%v: %s", ok, msg)
			}
		})
	}
}
