package app

// Native mount. Decide when macOS can render the layered icon from the running bundle.

import (
	"os"
	"path/filepath"
)

func bundledLayeredIcon() bool {
	executable, err := os.Executable()
	return err == nil && layeredIconAt(executable)
}

// Legacy ICNS bundles still set the full-color PNG at runtime. Only a
// successfully compiled layered icon should use system rendering alone.
func layeredIconAt(executable string) bool {
	macos := filepath.Dir(executable)
	if filepath.Base(macos) != "MacOS" {
		return false
	}
	resources := filepath.Join(filepath.Dir(macos), "Resources")
	marker, err := os.ReadFile(filepath.Join(resources, "xggit-layered-icon"))
	if err != nil || string(marker) != "xggit\n" {
		return false
	}
	catalog, err := os.Stat(filepath.Join(resources, "Assets.car"))
	return err == nil && catalog.Mode().IsRegular() && catalog.Size() > 0
}
