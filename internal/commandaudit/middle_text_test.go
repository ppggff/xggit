package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMiddleTextPrimitiveExceptionDoesNotAdmitAuthority(t *testing.T) {
	for _, source := range []string{
		`import u "github.com/egoist/mygo/ui";func MiddleText(c *u.Context){c.Services().WriteClipboard("x")}`,
		`func MiddleText(value string, write func(string)){write(value)}`,
		`import u "github.com/egoist/mygo/ui";func MiddleText(c *u.Context){u.ReadBitmapFile("x")}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "placeholder.go", fixture)
		dir := filepath.Join(root, "internal/viewui")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "middle_text.go"), []byte("package viewui\n"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "UI component") {
			t.Fatal("text primitive exception admitted authority", source)
		}
	}
}
