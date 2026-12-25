package filecontent

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui/editor"
)

func readableText(b []byte) bool { return utf8.Valid(b) && !bytes.ContainsRune(b, 0) }

func statsForPatch(p editor.FilePatch) *gitread.LineStats {
	stats := &gitread.LineStats{Binary: p.Binary}
	if p.Binary {
		return stats
	}
	for _, h := range p.Hunks {
		for _, line := range h.Lines {
			if len(line) > 0 {
				switch line[0] {
				case '+':
					stats.Added++
				case '-':
					stats.Deleted++
				}
			}
		}
	}
	return stats
}
func statsForUntracked(raw []byte) *gitread.LineStats {
	if !readableText(raw) {
		return &gitread.LineStats{Binary: true}
	}
	n := bytes.Count(raw, []byte{'\n'})
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		n++
	}
	return &gitread.LineStats{Added: n}
}

// Validate the independently read compact metadata against the full patch.
// In particular, a worktree edit between Git calls must not mislabel content.
func samePatchChanges(a, b editor.FilePatch) bool {
	changes := func(p editor.FilePatch) []string {
		var out []string
		for _, h := range p.Hunks {
			old, next := h.OldStart, h.NewStart
			if h.OldLines == 0 {
				old++
			}
			if h.NewLines == 0 {
				next++
			}
			for _, line := range h.Lines {
				if len(line) == 0 || line[0] == '\\' {
					continue
				}
				switch line[0] {
				case '-':
					out = append(out, fmt.Sprintf("%d:%d:%s", old, next, line))
					old++
				case '+':
					out = append(out, fmt.Sprintf("%d:%d:%s", old, next, line))
					next++
				default:
					old++
					next++
				}
			}
		}
		return out
	}
	return a.OldName == b.OldName && a.NewName == b.NewName && a.Binary == b.Binary && slices.Equal(changes(a), changes(b))
}
