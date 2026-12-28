package app

import (
	"strconv"
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/searchcommand"
	"xggit/internal/searchread"
	"xggit/internal/searchview"

	"github.com/egoist/mygo/ui"
)

func TestSearchPoseWaitsForTheScrollRequest(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	draw := func(height int) {
		settleKeyboard(ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, height))
	}
	draw(450)
	p.search = p.search.RevealedTo(2)
	asked := p.search
	draw(1)
	if _, ok := p.searchComponentPose(); ok || p.search.Delivery().Version == 0 {
		t.Error("a position from before the list has scrolled counts", p.search.Delivery())
	}
	draw(450)
	if _, ok := p.searchComponentPose(); !ok || p.search.Delivery().Version != 0 {
		t.Error("the position after it is refused", p.search.Delivery())
	}
	p.search = asked
	if _, ok := p.searchComponentPose(); !ok {
		t.Error("the list has scrolled, although the page was not told yet")
	}
}

// A page that waits for its search is saved with the place it asks for. Without
// one the first match is shown, so none is saved either.
func TestSavedSearchWithoutAPlace(t *testing.T) {
	_, p, _ := resultSearchFixture(t)
	if pageSnapshot(p).Reading == nil {
		t.Fatal("a page that shows matches has a place")
	}
	shown := p.search
	for name, place := range map[string]*search.Saved{"with": {MatchRow: 1}, "without": nil} {
		p.search = shown.Awaiting(search.Target{Query: shown.Query(), Place: place})
		if got := pageSnapshot(p); (got.Reading != nil) != (place != nil) {
			t.Error(name, got.Reading)
		}
	}
}

func TestSavedSearchKeepsTheScrollOfItsFile(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	settleKeyboard(ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, 450))
	report, ok := p.searchComponentPose()
	if !ok || !report.ContextReady {
		t.Fatal("the lines around the match are not drawn", ok)
	}
	p.search = p.search.WithScroll(report.ContextID, 7, 9)
	if got := capturePage(p).Reading; got.SearchX != report.ContextX || got.SearchY != report.ContextY {
		t.Error("an older scroll position was saved", got.SearchX, got.SearchY)
	}
}

// A menu acts for the results it was opened on, and once.
func TestSearchMenuActsOnce(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	menu := func() (*searchCommandPort, searchcommand.Client, searchview.MenuSnapshot) {
		var frame searchFrame
		ui.NewTester(func(c *ui.Context) { frame = a.projectSearch(c, a.current(), p) }, 900, 450)
		port, client := a.bindSearchCommands(frame)
		return port, client, client.Menu()
	}
	key := func(port *searchCommandPort, command string) string {
		for key, action := range port.menu {
			if action.Command == command {
				return key
			}
		}
		t.Fatal("the menu does not offer", command)
		return ""
	}
	refused := func(name string, r searchcommand.Result, reason string) {
		t.Helper()
		if r.Status != "rejected" || !strings.Contains(r.Error, reason) || r.RequestID != "" {
			t.Error(name, r)
		}
	}
	const gone = "原搜索菜单已失效"
	port, client, shown := menu()
	open := key(port, "results.open")
	refused("no scope", client.Choose(searchcommand.MenuChoice{Key: open}), gone)
	refused("another scope", client.Choose(searchcommand.MenuChoice{Scope: "other", Key: open}), gone)
	refused("another entry", client.Choose(searchcommand.MenuChoice{Scope: shown.Scope(), Key: "other"}), "搜索菜单缺少正式命令")
	_, unopened := a.bindSearchCommands(port.frame)
	refused("before it was opened", unopened.Choose(searchcommand.MenuChoice{Key: open}), gone)
	refused("a scope it did not open", unopened.Choose(searchcommand.MenuChoice{Scope: shown.Scope(), Key: open}), gone)

	marked := p.search
	p.search = p.search.RevealedTo(p.search.Row() + 1)
	refused("other results", client.Choose(searchcommand.MenuChoice{Scope: shown.Scope(), Key: open}), gone)
	if again := client.Menu(); again.Error() != gone {
		t.Error("a menu of other results opens", again)
	}
	p.search = marked

	broken, unable, wrong := menu()
	broken.menu["broken"] = search.Action{Command: "results.export", Arguments: search.ControlInput{Mode: "bad"}}
	if r := unable.Choose(searchcommand.MenuChoice{Scope: wrong.Scope(), Key: "broken"}); r.Error == "" || r.Status != "rejected" {
		t.Error("the command refused and nobody is told", r)
	}
	refused("after a refusal", unable.Choose(searchcommand.MenuChoice{Scope: wrong.Scope(), Key: "broken"}), gone)

	before := a.commands.Len()
	r := client.Choose(searchcommand.MenuChoice{Scope: shown.Scope(), Key: open})
	if r.RequestID == "" || r.Status == "rejected" || r.Error != "" || a.commands.Len() != before+1 || a.commands.Execution(r.RequestID).Result.CommandID != "results.open" {
		t.Fatal(r)
	}
	refused("twice", client.Choose(searchcommand.MenuChoice{Scope: shown.Scope(), Key: open}), gone)
	if again := client.Menu(); again.Error() != gone {
		t.Error("the menu opens again after its choice", again)
	}
}

// Moving through the matches of the page in front gives up what is still being
// opened from the sidebar. Doing so on another page does not.
func TestSelectingMatchesElsewhereKeepsWhatIsOpening(t *testing.T) {
	for _, command := range []string{"search.select", "search.navigate"} {
		a, p, _ := resultSearchFixture(t)
		s := a.current()
		args := func(row int) cmdexec.Payload {
			hit := p.search.Matches()[row]
			v := searchExample{Page: p.ID(), Repository: s.repo.Identity(), Path: hit.Path, Line: strconv.Itoa(hit.Line)}
			if command == "search.navigate" {
				v = searchExample{Page: p.ID(), Repository: s.repo.Identity(), Direction: "next"}
			}
			return v
		}
		run := func(row int) {
			t.Helper()
			s.recentJob.Busy = true
			if r := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args(row))))); r.Error != nil {
				t.Fatal(command, r.Error)
			}
		}
		other := s.pages.At(0)
		if other == p {
			t.Fatal("the page of results is the only one")
		}
		s.pages.Select(other)
		if run(1); !s.recentJob.Busy {
			t.Error(command, "on a page behind gave up the page that is opening")
		}
		s.pages.Select(p)
		if run(2); s.recentJob.Busy {
			t.Error(command, "on the page in front kept opening another one")
		}
	}
}

// Restoring a page anew forgets the search it still waited for, and closing it
// stops the read of the lines around its match.
func TestSearchPageLetsGo(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	p.searchJob.Err = ""
	if p.searchJob.Busy = false; !a.keyboardPlace().Context {
		t.Fatal("the keyboard cannot go to the lines around the match")
	}
	for name, change := range map[string]func(){
		"while they are read": func() { p.searchJob.Busy = true },
		"that failed":         func() { p.searchJob.Err = "failed" },
	} {
		job := p.searchJob
		if change(); a.keyboardPlace().Context {
			t.Error("the keyboard goes to the lines around the match", name)
		}
		p.searchJob = job
	}
	p.search = p.search.Awaiting(search.Target{Query: p.search.Query()})
	if !p.searchWaiting() {
		t.Fatal("the page does not wait")
	}
	saved := capturePage(p)
	p.awaitRestore(&saved)
	if _, waiting := p.search.Waiting(); waiting {
		t.Error("a page that is restored anew still waits for its earlier search")
	}
	p.searchJob.Busy = true
	a.retirePage(a.current(), p)
	if p.searchJob.Busy {
		t.Error("a page that is gone still reads the lines around its match")
	}
}

// A new search is kept in the record of the repository. Reading it again, a
// search that fails and one within chosen matches are not.
func TestWhichCodeSearchesAreRecorded(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	records := func() []search.Record { return a.prefs.Searches[recordKey(p.repo)] }
	if got := records(); len(got) == 0 || !got[0].Code() || got[0].Query.Text != "e" || got[0].Revision != p.SourceRevision() {
		t.Fatal("the search was not recorded", got)
	}
	ran := func(command string, args searchExample, status, body string, count, kept int) {
		t.Helper()
		delete(a.prefs.Searches, recordKey(p.repo))
		args.Page, args.Repository = p.ID(), p.repo.Identity()
		p.fileJob.Busy = true
		r := wait(a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args)))))
		var got *bodySummary
		for _, receipt := range r.Receipts {
			for _, effect := range receipt.Effects {
				if v := feature.BodyFact.In(effect.After); v != nil && v.Kind == "search" {
					got = v
				}
			}
		}
		if r.Status != status || got == nil || got.Status != body || got.Count != count || len(records()) != kept || p.fileJob.Busy {
			t.Error(command, r.Status, r.Error, got, records())
		}
	}
	code := func(text string, regexp bool) searchExample {
		return searchExample{Kind: "code", Query: cmdexec.Text(text), Regexp: cmdexec.Bool(regexp)}
	}
	ran("history.search", code("^", true), "completed", "ready", 5, 1)
	ran("page.refresh", searchExample{}, "completed", "ready", 5, 0)
	ran("history.search", code("[", true), "failed", "failed", 0, 0)
	chosen := p.search.Matches()[0]
	p.search = p.search.Within([]searchread.Target{{Path: chosen.Path, Line: chosen.Line}})
	ran("history.search", code("e", false), "completed", "ready", 1, 0)
}

// A saved search that was not run again leaves a page without results. It is
// not opened in place of a page that has them, and keeps what is still to be
// read from the repository.
func TestWaitingSearchPageIsNotTakenForAReadOne(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	s := a.current()
	p.searchJob.Stop()
	waiting := newPage(p.repo, p.Title(), p.Kind())
	waiting.search = waiting.search.Awaiting(search.Target{Query: p.search.Query()})
	if readingPending(p) || !readingPending(waiting) {
		t.Fatal("which page is still to be read", readingPending(p), readingPending(waiting))
	}
	other := newPage(p.repo, "other", p.Kind())
	s.pages.Append(other)
	s.pages.Select(other)
	if !navigator.PreferReader(waiting, p, s.showsReader, readingPending) || navigator.PreferReader(p, waiting, s.showsReader, readingPending) {
		t.Error("the page without results is preferred")
	}

	s.pages.Append(waiting)
	s.pages.Select(waiting)
	waiting.externalDirty = true
	a.maintainExternalReads()
	if !waiting.externalDirty {
		t.Error("the change of the repository is forgotten although nothing was read")
	}
	s.externalJob.Stop()
	waiting.search = p.search
	a.maintainExternalReads()
	if waiting.externalDirty {
		t.Error("the change of the repository is kept although this page has nothing to read again")
	}
}
