package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayeredIconOnlyDisablesPNGForCompleteBundle(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "xggit.app", "Contents", "MacOS", "xggit")
	resources := filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources")
	if err := os.MkdirAll(resources, 0700); err != nil {
		t.Fatal(err)
	}
	if layeredIconAt(exe) {
		t.Fatal("missing catalog accepted")
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(resources, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("xggit-layered-icon", "xggit\n")
	if layeredIconAt(exe) {
		t.Fatal("marker without catalog accepted")
	}
	write("Assets.car", "")
	if layeredIconAt(exe) {
		t.Fatal("empty catalog accepted")
	}
	// Synthetic bytes test bundle detection only, not Apple compilation.
	write("Assets.car", "synthetic test catalog")
	if !layeredIconAt(exe) {
		t.Fatal("complete bundle not recognized")
	}
	write("xggit-layered-icon", "other\n")
	if layeredIconAt(exe) {
		t.Fatal("foreign marker accepted")
	}
	if layeredIconAt(filepath.Join(root, "xggit")) {
		t.Fatal("CLI treated as bundle")
	}
}

// A legacy ICNS is necessary for Launch Services, but must not disable the
// explicit full-color runtime PNG. Only an actual layered catalog does that.
func TestLegacyICNSKeepsColorPNGOverride(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "xggit.app", "Contents", "MacOS", "xggit")
	resources := filepath.Join(root, "xggit.app", "Contents", "Resources")
	if err := os.MkdirAll(resources, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resources, "xggit.icns"), []byte{'i', 'c', 'n', 's', 0, 0, 0, 12, 0, 0, 0, 0}, 0600); err != nil {
		t.Fatal(err)
	}
	if layeredIconAt(exe) {
		t.Fatal("legacy ICNS disabled full-color runtime override")
	}
}
