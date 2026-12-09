package buildinfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledReleaseNotesFollowExecutable(t *testing.T) {
	base := t.TempDir()
	fixture := func(name, notes string) (string, string) {
		t.Helper()
		dir := filepath.Join(base, name+".app", "Contents")
		exe, notesFile := filepath.Join(dir, "MacOS", "xggit"), filepath.Join(dir, "Resources", "ReleaseNotes.md")
		for path, data := range map[string]string{exe: "", notesFile: notes} {
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(data), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return exe, notesFile
	}
	old, notesFile := fixture("old", "# 旧版\n")
	next, _ := fixture("new", "# 新版\n")
	alias := filepath.Join(base, "xggit")
	if err := os.Symlink(old, alias); err != nil {
		t.Fatal(err)
	}
	if readReleaseNotes(alias) != "# 旧版\n" || readReleaseNotes(next) != "# 新版\n" {
		t.Fatal("notes did not follow the executable's bundle")
	}
	for _, invalid := range []string{"\xff", strings.Repeat("a", 1+(64<<10))} {
		if err := os.WriteFile(notesFile, []byte(invalid), 0644); err != nil {
			t.Fatal(err)
		}
		if readReleaseNotes(old) != "" {
			t.Fatal("displayed invalid or oversized release notes")
		}
	}
	if err := os.Remove(notesFile); err != nil {
		t.Fatal(err)
	}
	if readReleaseNotes(old) != "" {
		t.Fatal("bundle without notes reused another bundle's notes")
	}
}
