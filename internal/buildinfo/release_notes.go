package buildinfo

import (
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// BundledReleaseNotes reads the installed build's notes at startup, before an
// in-app update can replace the bundle on disk.
func BundledReleaseNotes() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	return readReleaseNotes(executable)
}

func readReleaseNotes(executable string) string {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return ""
	}
	macos := filepath.Dir(resolved)
	contents := filepath.Dir(macos)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(filepath.Dir(contents)) != ".app" {
		return ""
	}
	path := filepath.Join(contents, "Resources", "ReleaseNotes.md")
	info, err := os.Lstat(path)
	const limit = 64 << 10
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	notes, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(notes) > limit || !utf8.Valid(notes) {
		return ""
	}
	return string(notes)
}
