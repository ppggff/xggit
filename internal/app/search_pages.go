package app

// Cross-feature coordination. Bind search selection, context reads and the mounted reading
// position to the target page.

import (
	"fmt"

	"xggit/internal/feature/history"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/searchui"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
	viewstate "xggit/internal/viewstate"
)

// searchHost serves the commands of the page of results they name.
type searchHost struct{ pageHost }

func (t availabilityContext) searchHost() searchHost { return searchHost{t.pageHost()} }

func (h searchHost) Page() search.Page {
	a, s, p := h.a, h.owner, h.page
	v := search.Page{Covered: a.workspaceModalOpen(), Window: a.win != nil || a.uiPost != nil}
	if s == nil || p == nil {
		return v
	}
	v.Unavailable = s.unavailable.Present()
	v.Reading, v.Restoring = p.primaryJob.Busy, p.restoreUnfinished()
	v.History = hasHistory(p)
	if p.Kind() == pagekind.Search {
		v.Open, v.Revision = true, p.SourceRevision()
		v.List, v.Selection = resultProjectionToken(p), resultSelectionToken(p)
		v.State = p.shownSearch()
	}
	return v
}

func (h searchHost) SetState(v search.State) { h.page.search = v }

func (h searchHost) StopOpening() {
	h.page.stopFileRead()
	h.page.reportFileReadError("")
}

func (h searchHost) ReadNearby(*cmdexec.Execution) { h.a.searchContext(h.page) }

// selectsMatches reports a command of the search feature that moves the cursor
// and may read the file around the match it moves to. A search of the history
// has the same command for the next result, which opens a commit instead.
func selectsMatches(e *cmdexec.Execution) bool {
	id := e.Result.CommandID
	return id == "search.select" || id == "search.navigate" && lifecycleOf(e) == nil
}

func (p *page) searchComponentPose() (searchui.Report, bool) {
	if p == nil || p.searchSource.owner != p {
		return searchui.Report{}, false
	}
	report, ok := p.searchSource.native.Read()
	if !ok || !report.Ready || report.Scene != p.searchSource.scene || report.DocumentID != p.searchSource.document || report.DocumentID != resultProjectionToken(p) || report.Version != p.search.Version() || report.Position.Row < 0 || !viewstate.ValidCoordinate(report.Position.Offset) {
		return searchui.Report{}, false
	}
	// An unpainted reveal must not overwrite the last durable viewport.
	if delivery := p.search.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery {
		return searchui.Report{}, false
	}
	return report, true
}

func (p *page) searchViewport() stdwidgets.ListPosition {
	if report, ok := p.searchComponentPose(); ok {
		return report.Position
	}
	return p.search.Position()
}

// shownSearch adds how far the window has been scrolled.
func (p *page) shownSearch() search.State {
	report, ok := p.searchComponentPose()
	if !ok {
		return p.search
	}
	v := p.search.WithPosition(report.Position)
	if report.ContextReady {
		v = v.WithScroll(report.ContextID, report.ContextX, report.ContextY)
	}
	return v
}

func (p *page) captureSearchComponentPose() {
	if p != nil {
		p.search = p.shownSearch()
	}
}

// savedSearchTarget is what a saved page searches for, and where it was read.
func savedSearchTarget(v *savedPage) search.Target {
	text, regexp := v.AppliedSearch, v.AppliedSearchRegexp
	if v.Inputs == nil {
		text, regexp = v.SearchText, v.SearchRegexp
		if text == "" {
			text = v.Query.Text
		}
	}
	target := search.Target{Query: search.Query{Text: text, Regexp: regexp}}
	if v.Reading != nil {
		place := v.Reading.savedMatches
		target.Place = &place
	}
	return target
}

// saveWaitingSearch keeps that a page was saved without a place, so that it
// still starts at the first match.
func (p *page) saveWaitingSearch(v *savedPage) {
	if next, waiting := p.search.Waiting(); waiting && next.Place == nil {
		v.Reading = nil
	}
}

func (a *App) searchColumnsState(p *page) *feature.ColumnsState {
	if p.Kind() != pagekind.Search {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.Kind()].Primary))
}

// selectedSearchTab shows the selected matches on a page of their own.
func (a *App) selectedSearchTab(s *session, p *page) {
	hits, query := p.search.MarkedMatches(), p.search.Query()
	if len(hits) == 0 {
		return
	}
	subset := make([]searchread.Target, 0, len(hits))
	for _, hit := range hits {
		subset = append(subset, searchread.Target{Path: hit.Path, Line: hit.Line})
	}
	q := newPage(p.repo, "", pagekind.Search)
	q.installPageState(q.WithRevision(p.SourceRevision()))
	q.installTimeline(q.timeline.WithDraft(q.timeline.Draft().WithText(query.Text).WithRegexp(query.Regexp)))
	q.fillResults(subset, search.ResultsOf(query, searchread.Result{Hits: hits, Index: searchread.Index(hits)}))
	if !a.addPage(s, q) {
		return
	}
	a.searchContext(q)
}

// fillResults gives a new page results that have not been read for it.
func (p *page) fillResults(subset []searchread.Target, results search.Results) {
	p.search = p.search.Within(subset)
	p.showResults(search.Target{Query: results.Query()}, results)
}

func (p *page) showResults(target search.Target, results search.Results) {
	p.search = p.search.WithResults(target, results)
	p.installPageState(p.WithTitle(p.search.Title()))
}

// resolveSearchStep goes to the next result of the page that the command names.
// It answers nothing for a page that has no results of a search.
func (a *App) resolveSearchStep(args history.Plan) (*session, search.Host, feature.Intent[search.Host], error) {
	target, err := a.commandTarget(true, commandInput{Repository: args.Repository, Page: args.Page})
	if err != nil || target.page == nil || target.page.Kind() != pagekind.Search {
		return nil, nil, nil, nil
	}
	if a.workspaceModalOpen() {
		return nil, nil, nil, fmt.Errorf("请先关闭当前面板")
	}
	if a.closing {
		return nil, nil, nil, fmt.Errorf("应用正在关闭")
	}
	h := target.searchHost()
	intent, err := search.Step(h, search.StepRequest{Previous: args.Direction == "previous", ProjectionToken: args.ProjectionToken, SelectionToken: args.SelectionToken})
	return target.owner, h, intent, err
}

func (p *page) installSearchState(next search.State) { p.search = next }

func (p *page) stopSearchRead()               { p.searchJob.Stop() }
func (p *page) searchReadSlot() *cmdexec.Slot { return &p.searchJob }
