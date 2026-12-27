package app

// Native mount. Keep blame reports and native reading positions bound to the lines drawn on
// this page.

import (
	"fmt"

	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/blame"
	"xggit/internal/preferences"
	"xggit/internal/tablecolumns"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type blameFrame struct {
	owner   *session
	page    *page
	guard   cmdkernel.Guard
	token   string
	drawn   blame.Frame
	model   blameview.Snapshot
	actions map[string]blame.Action
}

func (a *App) blameScene(s *session, p *page) string { return a.pageMountScene("blame", s, p) }

func (a *App) blameFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.blameScene(s, p), resultProjectionToken(p), resultSelectionToken(p), p.blame.Version(), a.tabLayouts[p.kind].revision, p.primaryJob.Busy, p.primaryJob.Err, p.loadingSnapshot, a.navigationMenuToken(s), a.prefs.Font, a.prefs.FontSize, a.prefs.Typefaces["blame"], a.prefs.TabSize, a.prefs.HashLength, a.effectiveReadingOptions(p).ShowWhitespace, a.prefs.BlameWrap})
}

func (a *App) blameFrameValid(f blameFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.drawn.Document == resultProjectionToken(f.page) && f.token == a.blameFrameToken(f.owner, f.page)
}

func (a *App) projectBlame(c *ui.Context, s *session, p *page) blameFrame {
	// Initializing the existing result identity does not execute a user action.
	document := resultProjectionToken(p)
	f := blameFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), token: a.blameFrameToken(s, p)}
	layout, whitespace := a.tabLayouts[p.kind], a.effectiveReadingOptions(p).ShowWhitespace
	font, size := typeface.Of(a.prefs.Typefaces, "blame", a.prefs.Font, a.prefs.FontSize)
	f.drawn = blame.Frame{
		Path: p.currentPath, Revision: p.sourceRev, Document: document, Error: jobErrorFor(c, p.primaryReadSlot()),
		Values:  blameview.Values{NoRowHover: a.prefs.NoListHover("blame"), Scene: a.blameScene(s, p), Token: f.token, ProjectionToken: document, SelectionToken: resultSelectionToken(p), Disabled: p.loadingSnapshot || p.primaryJob.Busy || p.restoring(), Ready: primaryPageReady(p)},
		Options: blameview.Options{Wrap: a.prefs.BlameWrap, Font: font, FontSize: size, TabSize: a.prefs.TabSize, HashLength: preferences.HashLength(a.prefs.HashLength), ShowWhitespace: whitespace, Theme: *a.colors.Code(c.Theme()), UpIcon: appIcons["up"], DownIcon: appIcons["down"]},
		Columns: tablecolumns.Columns(layout.Primary), ColumnsVersion: layout.revision,
		Text: func(text string) string { return tr(c, text) },
	}
	f.model, f.actions = blame.View(p.blame, f.drawn)
	return f
}

func (a *App) consumeBlameReport(f blameFrame, report blameui.Report) error {
	scene := f.drawn.Values.Scene
	if report.Scene != scene || report.DocumentID != f.drawn.Document {
		return fmt.Errorf("Blame报告目标已变化")
	}
	if f.page.loadingSnapshot {
		return nil
	}
	if !a.blameFrameValid(f) {
		if len(report.Actions) == 0 && !report.HasColumns {
			return nil
		}
		return fmt.Errorf("Blame来源已变化")
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	f.page.captureBlameComponentPose()
	original := f.token
	if report.HasColumns {
		current := tablecolumns.Columns(a.tabLayouts[f.page.kind].Primary)
		if err := a.runBlameAction(f, blame.Arranged(current, report), "button"); err != nil {
			return err
		}
		f.token = a.blameFrameToken(f.owner, f.page)
	}
	// One gesture reports one action.
	if len(report.Actions) > 0 {
		action := report.Actions[0]
		if action.Scene != scene || action.DocumentID != f.drawn.Document || action.Token != original || !a.blameFrameValid(f) {
			return fmt.Errorf("Blame意图已失效")
		}
		order, err := blame.Order(f.drawn, f.model, f.actions, action)
		if err != nil {
			return err
		}
		return a.runBlameAction(f, order, action.Source)
	}
	if report.DeliveryConsumed != 0 && report.DeliveryConsumed == f.model.Values().Delivery.Version {
		f.page.blame = f.page.blame.WithDelivered(report.DeliveryConsumed)
	}
	return nil
}

func (a *App) runBlameAction(f blameFrame, v blame.Action, source string) error {
	args := v.Arguments
	args.Repository, args.Page = f.owner.repo.Identity(), f.page.id
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: v.Command, Arguments: cmdexec.EncodeArgs(args), Source: source})
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return nil
}

func (a *App) blameView(c *ui.Context, s *session, p *page) {
	if s == nil || p == nil {
		return
	}
	a.bindClipboard(c)
	f := a.projectBlame(c, s, p)
	if a.blameUI == nil {
		a.blameUI = blameui.New()
	}
	scene := f.drawn.Values.Scene
	a.blameMount.show(p, scene, (*page).captureBlameComponentPose, a.blameUI.ReleaseScenes)
	p.blameSource = pageSource[blameui.Source]{native: a.blameUI.Source(scene), owner: p, scene: scene, document: f.drawn.Document}
	report := a.blameUI.Render(c, f.model)
	if err := a.consumeBlameReport(f, report); err != nil {
		a.blameUI.Reject(scene)
		a.reportError(err.Error())
	}
}

func (a *App) beginBlameMount() { a.blameMount.rendered = false }

func (a *App) releaseHiddenBlame() {
	if a.blameUI != nil {
		a.blameMount.releaseHidden((*page).captureBlameComponentPose, a.blameUI.ReleaseScenes)
	}
}
