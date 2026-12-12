package app

import (
	"path"
	"strings"
	"xggit/internal/gitread"
)

// Count suffixes only for repeated names, once per file list, never per frame.
// The first uncommon suffix identifies the nearest distinguishing directory.
func distinguishingPaths(files []gitread.File) map[string]string {
	names := make(map[string]int)
	for _, f := range files {
		names[path.Base(f.Path)]++
	}
	counts := make(map[string]int)
	for _, f := range files {
		if names[path.Base(f.Path)] < 2 {
			continue
		}
		for i := 0; i < len(f.Path); i++ {
			if f.Path[i] == '/' {
				counts[f.Path[i+1:]]++
			}
		}
		counts[f.Path]++
	}
	var hints map[string]string
	for _, f := range files {
		base := path.Base(f.Path)
		if names[base] < 2 {
			continue
		}
		hint := "./" + base
		for i := len(f.Path) - len(base) - 1; i > 0; {
			j := strings.LastIndexByte(f.Path[:i], '/') + 1
			hint = f.Path[j:]
			if counts[hint] == 1 {
				break
			}
			i = j - 1
		}
		if hints == nil {
			hints = make(map[string]string)
		}
		hints[f.Path] = hint
	}
	return hints
}
