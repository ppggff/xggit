package app

// Cross-feature coordination. Expose the active page's available text sides and their reader
// positions to commands.

import (
	"strconv"

	"xggit/internal/feature/body"
)

// contentAccess collects facts from the displayed detail, history loading
// and the reading page. Availability belongs to the document feature.
func contentAccess(p *page) body.ContentStatus {
	if p == nil {
		return body.ContentStatus{}
	}
	v := body.ContentStatus{State: p.fileBody, Preview: p.Preview(), Busy: p.fileJob.Busy || p.detailJob.Busy}
	if !readingPage(p) {
		return v
	}
	v.Path = p.CurrentPath()
	v.Hidden = p.info.Hidden()
	v.Pending = detailTargetPending(p) || p.restoreUnfinished() || p.detail.PlacePending() || p.loadingSnapshot || p.fileJob.Err != "" || historyReadReplacesDetail(p)
	return v
}
func contentAvailable(p *page) bool { return contentAccess(p).Ready() }
func (h bodyHost) ContentAccess() body.ContentStatus {
	v := contentAccess(h.page)
	v.Covered = h.a.workspaceModalOpen()
	if h.page != nil {
		v.Markdown = h.page.md != nil
		v.DocumentPath = h.page.CurrentPath()
	}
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
	return p.fileBody.Content(p.Preview(), a.effectiveReadingOptions(p).Layout, p.fileBodyReadingValue())
}

func (a *App) contentPanelValues(values map[string]string) {
	if a.current() == nil {
		return
	}
	v := a.contentUIState(a.current().current())
	if v == nil {
		return
	}
	for _, s := range v.Sides {
		if s.Active {
			values["target"] = s.Target
			values["query"] = s.Find.Query
			values["line"] = s.GoTo.Draft
			values["direction"] = "next"
			values["caseSensitive"] = strconv.FormatBool(s.Find.CaseSensitive)
			values["wholeWord"] = strconv.FormatBool(s.Find.WholeWord)
			values["regexp"] = strconv.FormatBool(s.Find.Regexp)
			values["inSelection"] = strconv.FormatBool(s.Find.InSelection)
		}
	}
}
