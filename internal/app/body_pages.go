package app

// Cross-feature coordination. Connect a document change to the active page, its view and its
// file-read slot.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
)

// bodyHost coordinates a document command with the selected page and its
// native delivery. The feature owns the choices and receipt descriptions.
type bodyHost struct {
	pageHost
	mounted *readerMount
}

func (h bodyHost) CaptureBody() error {
	if reason := h.availability().Reason(); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	h.page.captureBodyComponentPose()
	return nil
}

func (a *App) bodyDescription(p *page) body.Page {
	if p == nil {
		return body.Page{}
	}
	return p.fileBody.Describe(body.PageInput{Key: a.bodyKey(p), ID: p.ID(), Preview: p.Preview(),
		Restoring: p.restoreUnfinished(), FileBusy: p.fileJob.Busy, DetailBusy: p.detailJob.Busy, PrimaryBusy: p.primaryJob.Busy,
		FileGeneration: p.fileJob.Seq, DetailGeneration: p.detailJob.Seq, Markdown: p.md != nil,
		Focused: p.info.Focused(), Hidden: p.info.Hidden(), ViewBlocked: detailConditions(p).Disabled("file.view"),
		DefaultContext: a.prefs.DiffContext, Options: a.fileBodyDiffOptions(p),
	})
}
func (h bodyHost) BodyPage() body.Page {
	return h.a.bodyDescription(h.page).AtWindow(h.availability(), func() (float32, bool) {
		report, ok := h.page.fileBodyComponentPose()
		return report.FittedZoom, ok
	})
}
func (h bodyHost) PublishBody(e *cmdexec.Execution, kind string, before, after feature.PresentationSummary, u body.Update) bool {
	prior, next := body.Presentations(before, after)
	return h.a.publishReadModel(e, kind, prior, next, func() {
		p := h.page
		p.fileBody = u.State
		if u.Show {
			h.a.cancelKeyboardTransfer()
			if u.ChangesPreview(p.Preview()) {
				p.captureBodyComponentPose()
				p.bodyReadingVersion++
				p.bodyDelivery = filebodyview.Delivery{}
				p.installPreview(u.Preview)
			}
			p.installDetailState(p.info.WithHidden(false))
			rememberDetail(p)
		}
		p.bodyReadingVersion, p.bodyDelivery = u.Delivery(p.bodyReadingVersion, p.bodyDelivery)
		if u.Configure {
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
	version, delivery, move := body.ReadingDelivery(p, dest.bodyReadingVersion)
	if !move {
		return
	}
	dest.installBodyState(dest.fileBody.WithReading(p.Reading))
	dest.bodyReadingVersion, dest.bodyDelivery = version, delivery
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

func (a *App) bodyKey(p *page) body.DocumentKey {
	return body.DocumentKey{Run: a.commandRun(), Path: p.CurrentPath(), Revision: p.SourceRevision(),
		Version: p.bodyDocumentVersion, Comparison: p.Comparison(), Mode: p.Mode(), Side: p.Side()}
}

func (h bodyHost) availability() body.Availability {
	present := h.owner != nil && h.page != nil && h.owner.pages.Contains(h.page)
	return body.Availability{Present: present, Offline: present && h.owner.unavailable.Present(), Window: h.a != nil && (h.a.win != nil || h.a.uiPost != nil)}
}
