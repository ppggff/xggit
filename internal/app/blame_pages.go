package app

import (
	"xggit/internal/blameui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/blame"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
	viewstate "xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

// blameHost serves the commands of the page they name.
type blameHost struct {
	featureHost
	owner *session
	page  *page
}

func (t availabilityContext) blameHost() blameHost {
	return blameHost{featureHost: featureHost{t.App}, owner: t.owner, page: t.page}
}

func (h blameHost) Page() blame.Page {
	a, s, p := h.a, h.owner, h.page
	v := blame.Page{Covered: a.workspaceModalOpen(), Window: a.win != nil || a.uiPost != nil}
	if s == nil || p == nil {
		return v
	}
	v.Unavailable = s.unavailable != nil
	v.Reading = p.restorePending() || p.primaryJob.Busy
	v.Unfinished = p.restoreUnfinished() || p.listTarget() != nil
	v.Elsewhere = s.pages.Len() > 0 && p.repo.Location() != s.pages.At(0).repo.Location()
	if p.kind == pagekind.Blame {
		v.Open, v.Revision, v.Path, v.Read = true, p.sourceRev, p.currentPath, p.primaryJob.Seq
		v.Lines, v.Selection = resultProjectionToken(p), resultSelectionToken(p)
		v.State = p.blame.WithPosition(p.blameViewport())
	}
	return v
}

func (h blameHost) SetState(v blame.State) { h.page.blame = v }

func (h blameHost) StopOpening() {
	for _, e := range h.a.commands.executions {
		if opensFromBlame(e, h.page) {
			h.a.cancelLocationExecution(e, "superseded", "Blame selection changed")
		}
	}
}

func (h blameHost) Place() (string, cmdkernel.Guard) {
	if h.owner == nil || h.page == nil {
		return "", cmdkernel.Guard{}
	}
	location := h.page.repo.Location()
	if h.page.restorePending() {
		location = h.page.restoreLocation()
	}
	return location, h.a.liveOpenPageGuard(h.owner, h.page)
}

func (h blameHost) Columns() tablecolumns.Columns {
	return tablecolumns.Columns(h.a.tabLayouts[h.page.kind].Primary)
}

func (h blameHost) SetColumns(v tablecolumns.Columns) {
	layout := h.a.tabLayouts[h.page.kind]
	layout.Primary = ui.TableLayout(v)
	h.a.setTabLayout(h.page.kind, layout)
}

func (h blameHost) SaveColumns(e *cmdexec.Execution) (bool, error) { return h.a.saveColumns(e) }

func (h blameHost) Commit(e *cmdexec.Execution, effects []cmdkernel.Effect, apply func()) error {
	_, guard := h.Place()
	err := e.Kernel.Commit(guard, effects, func() cmdkernel.StateToken {
		apply()
		return h.a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
	}
	return err
}

// opensFromBlame reports a command that is still opening the commit of a line
// this page shows.
func opensFromBlame(e *cmdexec.Execution, p *page) bool {
	v := locateOf(e)
	return v != nil && v.from != nil && v.source == p && p.kind == pagekind.Blame && e.Kernel.Running()
}

func (p *page) blameComponentPose() (blameui.Report, bool) {
	if p == nil || p.blameSource.owner != p {
		return blameui.Report{}, false
	}
	report, ok := p.blameSource.native.Read()
	if !ok || !report.Ready || report.Scene != p.blameSource.scene || report.DocumentID != p.blameSource.document || report.DocumentID != resultProjectionToken(p) || report.ReadingVersion != p.blame.Version() || report.Position.Row < 0 || !viewstate.ValidCoordinate(report.Position.Offset) {
		return blameui.Report{}, false
	}
	// An unpainted reveal must not overwrite the last durable viewport.
	if delivery := p.blame.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery {
		return blameui.Report{}, false
	}
	return report, true
}

func (p *page) blameViewport() stdwidgets.ListPosition {
	if report, ok := p.blameComponentPose(); ok {
		return report.Position
	}
	return p.blame.Position()
}

func (p *page) captureBlameComponentPose() {
	if p != nil {
		p.blame = p.blame.WithPosition(p.blameViewport())
	}
}

// showBlame is the only way content reaches the page.
func (p *page) showBlame(next blame.Target, content blame.Content) {
	p.captureBlameComponentPose()
	p.blame = p.blame.WithContent(next, content)
}

// awaitBlame turns a saved page into a waiting state. Page-wide values are
// installed at once and stay editable during the read.
func (p *page) awaitBlame(v savedPage) {
	if p.inputsRestored {
		applyRestoredPageInputs(p, v)
	} else {
		applyPageInputs(p, v)
	}
	target := blame.Target{Location: v.Path, Revision: v.SourceRev, Path: v.CurrentPath, Reveal: v.Reading == nil, Unverified: true}
	p.blame = p.blame.Awaiting(blame.RestoreSelection(v.savedBlameLine).Of(target))
}

// saveWaitingBlame keeps a page that has shown nothing yet as it was saved.
func (p *page) saveWaitingBlame(v *savedPage) {
	next, ok := p.blame.Restoring()
	if !ok {
		return
	}
	v.Path = next.Location
	if next.Reveal {
		v.Reading = nil
	}
}

func (a *App) blameColumnsState(p *page) *feature.ColumnsState {
	if p.kind != pagekind.Blame {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.kind].Primary))
}

// blameNavigationState is nil for other pages.
func (a *App) blameNavigationState(p *page) *blame.Navigation {
	if p.kind != pagekind.Blame {
		return nil
	}
	v := p.blame.Navigation(resultProjectionToken(p), resultSelectionToken(p))
	for _, e := range a.commands.executions {
		if opensFromBlame(e, p) {
			v.OpeningCommit, v.OpenRequestID = locateOf(e).oid, e.Result.RequestID
			break
		}
	}
	return v
}
