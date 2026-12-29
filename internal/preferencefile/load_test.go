package preferencefile

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadKeepsOldSnapshotsAndRepairsInvalidFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	openers := []string{"one", "two"}
	defaults := func() File[int, string, int, int] { return Defaults[int, string, int, int](openers) }
	v, err := Read(path, defaults)
	if err != nil || v.Sidebar != 235 || v.History != 290 || v.Files != 270 || v.Recent == nil || v.Stars == nil {
		t.Fatal(v, err)
	}
	v.ToolbarOrder[0] = "changed"
	if openers[0] != "one" {
		t.Fatal("lent default toolbar")
	}
	data := []byte(`{"Sidebar":99,"Files":5,"History":1,"Recent":null,"Stars":null,"ActiveRepo":"repo","OpenSessions":["page"]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	v, err = Read(path, defaults)
	if err != nil || v.Sidebar != 235 || v.Files != 270 || v.History != 290 || v.Recent == nil || v.Stars == nil || v.ActiveRepo != "repo" || !slices.Equal(v.OpenSessions, []string{"page"}) {
		t.Fatal(v, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("read changed legacy file")
	}
	if err := os.WriteFile(path, []byte(`{"ActiveRepo":"partial","Recent":{"r":[{"Target":"partial"}]},"Files":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	v, err = Read(path, defaults)
	if err == nil || v.ActiveRepo != "" || v.Files != 270 || len(v.Recent) != 0 {
		t.Fatal(v, err)
	}
}
func TestSettingsDirectoryPriority(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", "override")
	if Path("qa", "standard") != filepath.Join("qa", "settings.json") || Path("", "standard") != filepath.Join("override", "settings.json") {
		t.Fatal("QA or environment priority")
	}
	t.Setenv("XGGIT_STATE_DIR", "")
	if Path("", "standard") != filepath.Join("standard", "settings.json") {
		t.Fatal("packaged default")
	}
	dir, err := os.UserConfigDir()
	if err == nil && Path("", "") != filepath.Join(dir, "xggit", "settings.json") {
		t.Fatal("user default")
	}
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "home"} {
		t.Setenv(key, "")
	}
	if _, err := os.UserConfigDir(); err != nil && Path("", "") != "" {
		t.Fatal("missing user directory produced a relative settings file")
	}
}
