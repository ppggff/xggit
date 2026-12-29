package app

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func drawnBlame(t *testing.T, a *App, p *page) blameFrame {
	t.Helper()
	var f blameFrame
	ui.NewTester(func(c *ui.Context) { f = a.projectBlame(c, a.current(), p) }, 800, 400).Frame()
	return f
}

func blameReport(f blameFrame) blameui.Report {
	return blameui.Report{Scene: f.drawn.Values.Scene, DocumentID: f.drawn.Document, Ready: true}
}

func blameAction(f blameFrame, kind string) blameui.Action {
	return blameui.Action{Scene: f.drawn.Values.Scene, DocumentID: f.drawn.Document, Token: f.token, Kind: kind, Source: "button", Line: 3, OID: strings.Repeat("c", 40)}
}

func threeBlameLines(t *testing.T) (*App, *page) {
	a, p, _ := blameFixture(t)
	showBlameLines(p, []gitread.BlameLine{{Line: 1, OID: strings.Repeat("a", 40)}, {Line: 2, OID: strings.Repeat("b", 40)}, {Line: 3, OID: strings.Repeat("c", 40)}})
	p.blame = p.blame.WithRow(1)
	return a, p
}

func TestBlameReportCountsOnlyForTheFrameItWasDrawnFrom(t *testing.T) {
	a, p := threeBlameLines(t)
	commands := a.commands.Len()
	f := drawnBlame(t, a, p)
	for name, change := range map[string]func(*blameui.Report){
		"scene":           func(r *blameui.Report) { r.Scene = "other" },
		"document":        func(r *blameui.Report) { r.DocumentID = "other" },
		"action scene":    func(r *blameui.Report) { r.Actions[0].Scene = "other" },
		"action document": func(r *blameui.Report) { r.Actions[0].DocumentID = "other" },
		"action token":    func(r *blameui.Report) { r.Actions[0].Token = "other" },
		"error":           func(r *blameui.Report) { r.Error = "broken" },
	} {
		r := blameReport(f)
		r.Actions = []blameui.Action{blameAction(f, "select")}
		change(&r)
		if err := a.consumeBlameReport(f, r); err == nil || a.commands.Len() != commands || p.blame.Row() != 1 {
			t.Error("accepted another", name, err)
		}
	}
	p.loadingSnapshot = true
	r := blameReport(f)
	r.Actions = []blameui.Action{blameAction(f, "select")}
	if err := a.consumeBlameReport(f, r); err != nil || a.commands.Len() != commands {
		t.Error("a page that is being restored takes no action", err)
	}
	p.loadingSnapshot = false
	p.blame = p.blame.WithRow(0)
	if err := a.consumeBlameReport(f, r); err == nil || a.commands.Len() != commands {
		t.Error("the selection has changed since", err)
	}
	if err := a.consumeBlameReport(f, blameReport(f)); err != nil {
		t.Error("a late report that asks for nothing is not an error", err)
	}
	f = drawnBlame(t, a, p)
	r = blameReport(f)
	r.Actions = []blameui.Action{blameAction(f, "select")}
	if err := a.consumeBlameReport(f, r); err != nil || a.commands.Len() != commands+1 || p.blame.Row() != 2 {
		t.Error("the action of the frame was refused", err, p.blame.Row())
	}
}

func TestBlameReportArrangesColumnsBeforeItsAction(t *testing.T) {
	a, p := threeBlameLines(t)
	f := drawnBlame(t, a, p)
	r := blameReport(f)
	r.HasColumns, r.Order, r.Widths = true, []string{"text", "line", "author", "commit"}, []blameview.ColumnWidth{{ID: "text", Width: 90}}
	r.Actions = []blameui.Action{blameAction(f, "select")}
	if err := a.consumeBlameReport(f, r); err != nil {
		t.Fatal(err)
	}
	if got := a.tabLayouts[p.Kind()].Primary; !reflect.DeepEqual(got.Order, r.Order) || got.Widths["text"] != 90 || p.blame.Row() != 2 {
		t.Fatal(got, p.blame.Row())
	}
	f = drawnBlame(t, a, p)
	r = blameReport(f)
	r.HasColumns, r.Order = true, []string{"text", "text"}
	r.Actions = []blameui.Action{blameAction(f, "previous-commit")}
	if err := a.consumeBlameReport(f, r); err == nil || p.blame.Row() != 2 {
		t.Fatal("the action follows columns that were refused", err, p.blame.Row())
	}
}

func TestBlameReportSettlesTheScrollRequestThatWasDrawn(t *testing.T) {
	a, p := threeBlameLines(t)
	p.blame = p.blame.RevealedTo(2)
	f := drawnBlame(t, a, p)
	version := p.blame.Delivery().Version
	if version == 0 || f.model.Values().Delivery.Version != version {
		t.Fatal(p.blame.Delivery())
	}
	r := blameReport(f)
	for _, consumed := range []uint64{0, version + 1} {
		if r.DeliveryConsumed = consumed; a.consumeBlameReport(f, r) != nil || p.blame.Delivery().Version != version {
			t.Error("settled by", consumed)
		}
	}
	if r.DeliveryConsumed = version; a.consumeBlameReport(f, r) != nil || p.blame.Delivery().Version != 0 || p.blame.Version() != version {
		t.Error("not settled", p.blame.Delivery())
	}
}

func TestBlameIsDisabledWhileItCannotBeUsed(t *testing.T) {
	a, p := threeBlameLines(t)
	disabled := func() bool { return drawnBlame(t, a, p).model.Values().Disabled }
	if disabled() {
		t.Fatal("a page that is ready is disabled")
	}
	p.loadingSnapshot = true
	if !disabled() {
		t.Error("being restored")
	}
	p.loadingSnapshot = false
	p.primaryJob.Busy = true
	if !disabled() {
		t.Error("reading")
	}
}

func TestBlameHostDescribesItsPage(t *testing.T) {
	a, p := threeBlameLines(t)
	s := a.current()
	host := func() blameHost { return blameHost{pageHost{featureHost: featureHost{a}, owner: s, page: p}} }
	v := host().Page()
	if !v.Open || v.Reading || v.Unfinished || v.Elsewhere || v.Covered || v.Unavailable || v.Revision != p.SourceRevision() || v.Path != p.CurrentPath() || v.Read != p.primaryJob.Seq || v.Lines != resultProjectionToken(p) || v.Selection != resultSelectionToken(p) || v.State.Row() != 1 {
		t.Fatalf("%+v", v)
	}
	p.primaryJob.Busy = true
	if !host().Page().Reading {
		t.Error("reading")
	}
	p.primaryJob.Busy = false
	p.primary = p.primary.Replace(primaryTarget{saved: &savedPage{}})
	if v := host().Page(); !v.Unfinished || v.Reading {
		t.Error("a list that is read again", v.Unfinished, v.Reading)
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
	other := *p.repo
	other.Path += "-other"
	first := newPage(&other, "first", "history")
	s.pages = workspacenav.Of(first, p)
	if !host().Page().Elsewhere {
		t.Error("another worktree")
	}
	if v = (blameHost{pageHost{featureHost: featureHost{a}, owner: s, page: first}}).Page(); v.Open || v.Lines != "" {
		t.Error("a page of another kind", v)
	}
	if v = (blameHost{pageHost{featureHost: featureHost{a}}}).Page(); v.Open || v.Unavailable {
		t.Error("no page", v)
	}
	if location, guard := (blameHost{pageHost{featureHost: featureHost{a}}}).Place(); location != "" || guard.Owner.PageID != "" {
		t.Error("no page has a place", location, guard)
	}
}

func TestBlameWaitingForItsSavedTargetKeepsWhatWasSaved(t *testing.T) {
	a, p := threeBlameLines(t)
	p.blame = p.blame.WithPosition(stdwidgets.ListPosition{Row: 2})
	saved := capturePage(p)
	if saved.BlameLine != 2 || saved.BlameRow != 1 {
		t.Fatal(saved.BlameLine, saved.BlameRow)
	}
	next := newPage(p.repo, "restored", "blame")
	next.awaitRestore(&saved)
	location, _ := blameHost{pageHost{featureHost: featureHost{a}, owner: a.current(), page: next}}.Place()
	again := pageSnapshot(next)
	if location != saved.Path || again.Path != saved.Path || again.BlameLine != 2 || again.BlameRow != 1 || again.Reading == nil || again.Reading.Blame.Row != 2 {
		t.Error(location, again.Path, again.BlameLine, again.BlameRow, again.Reading)
	}
	saved.Reading = nil
	next = newPage(p.repo, "restored", "blame")
	next.awaitRestore(&saved)
	if again = pageSnapshot(next); again.Reading != nil {
		t.Error("a page saved without a position has one now")
	}
}

func TestBlamePoseCountsOnlyForWhatIsDrawnNow(t *testing.T) {
	a, p := threeBlameLines(t)
	tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, a.current(), p) }, 800, 400)
	tt.Frame()
	drawn, shown := p.blameSource, p.blame
	if _, ok := p.blameComponentPose(); !ok {
		t.Fatal("the pose of a page that is drawn is refused")
	}
	for name, change := range map[string]func(){
		"page":      func() { p.blameSource.owner = newPage(p.repo, "other", "blame") },
		"scene":     func() { p.blameSource.scene = "other" },
		"document":  func() { p.blameSource.document = "other" },
		"component": func() { p.blameSource.native = blameui.Source{} },
		"version":   func() { p.blame = p.blame.MovedTo(stdwidgets.ListPosition{}) },
		"projection": func() {
			// Observe a different result generation, then put the slot back.
			// The old component may not regain its previous document token.
			p.primaryJob.Seq++
			resultProjection(p)
			p.primaryJob.Seq--
		},
		"unpainted": func() { p.blame = p.blame.RevealedTo(2) },
	} {
		identity := p.resultIdentity
		if change(); name != "page" {
			if _, ok := p.blameComponentPose(); ok {
				t.Error("accepted for another", name)
			}
		} else if _, ok := p.blameComponentPose(); ok {
			t.Error("accepted for another page")
		}
		p.blameSource, p.blame, p.resultIdentity = drawn, shown, identity
	}
	if _, ok := (*page)(nil).blameComponentPose(); ok {
		t.Error("no page has no pose")
	}
}

func TestBlameCommitWithoutEffectsFailsTheCommand(t *testing.T) {
	a, p := threeBlameLines(t)
	h := blameHost{pageHost{featureHost: featureHost{a}, owner: a.current(), page: p}}
	_, guard := h.Place()
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "one", CommandID: "blame.select", Target: cmdkernel.Target{Owner: guard.Owner}, Guard: guard})
	if err != nil {
		t.Fatal(err)
	}
	e := cmdexec.New(cmdexec.Result{RequestID: "one", CommandID: "blame.select"}, k, nil)
	installed := false
	if err := h.Commit(e, nil, func() { installed = true }); err == nil || installed || e.Result.Error == nil || e.Result.Error.Code != "publication_failed" {
		t.Error(err, installed, e.Result.Error)
	}
}

func TestBlameFormsAreFilledInWithoutAPage(t *testing.T) {
	a := &App{prefs: defaults()}
	if v := a.commandFormDefaults("blame.move"); v["direction"] != "next" || v["reveal"] != "true" {
		t.Error(v["direction"], v["reveal"])
	}
	if v := a.commandFormDefaults("blame.select"); v["reveal"] != "true" || v["line"] != "" {
		t.Error(v["reveal"], v["line"])
	}
}
