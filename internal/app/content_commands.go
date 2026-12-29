package app

// Cross-feature coordination. Expose the active page's available text sides and their reader
// positions to commands.

import (
	"xggit/internal/feature/body"
)

// contentAccess collects facts from the displayed detail, history loading
// and the reading page. Availability belongs to the document feature.
func contentAccess(p *page) body.ContentStatus {
	if p == nil {
		return body.ContentStatus{}
	}
	v := body.ContentInput{Preview: p.Preview(), FileBusy: p.fileJob.Busy, DetailBusy: p.detailJob.Busy, Reading: readingPage(p)}
	if v.Reading {
		v.Path, v.Hidden = p.CurrentPath(), p.info.Hidden()
		v.Pending, v.Restoring = detailTargetPending(p), p.restoreUnfinished()
		v.Placing, v.Loading = p.detail.PlacePending(), p.loadingSnapshot
		v.Failed, v.Replacing = p.fileJob.Err != "", historyReadReplacesDetail(p)
	}
	return p.fileBody.ContentStatus(v)
}
func contentAvailable(p *page) bool { return contentAccess(p).Ready() }
func (h bodyHost) ContentAccess() body.ContentStatus {
	p := h.page
	if p == nil {
		return body.ContentStatus{Covered: h.a.workspaceModalOpen()}
	}
	return contentAccess(p).ForCommand(h.a.workspaceModalOpen(), p.md != nil, p.CurrentPath())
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
	if s := a.current(); s != nil {
		a.contentUIState(s.current()).PanelValues(values)
	}
}
