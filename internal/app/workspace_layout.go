package app

// Native mount. Mount the active page and its detail area using the registered view and
// current layout.

import (
	"xggit/internal/detailui"
	"xggit/internal/pageui"

	"github.com/egoist/mygo/ui"
)

func (a *App) workspace(c *ui.Context, s *session) {
	p := s.current()
	if p == nil {
		return
	}
	slots := detailui.Begin(c)
	var header pageHeaderFrame
	var headerReport pageui.Report
	slots.Header.Children(func() { header, headerReport = a.renderPageHeader(c, s) })
	if a.detailUI == nil {
		a.detailUI = detailui.New()
	}
	f := a.projectDetail(c, s, p, false)
	slots.Content.Children(func() {
		body, report := detailui.RenderWorkspace(c, f.workspace)
		body.History.Children(func() { a.historyView(c, s, p) })
		body.Detail.Children(func() { p.behavior().view(a, c, s, p) })
		if len(report.Actions) > 0 {
			if err := a.consumeDetailReport(f, report); err != nil {
				a.reportError(err.Error())
			}
		}
	})
	if len(headerReport.Actions) > 0 {
		if err := a.consumePageHeaderReport(header, headerReport); err != nil {
			a.reportError(err.Error())
		}
	}
}

func (a *App) detailView(c *ui.Context, s *session, p *page) {
	a.bindClipboard(c)
	if a.detailUI == nil {
		a.detailUI = detailui.New()
	}
	p.archiveDisplayedInfoPose(p.detail.shown)
	f := a.projectDetail(c, s, p, true)
	if f.display != p && (a.fileBodyMount.page == p || a.fileTreeMount.page == p) {
		p.archiveDisplayedFilePose(f.display)
	}
	v := f.model.Values()
	a.detailMount.show(f.display, v.Scene, (*page).captureInfoComponentPose, a.detailUI.Release)
	f.display.infoSource = pageSource[detailui.Source]{native: a.detailUI.Source(v.Scene), owner: f.display, scene: v.Scene, document: v.DocumentID}
	slots, report := a.detailUI.RenderDetail(c, f.model)
	if v.CommentsOpen {
		slots.Comments.Children(func() { a.renderCollaborationModel(c, s, p, f.comments) })
	}
	if v.EmptyChanges == "" && (!detailTargetPending(p) || f.display.loadingSnapshot) {
		slots.Files.Children(func() { a.filesView(c, f.display) })
		slots.Body.Children(func() { a.fileView(c, s, f.display) })
	}
	if len(report.Actions) > 0 {
		if err := a.consumeDetailReport(f, report); err != nil {
			a.reportError(err.Error())
		}
	}
}
