package app

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

func searchHostOf(a *App, s *session, p *page) searchHost {
	return searchHost{pageHost{featureHost: featureHost{a}, owner: s, page: p}}
}

func drawnSearch(t *testing.T, a *App, p *page) (searchFrame, *searchCommandPort) {
	t.Helper()
	var f searchFrame
	ui.NewTester(func(c *ui.Context) { f = a.projectSearch(c, a.current(), p) }, 900, 450).Frame()
	port, _ := a.bindSearchCommands(f)
	return f, port
}

func searchReport(f searchFrame) searchui.Report {
	return searchui.Report{Scene: f.drawn.Values.Scene, DocumentID: f.drawn.Document, Ready: true}
}

func searchAction(f searchFrame, kind string) searchui.Action {
	return searchui.Action{Scene: f.drawn.Values.Scene, DocumentID: f.drawn.Document, Token: f.token, Kind: kind, Key: f.model.Values().Next.Key, Source: "button"}
}

func TestSearchHostDescribesItsPage(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	s := a.current()
	host := func() searchHost { return searchHostOf(a, s, p) }
	v := host().Page()
	if !v.Open || !v.Window || v.History || v.Reading || v.Restoring || v.Covered || v.Unavailable || v.Revision != p.SourceRevision() || v.List != resultProjectionToken(p) || v.Selection != resultSelectionToken(p) || len(v.State.Matches()) != len(p.search.Matches()) {
		t.Fatalf("%+v", v)
	}
	p.primaryJob.Busy = true
	if v := host().Page(); !v.Reading || v.Restoring {
		t.Error("reading", v.Reading, v.Restoring)
	}
	p.primaryJob.Busy = false
	p.primary = p.primary.Replace(primaryTarget{saved: &savedPage{}})
	if v := host().Page(); v.Reading || !v.Restoring {
		t.Error("restoring", v.Reading, v.Restoring)
	}
	p.primary = p.primary.Replace(primaryTarget{saved: nil})
	a.messagePanel = a.messagePanel.WithOpen(true)
	if !host().Page().Covered {
		t.Error("covered by a panel")
	}
	a.messagePanel = a.messagePanel.WithOpen(false)
	s.unavailable = savedPlaceholder(savedSession{})
	if !host().Page().Unavailable {
		t.Error("unavailable")
	}
	s.unavailable = unavailableSession{}
	history := newPage(p.repo, "history", pagekind.History)
	if v := searchHostOf(a, s, history).Page(); v.Open || !v.History || v.List != "" {
		t.Error("a page of commits", v)
	}
	if v := searchHostOf(a, s, nil).Page(); v.Open || v.Unavailable {
		t.Error("no page", v)
	}
	win, post := a.win, a.uiPost
	a.win, a.uiPost = nil, nil
	if host().Page().Window {
		t.Error("there is no window")
	}
	a.win, a.uiPost = win, post
	stopped := false
	p.fileJob.Busy, p.fileJob.Cancel, p.fileJob.Err = true, func() { stopped = true }, "missing"
	if host().StopOpening(); !stopped || p.fileJob.Busy || p.fileJob.Err != "" {
		t.Error("the file is still being opened", stopped, p.fileJob.Busy, p.fileJob.Err)
	}
}

func TestSearchStepReadsTheFileOfItsMatch(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	first := p.search.Matches()[0].Path
	for range len(p.search.Matches()) {
		a.error = ""
		result := readRun(t, a, wait, "search.navigate", searchExample{Direction: "next"})
		hit, _ := p.search.Selected()
		if path, _ := p.search.File(); result.Status != "completed" || a.error != "" || !p.search.Ready() || path != hit.Path {
			t.Fatal(result.Status, a.error, path, hit.Path)
		}
		if hit.Path != first {
			return
		}
	}
	t.Fatal("no match of another file")
}

func TestOnlySearchCommandsMoveTheCursorOfResults(t *testing.T) {
	for id, want := range map[string]bool{"search.select": true, "search.navigate": true, "search.columns": false, "ui.state": false} {
		e := &cmdexec.Execution{}
		e.Result.CommandID = id
		if selectsMatches(e) != want {
			t.Error(id)
		}
	}
}

func TestSearchReportCountsOnlyForTheFrameItWasDrawnFrom(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	commands, row := a.commands.Len(), p.search.Row()
	f, port := drawnSearch(t, a, p)
	for name, change := range map[string]func(*searchui.Report){
		"scene":           func(r *searchui.Report) { r.Scene = "other" },
		"document":        func(r *searchui.Report) { r.DocumentID = "other" },
		"action scene":    func(r *searchui.Report) { r.Actions[0].Scene = "other" },
		"action document": func(r *searchui.Report) { r.Actions[0].DocumentID = "other" },
		"action token":    func(r *searchui.Report) { r.Actions[0].Token = "other" },
		"action":          func(r *searchui.Report) { r.Actions[0].Kind = "other" },
		"input":           func(r *searchui.Report) { r.Inputs = []searchui.Input{{Key: "other"}} },
		"error":           func(r *searchui.Report) { r.Error, r.Actions = "broken", nil },
	} {
		r := searchReport(f)
		r.Actions = []searchui.Action{searchAction(f, "control")}
		change(&r)
		if err := a.consumeSearchReport(port, r); err == nil || a.commands.Len() != commands || p.search.Row() != row {
			t.Error("accepted another", name, err)
		}
	}
	r := searchReport(f)
	r.Actions = []searchui.Action{searchAction(f, "control")}
	p.loadingSnapshot = true
	if err := a.consumeSearchReport(port, r); err != nil || a.commands.Len() != commands {
		t.Error("a page that is being restored takes no action", err)
	}
	p.loadingSnapshot = false
	f, port = drawnSearch(t, a, p)
	r = searchReport(f)
	r.Actions = []searchui.Action{searchAction(f, "control")}
	if err := a.consumeSearchReport(port, r); err != nil || a.commands.Len() != commands+1 || p.search.Row() == row {
		t.Error("the action of the frame was refused", err, p.search.Row())
	}
	late, _ := a.bindSearchCommands(f)
	if err := a.consumeSearchReport(late, r); err == nil || a.commands.Len() != commands+1 {
		t.Error("the selection has changed since", err)
	}
}

func TestSearchReportStopsAtAChangeThatIsRefused(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	row := p.search.Row()
	for name, change := range map[string]func(*searchui.Report){
		"columns": func(r *searchui.Report) { r.HasColumns, r.Order = true, []string{"path", "path"} },
		"split":   func(r *searchui.Report) { r.HasSplit, r.Split = true, -1 },
	} {
		f, port := drawnSearch(t, a, p)
		r := searchReport(f)
		r.Actions = []searchui.Action{searchAction(f, "control")}
		change(&r)
		if err := a.consumeSearchReport(port, r); err == nil || p.search.Row() != row {
			t.Error("the action follows a refused change of", name, err, p.search.Row())
		}
	}
}

func TestSearchReportSettlesTheScrollRequestThatWasDrawn(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	p.search = p.search.RevealedTo(2)
	f, port := drawnSearch(t, a, p)
	version := p.search.Delivery().Version
	if version == 0 || f.model.Values().Delivery.Version != version {
		t.Fatal(p.search.Delivery())
	}
	r := searchReport(f)
	for _, consumed := range []uint64{0, version + 1} {
		if r.DeliveryConsumed = consumed; a.consumeSearchReport(port, r) != nil || p.search.Delivery().Version != version {
			t.Error("settled by", consumed)
		}
	}
	if r.DeliveryConsumed = version; a.consumeSearchReport(port, r) != nil || p.search.Delivery().Version != 0 {
		t.Error("not settled", p.search.Delivery())
	}
}

func TestSearchColumnsStateBelongsToResults(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	if a.searchColumnsState(p) == nil || a.searchColumnsState(newPage(p.repo, "history", pagekind.History)) != nil {
		t.Error("columns of a page of another kind")
	}
	h := searchHostOf(a, a.current(), p)
	h.SetColumns(tablecolumns.Columns{Order: []string{"text", "path", "line"}})
	if got := h.Columns().Order; len(got) != 3 || got[0] != "text" {
		t.Error(got)
	}
}

func TestSelectedMatchesOpenOnAPageOfTheirOwn(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	readRun(t, a, wait, "search.select", searchExample{Mode: "ranges", Cursor: "1", ProjectionToken: resultProjectionToken(p), SelectionToken: resultSelectionToken(p), Ranges: []cmdexec.SelectionRange{{First: "1", Last: "2", Operation: "add"}}})
	hits := p.search.MarkedMatches()
	pages := a.current().pages.Len()
	readRun(t, a, wait, "results.open", cmdexec.Empty{})
	q := a.current().current()
	if a.current().pages.Len() != pages+1 || q == p || q.SourceRevision() != p.SourceRevision() || q.timeline.Draft().Text() != p.search.Query().Text || q.search.Query() != p.search.Query() || len(q.search.Matches()) != len(hits) || len(q.search.Subset()) != len(hits) {
		t.Fatal(len(hits), a.current().pages.Len(), q.SourceRevision(), q.timeline.Draft().Text(), len(q.search.Matches()), q.search.Subset())
	}
	if path, _ := q.search.File(); path != hits[0].Path || q.Title() != "结果选集 · e" {
		t.Error("the page shows the first of them", path, q.Title())
	}
	for i, hit := range hits {
		if target := q.search.Subset()[i]; target.Path != hit.Path || target.Line != hit.Line {
			t.Error(target, hit)
		}
	}
}

func TestSearchPoseCountsOnlyForWhatIsDrawnNow(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, 450)
	settleKeyboard(tt)
	drawn, shown := p.searchSource, p.search
	if _, ok := p.searchComponentPose(); !ok {
		t.Fatal("the pose of a page that is drawn is refused")
	}
	for name, change := range map[string]func(){
		"page":      func() { p.searchSource.owner = newPage(p.repo, "other", pagekind.Search) },
		"scene":     func() { p.searchSource.scene = "other" },
		"document":  func() { p.searchSource.document = "other" },
		"component": func() { p.searchSource.native = searchui.Source{} },
		"version":   func() { p.search = p.search.MovedTo(stdwidgets.ListPosition{}) },
		"projection": func() {
			// Observe a different result generation, then put the slot back.
			// The old component may not regain its previous document token.
			p.primaryJob.Seq++
			resultProjection(p)
			p.primaryJob.Seq--
		},
		"unpainted": func() { p.search = p.search.RevealedTo(2) },
	} {
		identity := p.resultIdentity
		change()
		if _, ok := p.searchComponentPose(); ok {
			t.Error("accepted for another", name)
		}
		p.searchSource, p.search, p.resultIdentity = drawn, shown, identity
	}
	if _, ok := (*page)(nil).searchComponentPose(); ok {
		t.Error("no page has no pose")
	}
}

func TestSearchFrameSaysWhatThePageIsDoing(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	values := func() searchview.Values {
		f, _ := drawnSearch(t, a, p)
		return f.model.Values()
	}
	if v := values(); v.Disabled || v.Loading || v.Error != "" || v.ContextError != "" || v.FileError != "" {
		t.Fatal("a page at rest", v.Disabled, v.Loading, v.Error, v.ContextError, v.FileError)
	}
	p.loadingSnapshot = true
	if v := values(); !v.Disabled || v.Loading {
		t.Error("a page that is being restored", v.Disabled, v.Loading)
	}
	p.loadingSnapshot = false
	p.primary = p.primary.Replace(primaryTarget{unverified: true})
	if !values().Disabled {
		t.Error("the repository is being confirmed")
	}
	p.primary = p.primary.Replace(primaryTarget{unverified: false})
	p.primaryJob.Busy = true
	if v := values(); v.Disabled || !v.Loading {
		t.Error("a page that is searching", v.Disabled, v.Loading)
	}
	p.primaryJob.Busy = false
	p.primaryJob.Err, p.searchJob.Err, p.fileJob.Err = "list", "context", "file"
	if v := values(); v.Error != "list" || v.ContextError != "context" || v.FileError != "file" {
		t.Error(v.Error, v.ContextError, v.FileError)
	}
	a.closing = true
	if f, port := drawnSearch(t, a, p); a.searchFrameValid(f) || port.valid() {
		t.Error("a frame counts while the application closes")
	}
}

func TestSavedSearchRunsWhatWasApplied(t *testing.T) {
	place := &pageReading{savedMatches: savedMatches{MatchRow: 2}}
	for name, c := range map[string]struct {
		saved savedPage
		want  search.Query
	}{
		"applied":            {savedPage{Inputs: &pageInputs{}, AppliedSearch: "a", AppliedSearchRegexp: true, SearchText: "b"}, search.Query{Text: "a", Regexp: true}},
		"before both fields": {savedPage{SearchText: "b", SearchRegexp: true, AppliedSearch: "a"}, search.Query{Text: "b", Regexp: true}},
		"only a query":       {savedPage{Query: gitread.Query{Text: "c"}}, search.Query{Text: "c"}},
	} {
		if got := savedSearchTarget(&c.saved); got.Query != c.want || got.Place != nil {
			t.Error(name, got)
		}
		c.saved.Reading = place
		if got := savedSearchTarget(&c.saved); got.Place == nil || got.Place.MatchRow != 2 {
			t.Error("lost the place of", name, got.Place)
		}
	}
}
