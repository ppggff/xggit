package preferencefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteRequiresWritableSettingsPath(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings", "file")
	if Write("", nil) == nil {
		t.Fatal("empty path")
	}
	for _, s := range []string{"old", "new"} {
		if err := Write(p, []byte(s)); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != s {
			t.Fatal(err, string(b))
		}
	}
	if Write(filepath.Join(p, "nested"), nil) == nil {
		t.Fatal("bad directory")
	}
}
