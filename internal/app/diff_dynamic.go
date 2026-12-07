package app

import "xggit/internal/stdreader"

import "github.com/egoist/mygo/ui/editor"

// Preserve a Git function section only for the exact original hunk range.
// Locally expanded, merged or otherwise resized ranges have numeric headers.
type diffHeaderMetadata struct {
	sections map[[4]int]string
}

func newDiffHeaderMetadata(compact editor.FilePatch) *diffHeaderMetadata {
	metadata := &diffHeaderMetadata{sections: make(map[[4]int]string, len(compact.Hunks))}
	for _, h := range compact.Hunks {
		oldStart, newStart := h.OldStart, h.NewStart
		if h.OldLines > 0 {
			oldStart--
		}
		if h.NewLines > 0 {
			newStart--
		}
		metadata.sections[[4]int{oldStart, oldStart + h.OldLines, newStart, newStart + h.NewLines}] = h.Section
	}
	return metadata
}
func (m *diffHeaderMetadata) header(h stdreader.DiffHunkRange) string {
	section := ""
	if m != nil {
		section = m.sections[[4]int{h.OldStart, h.OldEnd, h.NewStart, h.NewEnd}]
	}
	return h.Header(section)
}
