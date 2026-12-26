package app

import (
	"strconv"
	"strings"

	"xggit/internal/feature/body"
)

// contentAccess collects facts from the displayed detail, history loading
// and the reading page. Availability belongs to the document feature.
func contentAccess(p *page) body.ContentStatus {
	if p == nil {
		return body.ContentStatus{}
	}
	v := body.ContentStatus{State: p.fileBody, Preview: p.preview, Busy: p.fileJob.Busy || p.detailJob.Busy}
	if !readingPage(p) {
		return v
	}
	v.Path = p.currentPath
	v.Hidden = p.info.Hidden()
	v.Pending = detailTargetPending(p) || p.restoreUnfinished() || p.placePending() || p.loadingSnapshot || p.fileJob.Err != "" || historyReadReplacesDetail(p)
	return v
}
func contentAvailable(p *page) bool { return contentAccess(p).Ready() }
func (h bodyHost) ContentAccess() body.ContentStatus {
	v := contentAccess(h.page)
	v.Covered = h.a.workspaceModalOpen()
	return v
}

type UIContentState = body.UIContentState
type UIContentSide = body.UIContentSide
type UIContentGoTo = body.UIContentGoTo
type UIContentPosition = body.UIContentPosition

func (a *App) contentUIState(p *page) *UIContentState {
	if !contentAvailable(p) {
		return nil
	}
	return p.fileBody.Content(p.preview, a.effectiveReadingOptions(p).Layout, p.fileBodyReadingValue())
}

func (a *App) contentPanelValues(id string, panels ...*uiCommandPanel) {
	if !strings.HasPrefix(id, "content.") || a.current() == nil {
		return
	}
	v := a.contentUIState(a.current().current())
	if v == nil {
		return
	}
	for _, s := range v.Sides {
		if s.Active {
			p := &a.commands.panel
			if len(panels) > 0 {
				p = panels[0]
			}
			p.values["target"] = s.Target
			p.values["query"] = s.Find.Query
			p.values["line"] = s.GoTo.Draft
			p.values["direction"] = "next"
			p.values["caseSensitive"] = strconv.FormatBool(s.Find.CaseSensitive)
			p.values["wholeWord"] = strconv.FormatBool(s.Find.WholeWord)
			p.values["regexp"] = strconv.FormatBool(s.Find.Regexp)
			p.values["inSelection"] = strconv.FormatBool(s.Find.InSelection)
		}
	}
}
