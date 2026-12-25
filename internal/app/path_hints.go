package app

import (
	"path"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/pathlabel"
)

// Count suffixes only for repeated names, once per file list, never per frame.
// The first uncommon suffix identifies the nearest distinguishing directory.
func distinguishingPaths(files []gitread.File) map[string]string {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return pathlabel.Hints(paths)
}

// Preserve the first distinguishing directory and the actual basename.
func shortPathHint(hint string) string {
	dir, rest, ok := strings.Cut(hint, "/")
	if ok && strings.Contains(rest, "/") {
		return dir + "/…/" + path.Base(hint)
	}
	return hint
}
