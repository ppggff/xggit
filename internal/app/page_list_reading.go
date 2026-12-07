package app

import (
	"fmt"

	"xggit/internal/stdwidgets"
)

func (p *page) pageListTopDisabled() string {
	if p == nil || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreSearch != nil {
		return "请等待页面恢复完成"
	}
	switch p.kind {
	case "history", "revision", "file", "search", "blame", "todo", "working", "compare", "tag":
		return ""
	}
	return "当前页面没有可滚动的列表"
}

func (p *page) pageListTopPlan() (before, after commandKernelPresentation, swap func(), err error) {
	if reason := p.pageListTopDisabled(); reason != "" {
		return before, after, nil, fmt.Errorf("%s", reason)
	}
	top := stdwidgets.ListPosition{}
	before.Kind = "page-list-position"
	switch p.kind {
	case "history", "revision", "file":
		before.Field, before.Target, before.Serial = "history", p.historyViewportPosition().Row, p.historyReadingVersion
		swap = func() { p.restoreHistoryPosition(top) }
	case "search":
		before.Field, before.Target, before.Serial = "search", p.searchViewport().Row, p.searchReadingVersion
		swap = func() { p.restoreSearchPosition(top) }
	case "blame":
		before.Field, before.Target, before.Serial = "blame", p.blameViewport().Row, p.blameReadingVersion
		swap = func() { p.restoreBlamePosition(top) }
	case "working", "compare":
		position, _ := p.fileTreeViewport()
		before.Field, before.Target, before.Serial = "files", position.Row, p.filesReadingVersion
		swap = func() { p.restoreFilesPosition(top, "") }
	case "todo":
		todo := p.todoListValue()
		before.Field, before.Size, before.Serial = "todo", todo.ListScroll, todo.FindReveal
		swap = func() {
			v := p.collaborationValue()
			v.ListScroll, v.FindReveal = 0, 0
			p.installCollaborationView(v)
		}
	case "tag":
		reading := p.tagReadingValue()
		before.Field, before.Size, before.Serial = "tag", reading.Y, p.tagReadingVersion
		swap = func() {
			p.tagX, p.tagY = reading.X, 0
			p.tagReadingVersion++
		}
	}
	after = before
	after.Target, after.Size = 0, 0
	after.Serial++
	if before.Field == "todo" {
		after.Serial = 0
	}
	return
}
