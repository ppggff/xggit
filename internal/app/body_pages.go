package app

// Cross-feature coordination. Connect a document change to the active page, its view and its
// file-read slot.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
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
	return body.Page{State: p.fileBody, Path: p.CurrentPath(), Revision: p.SourceRevision(), Preview: p.Preview(), Restoring: p.restoreUnfinished(), Busy: p.fileJob.Busy || p.detailJob.Busy, PrimaryBusy: p.primaryJob.Busy,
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
			if u.Preview != p.Preview() {
				p.captureBodyComponentPose()
				p.bodyReadingVersion++
				p.bodyDelivery = filebodyview.Delivery{}
				p.installPreview(u.Preview)
			}
			p.installDetailState(p.info.WithHidden(false))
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

func (h bodyHost) LoadMore(limit int) { h.a.loadFileLimit(h.page, h.page.File(), limit) }

func (p *page) installBodyState(next body.State) { p.fileBody = next }

func (p *page) copyDisplayedBody(snapshot *page) {
	snapshot.fileBody = p.fileBody.Shown(p.fileBodyReadingValue())
	snapshot.bodyDocumentVersion = p.bodyDocumentVersion
	snapshot.bodyReadingVersion = p.bodyReadingVersion
	snapshot.markdownInstance = p.markdownInstance
	snapshot.md = p.md
}

func (p *page) reportFileReadError(message string) { p.fileJob.ReportError(message) }
func (p *page) settleFileRead(status string, completed bool, message string) {
	p.fileJob.SetOutcome(status, completed, message)
}
func (p *page) stopFileRead()               { p.fileJob.Stop() }
func (p *page) fileReadSlot() *cmdexec.Slot { return &p.fileJob }

func (p *page) requestReadingVisit() { p.recordReadingVisit = true }

func (p *page) takeReadingVisit() bool {
	requested := p.recordReadingVisit
	p.recordReadingVisit = false
	return requested
}

func (dest *page) installReadingPosition(p filereading.Position) {
	if !p.Reposition {
		return
	}
	dest.installBodyState(dest.fileBody.WithReading(p.Reading))
	dest.bodyReadingVersion++
	dest.bodyDelivery = filebodyview.Delivery{}
	if p.Reveal {
		dest.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: dest.bodyReadingVersion}
	}
}

// A new document invalidates any queued reveal or expansion from the old
// document. Its next view starts with no command to deliver.
func (p *page) clearBodyDocument() {
	p.fileBody = p.fileBody.Cleared()
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyDocumentVersion++
}

func (h *bodyHost) FileSelection() body.SelectionHost { return h }
func (h *bodyHost) Document() body.DocumentHost       { return h }
