package viewui

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// A hint is a unique suffix of a repeated basename. Preserve the differing
// directory and the filename before spending any width on shared ancestors.
func FileLabel(c *ui.Context, full, hint string, width, size float32, font string) string {
	measure := func(v string) float32 { w, _ := c.MeasureText(0, ui.Span{Text: v, Size: size, Font: font}); return w }
	if width <= 0 || measure(full) <= width {
		return full
	}
	base := full[strings.LastIndexByte(full, '/')+1:]
	if hint == "" {
		return MiddleFit(c, base, width, size)
	}
	if measure(hint) <= width {
		return hint
	}
	dir, rest, _ := strings.Cut(hint, "/")
	if strings.Contains(rest, "/") {
		dir += "/…"
	}
	prefix := dir + "/"
	if measure(prefix) > width*.55 {
		prefix = MiddleFit(c, dir, width*.45, size) + "/"
	}
	return prefix + MiddleFit(c, base, max(1, width-measure(prefix)), size)
}

// PickerLabel projects fuzzy rune positions through the abbreviated path.
// A directory containing a hit takes precedence over the common prefix.
func PickerLabel(c *ui.Context, full, hint string, hits []int, width float32) (string, []int) {
	measure := func(s string) float32 { w, _ := c.MeasureText(0, ui.Span{Text: s, Size: 12, Weight: 650}); return w }
	if width <= 0 || measure(full) <= width {
		return full, hits
	}
	path := []rune(full)
	base := len(path)
	for base > 0 && path[base-1] != '/' {
		base--
	}
	// Keep the first distinguishing directory, plus one matched directory
	// when it fits. Keep rune indices in the original path for highlighting.
	focus := -1
	if base > 0 && hint != "" && strings.HasSuffix(full, hint) {
		focus = len(path) - len([]rune(hint))
	}
	match := -1
	for _, i := range hits {
		if i >= 0 && i < base && path[i] != '/' {
			match = i
			break
		}
	}
	if focus < 0 {
		focus = match
	}
	if focus < 0 && base > 1 {
		focus = base - 2
	}
	var result []rune
	var marked []int
	emit := func(lo, hi int) {
		for _, pos := range hits {
			if pos >= lo && pos < hi {
				marked = append(marked, len(result)+pos-lo)
			}
		}
		result = append(result, path[lo:hi]...)
	}
	last := -1
	for _, at := range []int{focus, match} {
		if at < 0 || at >= base || at <= last {
			continue
		}
		lo, hi := at, at+1
		for lo > 0 && path[lo-1] != '/' {
			lo--
		}
		for hi < base && path[hi] != '/' {
			hi++
		}
		tail := "/"
		if hi+1 < base {
			tail += "…/"
		}
		if measure(string(result)+string(path[lo:hi])+tail) > width*.55 {
			if len(result) > 0 {
				break
			}
			// Keep a fragment around the hit in a very long directory.
			mid := at
			if match >= lo && match < hi {
				mid = match
			}
			a, b := mid, mid+1
			for b < hi && measure(string(path[a:b+1])+"…/") <= width*.55 {
				b++
			}
			for a > lo && measure(string(path[a-1:b])+"…/") <= width*.55 {
				a--
			}
			emit(a, b)
			result = append(result, '…', '/')
			break
		}
		emit(lo, hi)
		result = append(result, []rune(tail)...)
		last = hi
	}
	name := string(path[base:])
	shown := MiddleFit(c, name, max(1, width-measure(string(result))-8), 12)
	if shown == name {
		emit(base, len(path))
	} else {
		// MiddleFit keeps the extra rune on the leading side. A literal
		// ellipsis in a Git filename must not be mistaken for the inserted one.
		n := len([]rune(shown)) - 1
		emit(base, base+(n+1)/2)
		result = append(result, '…')
		emit(len(path)-n/2, len(path))
	}
	return string(result), marked
}
