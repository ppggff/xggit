package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"
	"xggit/internal/preferences"
)

// bodyHost coordinates a document command with the selected page and its
// native delivery. The feature owns the choices and receipt descriptions.
type bodyHost struct {
	pageHost
	mounted *readerMount
}

func (h bodyHost) CaptureBody() error {
	if h.owner == nil || h.page == nil || !h.owner.pages.Contains(h.page) {
		return fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if h.owner.unavailable.Present() {
		return fmt.Errorf("仓库暂不可用，请重试")
	}
	h.page.captureBodyComponentPose()
	return nil
}

func (a *App) bodyDescription(p *page) body.Page {
	if p == nil {
		return body.Page{}
	}
	return body.Page{State: p.fileBody, Path: p.currentPath, Revision: p.sourceRev, Preview: p.preview, Restoring: p.restoreUnfinished(), Busy: p.fileJob.Busy || p.detailJob.Busy, PrimaryBusy: p.primaryJob.Busy,
		Markdown: p.md != nil, Focused: p.info.Focused(), Hidden: p.info.Hidden(), ViewBlocked: readingPageDisabled(p, "file.view"),
		DiffID: a.diffReadingIdentity(p), DefaultContext: preferences.DiffContext(a.prefs.DiffContext), Options: a.fileBodyDiffOptions(p)}
}
func (h bodyHost) BodyPage() body.Page {
	p := h.page
	v := h.a.bodyDescription(p)
	v.Window = h.a.win != nil || h.a.uiPost != nil
	if h.owner == nil || p == nil || !h.owner.pages.Contains(p) {
		v.Unavailable = "目标仓库或页面已关闭，请重新选择"
	} else if h.owner.unavailable.Present() {
		v.Unavailable = "仓库暂不可用，请重试"
	}
	if p != nil && p.fileBody.Fit() {
		if report, ok := p.fileBodyComponentPose(); ok {
			v.FittedZoom = report.FittedZoom
		}
	}
	return v
}
func (h bodyHost) PublishBody(e *cmdexec.Execution, kind string, before, after feature.PresentationSummary, u body.Update) bool {
	return h.a.publishReadModel(e, kind, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {
		p := h.page
		p.fileBody = u.State
		if u.Show {
			h.a.cancelKeyboardTransfer()
			if u.Preview != p.preview {
				p.captureBodyComponentPose()
				p.bodyReadingVersion++
				p.bodyDelivery = filebodyview.Delivery{}
				p.installPreview(u.Preview)
			}
			p.info = p.info.WithHidden(false)
			rememberDetail(p)
		}
		if u.Reveal {
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		if u.Configure {
			from := p.bodyReadingVersion
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{}
			if u.Edge != "" {
				p.bodyDelivery = filebodyview.Delivery{Kind: "expand", FromVersion: from, Version: p.bodyReadingVersion, Region: u.Region, Direction: u.Direction, Edge: u.Edge}
			}
			h.a.configurePageDiff(p)
		}
	})
}

func (h bodyHost) LoadMore(limit int) { h.a.loadFileLimit(h.page, h.page.file, limit) }
