package app

import "xggit/internal/filecontent"

type markdownScroll struct{ X, Y float32 }

// markdownTOC is the outline panel of one installed document.
type markdownTOC struct {
	*filecontent.Outline
	inputInstance  uint64
	open           bool
	filter         string
	target         int
	scroll         markdownScroll
	restoreVersion uint64
}

func newMarkdownTOC(outline *filecontent.Outline) *markdownTOC {
	if outline == nil {
		return nil
	}
	return &markdownTOC{Outline: outline, target: -1, inputInstance: historyCommandIdentity.Add(1)}
}
