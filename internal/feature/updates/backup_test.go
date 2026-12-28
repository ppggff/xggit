package updates

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo"
)

func TestBackupUsesOriginalNormalBoundsAndOpaqueCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "window.json")
	empty := func() (mygo.WindowState, bool) { return mygo.WindowState{}, false }
	b := Backup{Directory: dir, Workspace: dir, Window: empty}
	files, err := b.StateFiles([]byte("settings"), []byte("session"))
	if err != nil || len(files) != 5 || string(files[0].Data) != "settings" || string(files[1].Data) != "session" || files[2].Exists || files[3].Exists || files[4].Exists {
		t.Fatal(files, err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("window.json", `{"main":{"Width":900,"Height":620,"X":19,"Y":9,"Maximized":true}}`)
	write("catalog.json", "future-format")
	write(collaboration.StorageFile, "existing")
	if _, err = b.StateFiles(nil, nil); err == nil {
		t.Fatal("unavailable store")
	}
	b.CollaborationBackup = func() func(io.Writer) error {
		return func(w io.Writer) error { _, err := io.WriteString(w, "export"); return err }
	}
	b.Window = func() (mygo.WindowState, bool) {
		return mygo.WindowState{Width: 1600, Height: 1200, FullScreen: true}, true
	}
	files, err = b.StateFiles(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]mygo.WindowState
	if err = json.Unmarshal(files[2].Data, &out); err != nil {
		t.Fatal(err)
	}
	m := out["main"]
	var buf bytes.Buffer
	if m.Width != 900 || m.X != 19 || m.Maximized || !m.FullScreen || !files[3].Exists || string(files[3].Data) != "future-format" || !files[4].Exists || files[4].WriteBackup(&buf) != nil || buf.String() != "export" {
		t.Fatal(m)
	}
	write("window.json", "unreadable")
	if files, err = b.StateFiles(nil, nil); err != nil || json.Unmarshal(files[2].Data, &out) != nil || out["main"].Width != 1600 {
		t.Fatal(files, err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = b.StateFiles(nil, nil); err == nil {
		t.Fatal("unreadable window file")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	b.Directory = path
	write("window.json", "ordinary file")
	if _, err = b.StateFiles(nil, nil); err == nil {
		t.Fatal("invalid catalog path")
	}
}
