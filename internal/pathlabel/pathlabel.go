// Package pathlabel writes long names in little space, so that two that differ
// still look different.
package pathlabel

import (
	"path"
	"strings"
	"unicode/utf8"
)

// Hints tell files of the same name apart: for each of them, its path from the
// nearest directory that no other one shares.
func Hints(paths []string) map[string]string {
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

// Split takes off the end of a long label. A row shortens the first part and
// keeps the second, which is what usually tells labels apart.
func Split(label string) (string, string) {
	if len(label) <= 18 || utf8.RuneCountInString(label) <= 18 {
		return label, ""
	}
	// The previous rune split normalized malformed bytes in long labels.
	if !utf8.ValidString(label) {
		label = string([]rune(label))
	}
	cells, start := 0, len(label)
	for start > 0 {
		r, width := utf8.DecodeLastRuneInString(label[:start])
		cost := 1
		if r > 255 {
			cost = 2
		}
		if cells+cost > 14 {
			break
		}
		cells += cost
		start -= width
	}
	return label[:start], label[start:]
}
