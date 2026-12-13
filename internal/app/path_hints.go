package app

import (
	"path"
	"strings"
	"xggit/internal/gitread"
)

// Count suffixes only for repeated names, once per file list, never per frame.
// The first uncommon suffix identifies the nearest distinguishing directory.
func distinguishingPaths(files []gitread.File) map[string]string {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return distinguishingSuffixes(paths)
}

func distinguishingSuffixes(paths []string) map[string]string {
	names := make(map[string]int)
	for _, name := range paths {
		names[path.Base(name)]++
	}
	counts := make(map[string]int)
	for _, name := range paths {
		if names[path.Base(name)] < 2 {
			continue
		}
		for i := 0; i < len(name); i++ {
			if name[i] == '/' {
				counts[name[i+1:]]++
			}
		}
		counts[name]++
	}
	var hints map[string]string
	for _, name := range paths {
		base := path.Base(name)
		if names[base] < 2 {
			continue
		}
		hint := "./" + base
		for i := len(name) - len(base) - 1; i > 0; {
			j := strings.LastIndexByte(name[:i], '/') + 1
			hint = name[j:]
			if counts[hint] == 1 {
				break
			}
			i = j - 1
		}
		if hints == nil {
			hints = make(map[string]string)
		}
		hints[name] = hint
	}
	return hints
}

// Preserve the first distinguishing directory and the actual basename.
func shortPathHint(hint string) string {
	dir, rest, ok := strings.Cut(hint, "/")
	if ok && strings.Contains(rest, "/") {
		return dir + "/…/" + path.Base(hint)
	}
	return hint
}
