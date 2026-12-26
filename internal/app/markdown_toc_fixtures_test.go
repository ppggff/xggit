package app

import (
	"xggit/internal/feature/body"
	"xggit/internal/filecontent"
)

type markdownTOC = body.Outline

func newMarkdownTOC(outline *filecontent.Outline) *markdownTOC {
	if outline == nil {
		return nil
	}
	return body.NewOutline(outline, historyCommandIdentity.Add(1))
}
