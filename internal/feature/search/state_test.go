package search

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/pagekind"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/searchread"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
)

var (
	query = Query{Text: "hit"}
	hits  = []gitread.Match{
		{Path: "a.go", Line: 1, Text: "hit one", Ranges: []gitread.MatchRange{{Start: 0, End: 3}}},
		{Path: "a.go", Line: 3, Text: "hit three"},
		{Path: "dir/a.go", Line: 2, Text: "hit two"},
		{Path: "z.go", Line: 9, Text: "hit nine"},
	}
	fileA = []string{"hit one", "", "hit three", "four", "five", "six", "seven"}
)

func found(list ...gitread.Match) Results {
	return ResultsOf(query, searchread.Result{Hits: list, Index: searchread.Index(list)})
}

func shown() State { return New().WithResults(Target{Query: query}, found(hits...)) }

func at(path string, line int) *searchread.Target { return &searchread.Target{Path: path, Line: line} }

func TestNewSearchStartsAtTheFirstMatch(t *testing.T) {
	s := New()
	if _, ok := s.Selected(); ok || s.Row() != -1 || s.Shown() || s.Matches() != nil || s.Ready() || s.Files() != 0 || s.Title() != "搜索" {
		t.Error("a new page shows something", s)
	}
	s = s.MovedTo(stdwidgets.ListPosition{Row: 7}).WithResults(Target{Query: query}, found(hits...))
	if s.Row() != 0 || !slices.Equal(s.Marked().Sorted(), []int{0}) || !s.Shown() || s.Query() != query || s.Files() != 3 || s.Title() != "搜索 · hit" {
		t.Error(s.Row(), s.Marked().Sorted(), s.Files(), s.Title())
	}
	if s.Position().Row != 7 {
		t.Error("the list was scrolled", s.Position())
	}
	if s = s.WithResults(Target{Query: query}, found()); s.Row() != -1 || s.Marked().Len() != 0 || !s.Shown() {
		t.Error("nothing found selects something", s.Row(), s.Marked().Sorted())
	}
	if s = s.Within([]searchread.Target{*at("a.go", 1)}); s.Title() != "结果选集 · hit" || !s.Document(searchview.DocumentValues{}).Values().Subset {
		t.Error("a page of chosen results", s.Title())
	}
}

func TestResultsFindTheSavedPlaceAgain(t *testing.T) {
	later := []gitread.Match{hits[3], {Path: "new", Line: 1}, hits[1], hits[0]}
	for name, c := range map[string]struct {
		place *Saved
		found []gitread.Match
		row   int
		rows  []int
	}{
		"by line":             {&Saved{MatchRow: 3, MatchTarget: at("a.go", 1), MatchSelectedTargets: []searchread.Target{*at("z.go", 9), *at("a.go", 3), *at("gone", 1)}}, later, 3, []int{0, 2}},
		"line is gone":        {&Saved{MatchRow: 3, MatchTarget: at("gone", 1), MatchSelectedTargets: []searchread.Target{}}, later, 0, nil},
		"by row":              {&Saved{MatchRow: 2, MatchSelected: []int{3, 0, 3, 9, -1, 4}}, later, 2, []int{0, 3}},
		"row behind the end":  {&Saved{MatchRow: 9}, later, 3, nil},
		"row before the list": {&Saved{MatchRow: -1}, later, 0, nil},
		"nothing found":       {&Saved{MatchRow: 1, MatchSelected: []int{0}}, nil, -1, nil},
	} {
		s := New().WithResults(Target{Query: query, Place: c.place, Saved: true}, found(c.found...))
		if s.Row() != c.row || !slices.Equal(s.Marked().Sorted(), c.rows) {
			t.Error(name, s.Row(), s.Marked().Sorted())
		}
	}
}

func TestOnlyARestoredPageTakesTheSavedScrollPosition(t *testing.T) {
	place := &Saved{Matches: stdwidgets.ListPosition{Row: 1, Offset: 4}, MatchesAnchor: at("z.go", 9), SearchX: 5, SearchY: 6, MatchTarget: at("a.go", 1)}
	before := New().MovedTo(stdwidgets.ListPosition{Row: 2})
	s := before.WithResults(Target{Query: query, Place: place, Saved: true}, found(hits...))
	if s.Position() != (stdwidgets.ListPosition{Row: 3, Offset: 4}) || s.Version() == before.Version() {
		t.Error("the list is not where its first line went", s.Position())
	}
	gone := *place
	gone.MatchesAnchor = at("gone", 1)
	if s := before.WithResults(Target{Query: query, Place: &gone, Saved: true}, found(hits...)); s.Position().Row != 1 {
		t.Error("the row counts when the line is gone", s.Position())
	}
	if s := before.WithResults(Target{Query: query, Place: place}, found(hits...)); s.Position().Row != 2 {
		t.Error("a page that is searched again scrolls", s.Position())
	}
	s = s.MovedTo(stdwidgets.ListPosition{Row: -3, Offset: math.NaN()})
	if s.Position() != (stdwidgets.ListPosition{}) {
		t.Error("impossible position", s.Position())
	}
}

func TestWaitingForASavedSearch(t *testing.T) {
	place := Saved{MatchTarget: at("a.go", 3), MatchSelected: []int{1}, SearchY: 4}
	s := New().Awaiting(Target{Query: query, Place: &place})
	if !s.Pending() || s.wait.Phase() != readwait.Parked || New().Pending() || s.NotWaiting().wait.Pending() || s.NotWaiting().Pending() {
		t.Fatal("bad pending search")
	}
	if empty, ok := New().Awaiting(Target{Query: query}).Waiting(); !ok || !empty.Saved || empty.Place != nil {
		t.Fatal(empty)
	}
	next, waiting := s.Waiting()
	if !waiting || !next.Saved || next.Query != query || s.Shown() {
		t.Fatal(next, waiting)
	}
	if got := s.Save(); !reflect.DeepEqual(got, place) || got.MatchTarget == place.MatchTarget {
		t.Error("a page that waits is saved differently, or shares its place", got)
	}
	mine := s.Save()
	mine.MatchSelected[0], mine.MatchTarget.Line = 9, 9
	if got := s.Save(); !reflect.DeepEqual(got, place) {
		t.Error("what was saved belongs to the page", got)
	}
	if got := s.Applied().Save(); got.AppliedSearch != "hit" || !got.SearchApplied {
		t.Error("a page that waits forgets its search", got)
	}
	s = s.WithRead(3)
	if !s.Owns(3) || s.Owns(2) {
		t.Error("read of another number")
	}
	if _, waiting = s.Waiting(); !waiting {
		t.Error("a read forgets the saved search")
	}
	read := s.WithResults(next, found(hits...))
	if _, waiting = read.Waiting(); waiting || read.Owns(3) {
		t.Error("results leave the page waiting")
	}
	if s.Awaiting(next).Owns(3) {
		t.Error("a read of what was wanted before is not given up")
	}
	if _, waiting = s.NotWaiting().Waiting(); waiting || s.NotWaiting().Owns(3) {
		t.Error("the page still waits")
	}
	if s = shown().WithRead(5); !s.Owns(5) || s.WithRead(6).Owns(5) || len(s.Matches()) != 4 || shown().Owns(0) {
		t.Error("a read changed what is shown")
	}
}

func TestSavingAndRestoring(t *testing.T) {
	s := shown().WithSelection(2, []int{0, 3}).WithPosition(stdwidgets.ListPosition{Row: 1, Offset: 3})
	v := s.Save()
	want := Saved{Matches: stdwidgets.ListPosition{Row: 1, Offset: 3}, MatchesAnchor: at("a.go", 3), MatchRow: 2, MatchTarget: at("dir/a.go", 2), MatchSelected: []int{0, 3}, MatchSelectedTargets: []searchread.Target{*at("a.go", 1), *at("z.go", 9)}}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("%+v", v)
	}
	restored := New().ScrolledTo(v)
	if restored.Position() != want.Matches {
		t.Error(restored.Position())
	}
	next, waiting := Restore(v).Waiting()
	if !waiting || !reflect.DeepEqual(*next.Place, v) || Restore(v).Position() != want.Matches {
		t.Error(next)
	}
	if s := Restore(v).WithResults(next, found(hits...)); !reflect.DeepEqual(s.Save(), v) {
		t.Errorf("%+v", s.Save())
	}
	// Nothing selected is not the same as nothing searched.
	if v := shown().WithSelection(1, nil).Save(); v.MatchSelectedTargets == nil || len(v.MatchSelectedTargets) != 0 {
		t.Error("an empty selection is forgotten", v)
	}
	if v := New().Save(); v.MatchSelectedTargets != nil || v.MatchRow != -1 || v.MatchTarget != nil || v.MatchesAnchor != nil {
		t.Errorf("%+v", v)
	}
	applied := SavedQuery{SearchApplied: true, AppliedSearch: "hit", AppliedSearchRegexp: true, SearchSubset: []searchread.Target{*at("a", 1)}}
	if got := RestoreQuery(applied).Save(); !reflect.DeepEqual(got, applied) {
		t.Error(got)
	}
	s = New().Within(applied.SearchSubset).WithResults(Target{}, ResultsOf(Query{"hit", true}, searchread.Result{}))
	if got := s.Applied().Save(); !reflect.DeepEqual(got, applied) {
		t.Error(got)
	}
	if got := New().Applied().Save(); !reflect.DeepEqual(got, SavedQuery{}) {
		t.Error(got)
	}
}

func TestScrollRequestsAreDeliveredOnce(t *testing.T) {
	s := shown()
	version := s.Version()
	s = s.RevealedTo(3)
	if s.Version() != version+1 || s.Delivery() != (searchview.Delivery{Version: version + 1, Row: 3}) {
		t.Error(s.Version(), s.Delivery())
	}
	if s.WithDelivered(version).Delivery().Version == 0 {
		t.Error("an older request counts")
	}
	if s.WithDelivered(version+1).Delivery().Version != 0 || s.MovedTo(s.Position()).Delivery().Version != 0 {
		t.Error("the request stays")
	}
	if moved := s.WithPosition(stdwidgets.ListPosition{Row: 2}); moved.Version() != s.Version() || moved.Position().Row != 2 {
		t.Error("recording where the list is asks for something")
	}
}

func TestMovingThePageMovesItsFileToo(t *testing.T) {
	s := newPageHost().page.State.ScrolledTo(Saved{Matches: stdwidgets.ListPosition{Row: 2}, SearchX: 5, SearchY: 6})
	if v := s.Save(); v.SearchX != 5 || v.SearchY != 6 || v.Matches.Row != 2 {
		t.Error(v)
	}
}

func TestNamingAMatch(t *testing.T) {
	s := shown().WithSelection(2, nil)
	for _, c := range []struct {
		path, line string
		row        int
	}{{"", "", 2}, {"a.go", "3", 1}, {"z.go", "9", 3}} {
		if row, err := s.Named(c.path, c.line); err != nil || row != c.row {
			t.Error(c, row, err)
		}
	}
	for reason, c := range map[string][2]string{"请同时指定结果路径和行号": {"a.go", ""}, "请同时指定结果路径和行号 ": {"", "1"}, "请输入有效的行号": {"a.go", "0"}, "此路径和行号不在当前搜索结果中": {"a.go", "9"}} {
		if row, err := s.Named(c[0], c[1]); err == nil || err.Error() != strings.TrimSpace(reason) || row != -1 {
			t.Error(c, row, err)
		}
	}
	if row, err := New().Named("", ""); err == nil || err.Error() != "请先选择搜索结果" || row != -1 {
		t.Error(row, err)
	}
}

func TestStateIsAValue(t *testing.T) {
	s := shown()
	other := s.WithSelection(1, []int{1, 2}).RevealedTo(2).Within([]searchread.Target{*at("a", 1)})
	if s.Row() != 0 || !slices.Equal(s.Marked().Sorted(), []int{0}) || s.Subset() != nil || s.Delivery().Version != 0 {
		t.Error("the copy changed what it was made of")
	}
	if got := other.MarkedMatches(); len(got) != 2 || got[0].Line != 3 || got[1].Path != "dir/a.go" {
		t.Error(got)
	}
	subset := []searchread.Target{*at("a", 1)}
	kept := s.Within(subset)
	subset[0].Line = 9
	if kept.Subset()[0].Line != 1 {
		t.Error("shares the subset")
	}
}

func TestFileAroundTheMatch(t *testing.T) {
	s := shown()
	first, ok := s.Unread("rev")
	if !ok || first.Known() || first.Hit.Line != 1 {
		t.Fatal(first, ok)
	}
	s = s.Asking(first)
	if _, ok := s.Unread("rev"); ok || !s.Asks(first) || s.Ready() {
		t.Error("the file is asked for twice, or there already")
	}
	s = s.WithNearby(first, fileA)
	if path, lines := s.File(); !s.Ready() || path != "a.go" || lines != 7 {
		t.Error(path, lines, s.Ready())
	}
	s = s.WithScroll(s.file.name(), 3, 4).WithScroll("other", 8, 9).WithScroll(s.file.name(), float32(math.NaN()), 1)
	if v := s.Save(); v.SearchX != 3 || v.SearchY != 4 {
		t.Error(v.SearchX, v.SearchY)
	}
	// Another match of the same file needs no read, except in the worktree.
	s = s.WithSelection(1, []int{1})
	if s.Ready() || s.Save().SearchY != 0 {
		t.Error("the file of the last match counts for this one")
	}
	if hit, ok := s.Displayed(); !ok || hit.Line != 1 {
		t.Error("the last file is not left in place", hit)
	}
	if v, _ := s.Unread("WORKTREE"); v.Known() {
		t.Error("a file in the worktree may have changed")
	}
	second, _ := s.Unread("rev")
	if !second.Known() || s.Asks(first) {
		t.Error("the same file is read again")
	}
	before := s.file.name()
	if s = s.Asking(second); !s.Ready() || s.file.name() == before || s.Save().SearchY != 0 {
		t.Error("the same file at another match", s.Ready(), s.file)
	}
	// Until another file is there, the last one stays.
	s = s.WithSelection(3, []int{3})
	third, _ := s.Unread("rev")
	if third.Known() {
		t.Error("another file is known")
	}
	s = s.Asking(third)
	if hit, _ := s.Displayed(); s.Ready() || hit.Line != 3 {
		t.Error("the page is empty while it reads", hit)
	}
	if s.WithScroll(s.previous.name(), 1, 1).Save().SearchX != 0 {
		t.Error("the last file is scrolled")
	}
	moved := s.WithSelection(2, nil)
	if moved.Asks(third) {
		t.Error("a file for a match that is no longer selected")
	}
	s = s.WithNearby(third, slices.Repeat([]string{"hit nine"}, 9))
	if hit, _ := s.Displayed(); !s.Ready() || hit.Path != "z.go" {
		t.Error("the file was not installed", hit)
	}
	for name, hit := range map[string]gitread.Match{"text": {Path: hits[0].Path, Line: hits[0].Line, Text: "other"}, "line": {Path: hits[0].Path, Line: hits[0].Line + 50, Text: hits[0].Text}} {
		old, _ := shown().Unread("rev")
		s := shown().Asking(old).WithResults(Target{Query: query}, found(hit))
		if v, _ := s.Unread("rev"); s.Asking(v).Asks(old) {
			t.Error("a file read for earlier results is still wanted after a change of", name)
		}
	}
	changed := s.WithSelection(2, nil)
	changed.file.hit, changed.file.lines = hits[2], []string{"other", "text"}
	if v, _ := s.WithSelection(0, nil).Unread("rev"); s.WithSelection(0, nil).Asks(v) {
		t.Error("unrequested row")
	}
	if s.previous.id != 0 {
		t.Error("old contents retained after publication")
	}
	alias := hits[0]
	alias.Path = "other"
	dup := New().WithResults(Target{}, found(hits[0], alias, hits[0]))
	request, _ := dup.Unread("rev")
	dup = dup.Asking(request).WithNearby(request, fileA)
	switched := dup.WithSelection(1, nil)
	other, _ := switched.Unread("rev")
	if other.Known() {
		t.Error("same text in a different file")
	}
	if repeated := dup.WithSelection(2, nil); repeated.Asks(request) {
		t.Error("same match at another row")
	}
	waiting := switched.Asking(other)
	next, _ := waiting.WithSelection(2, nil).Unread("rev")
	if hit, ok := waiting.WithSelection(2, nil).Asking(next).Displayed(); !ok || hit.Path != hits[0].Path {
		t.Error("lost previous display")
	}
	if v, _ := changed.Unread("rev"); v.Known() {
		t.Error("a file that does not hold the match is used for it")
	}
	if _, ok := New().Unread("rev"); ok {
		t.Error("no match has a file")
	}
}

func TestSearchingAgainKeepsTheFileInPlace(t *testing.T) {
	s := shown()
	v, _ := s.Unread("rev")
	s = s.Asking(v).WithNearby(v, fileA)
	s = s.WithScroll(s.file.name(), 3, 4)
	again := s.WithResults(s.Again(), found(hits...))
	if hit, ok := again.Displayed(); !ok || hit.Line != 1 || again.Ready() {
		t.Error("the page is empty until the file is read again", hit, ok)
	}
	next, ok := again.Unread("rev")
	if !ok || next.Known() {
		t.Error("the file of older results is used", next)
	}
	if again = again.Asking(next).WithNearby(next, fileA); again.Save().SearchY != 4 {
		t.Error("the file starts at the top", again.Save())
	}
	again = again.WithSelection(3, nil)
	next, _ = again.Unread("rev")
	if again = again.Asking(next).WithNearby(next, slices.Repeat([]string{"hit nine"}, 9)); again.Save().SearchY != 0 {
		t.Error("the position is used for a second file", again.Save())
	}
	// So does a position that is scrolled to while the search is running.
	target := s.Again()
	moved := s.WithScroll(s.file.name(), 7, 8).WithResults(target, found(hits...))
	next, _ = moved.Unread("rev")
	if saved := moved.Asking(next).WithNearby(next, fileA).Save(); saved.SearchX != 7 || saved.SearchY != 8 {
		t.Error("the file goes back to where the search began", saved)
	}
	// Another match under the cursor does not take the position over.
	other := s.WithResults(s.Again(), found(hits[2], hits[3]))
	next, _ = other.Unread("rev")
	if other = other.Asking(next).WithNearby(next, []string{"", "hit two"}); other.Save().SearchY != 0 {
		t.Error("the position of another file is used", other.Save())
	}
	if _, ok := s.WithResults(s.Again(), found()).Displayed(); ok {
		t.Error("a file without a match")
	}
	if _, ok := s.WithResults(Target{Query: query, Saved: true}, found(hits...)).Displayed(); ok {
		t.Error("a restored page shows what was there before")
	}
}

func TestReadingARealRepository(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@x", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for name, text := range map[string]string{"a.txt": "one\ntarget here\n", "b.txt": "target\nTARGET\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "first")
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	rev := git("rev-parse", "HEAD")
	code := NewRecord(repo.Path, rev, pagekind.Search, gitread.Query{Text: "target"}, true, nil)
	if code.Page().Kind != pagekind.Search || !code.Source(repo).Current || code.Revision != rev {
		t.Fatal(code)
	}
	file := NewRecord(repo.Path, rev, pagekind.File, gitread.Query{Text: "file", Tips: []string{rev, "b", "c"}}, false, []gitread.Ref{{OID: rev, Name: "refs/heads/main"}})
	if file.Page().Kind != pagekind.File || !strings.HasSuffix(file.Scope, " +1") || !strings.Contains(file.Scope, "main @") {
		t.Fatal(file)
	}
	other := gitread.Repo{Common: repo.Common, Endpoint: repo.Endpoint, Path: "other"}
	source := file.Source(&other)
	if got, err := source.Reopen(t.Context()); err != nil || got.Identity() != repo.Identity() {
		t.Fatal(got, err)
	}
	source.Common = "different"
	if _, err := source.Reopen(t.Context()); err == nil {
		t.Fatal("accepted different repository")
	}

	all, err := Read(t.Context(), repo, rev, Query{Text: "target"}, nil)
	if err != nil || all.Query().Text != "target" || len(all.Matches()) < 2 || all.document.Len() != len(all.Matches()) {
		t.Fatal(err, all.Matches())
	}
	some, err := Read(t.Context(), repo, rev, Query{Text: "target"}, []searchread.Target{*at("a.txt", 2)})
	if err != nil || len(some.Matches()) != 1 || some.Matches()[0].Path != "a.txt" {
		t.Fatal(err, some.Matches())
	}
	if _, err := Read(t.Context(), repo, rev, Query{Text: "[", Regexp: true}, nil); err == nil {
		t.Error("an invalid expression finds something")
	}
	s := New().WithResults(Target{}, some)
	wanted, _ := s.Unread(rev)
	lines, err := wanted.Read(t.Context(), repo, rev)
	if err != nil || len(lines) < 2 || lines[1] != "target here" {
		t.Fatal(err, lines)
	}
	wanted.Hit.Text = "older"
	if _, err := wanted.Read(t.Context(), repo, rev); err == nil {
		t.Error("a file that no longer holds the match is shown")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := wanted.Read(ctx, repo, rev); err == nil {
		t.Error("a canceled read has a result")
	}
}

func TestPanelOfEarlierSearches(t *testing.T) {
	p := Panel{}.Showing(true).Filtered("a")
	if !p.Open() || p.Filter() != "a" || p.Save() != (SavedPanel{true, "a"}) {
		t.Error(p)
	}
	if q := p.Filtered("a"); q != p {
		t.Error("the same filter is a change")
	}
	if q := p.Filtered("b"); q.Changes() == p.Changes() || q.Input() != p.Input() {
		t.Error("typing starts the field anew, or is no change")
	}
	if q := p.Showing(true); q.Filter() != "" || q.Input() == p.Input() || q.Changes() != p.Changes() {
		t.Error("opening it again keeps the filter", q)
	}
	if q := p.Showing(false); q.Open() || q.Filter() != "a" || q.Changes() == p.Changes() || q.Input() == p.Input() {
		t.Error("closing", q)
	}
	if q := (Panel{}).Showing(false); q != (Panel{}) {
		t.Error("closing a closed panel does something", q)
	}
	owner := cmdkernel.Owner{PageID: "p"}
	closed, effect := p.CloseAfterReplay(owner)
	if closed != p.Closed() || effect.Kind != "panel.closed" || effect.Before.Owner != owner || effect.After.Owner != owner ||
		*feature.PresentationFact.In(effect.Before) != (feature.PresentationSummary{Kind: "panel", Field: "search-records", Visible: p.Open()}) ||
		*feature.PresentationFact.In(effect.After) != (feature.PresentationSummary{Kind: "panel", Field: "search-records", Visible: closed.Open()}) {
		t.Error("replayed search", closed, effect)
	}
	if q := p.Closed(); q.Open() || q.Changes() == p.Changes() || q.Input() != p.Input() {
		t.Error("a search was chosen", q)
	}
	if q := p.Restored(p.Save()); q != p {
		t.Error("restoring what is there is a change")
	}
	if q := p.Restored(SavedPanel{true, "b"}); q.Changes() == p.Changes() || q.Input() == p.Input() || q.Save() != (SavedPanel{true, "b"}) || RestorePanel(q.Save()).Save() != q.Save() {
		t.Error("restored", q)
	}
}

func TestSearchSnapshotsDoNotExposeStoredRows(t *testing.T) {
	place := Saved{MatchTarget: at("a", 3), MatchSelected: []int{2}}
	pending := New().Awaiting(Target{Place: &place})
	place.MatchTarget.Line = 4
	next, _ := pending.Waiting()
	next.Place.MatchSelected[0] = 1
	if kept := pending.Save(); kept.MatchTarget.Line != 3 || kept.MatchSelected[0] != 2 {
		t.Error("pending place shared", kept)
	}
	input := []gitread.Match{{Path: "a", Line: 1, Text: "hit", Ranges: []gitread.MatchRange{{Start: 0, End: 3}}}}
	index := searchread.Index(input)
	list := ResultsOf(query, searchread.Result{Hits: input, Index: index})
	page := New().Within([]searchread.Target{{Path: "a", Line: 1}}).WithResults(Target{Query: query}, list)
	if !page.HasSubset() || New().HasSubset() || page.Count() != 1 || page.ListKey() != fmt.Sprintf("%p", &list.hits[0]) || New().ListKey() != "" || page.Identity() != page.WithRead(2).Identity() || page.Identity() == New().Identity() {
		t.Fatal("unstable result identity")
	}
	if !page.WithRead(2).wait.Reading(2) || page.WithRead(2).WithResults(Target{}, list).wait.Pending() {
		t.Fatal("stale generation")
	}
	if row, ok := list.document.Row(0); !ok || row.Hint != "" || row.Path != "a" || row.Line != 1 || row.Text != "hit" || len(row.Ranges) != 1 {
		t.Fatal("wrong row", row)
	}
	sameName := found(gitread.Match{Path: "one/file", Line: 1}, gitread.Match{Path: "two/file", Line: 1})
	if row, ok := sameName.document.Row(0); !ok || row.Hint != "one/file" {
		t.Fatal("missing disambiguation", row)
	}
	if page.Marked().Revision() == 0 || !page.Marked().Has(0) || page.Marked().Len() != 1 || !slices.Equal(page.Marked().Sorted(), []int{0}) {
		t.Fatal("unavailable selection")
	}

	input[0].Text = "other"
	index["a"][1].Ranges[0].Start = 1
	if hit, _ := page.Selected(); hit.Text != "hit" || hit.Ranges[0].Start != 0 {
		t.Error("search input shared", hit)
	}
	subset := page.Subset()
	subset[0].Line = 7
	mark := page.MarkedMatches()
	mark[0].Ranges[0].End = 8
	out := page.Matches()
	out[0].Text = "changed"
	list.Matches()[0].Line = 9
	selected, _ := page.Selected()
	selected.Ranges[0].Start = 5
	if hit, _ := page.Selected(); hit.Line != 1 || hit.Text != "hit" || hit.Ranges[0].Start != 0 || hit.Ranges[0].End != 3 || page.Subset()[0].Line != 1 {
		t.Error("result shared", hit, page.Subset())
	}
	v, ok := page.Unread("rev")
	if !ok {
		t.Fatal("first file wasn't requested")
	}
	lines := []string{"hit"}
	page = page.Asking(v).WithNearby(v, lines)
	v.Hit.Ranges[0].Start = 9
	lines[0] = "different"
	displayed, _ := page.Displayed()
	displayed.Ranges[0].End = 99
	if got, _ := page.Displayed(); got.Ranges[0].Start != 0 || got.Ranges[0].End != 3 || page.displayed().lines[0] != "hit" || page.displayed().found[1].Ranges[0].Start != 0 {
		t.Error("file shared", got)
	}
}

func TestPendingSearchWithVisibleOldResultsIsNotReady(t *testing.T) {
	if (State{}).PageReady() || !(State{shown: true}).PageReady() || (State{next: &Target{}, shown: true}).PageReady() {
		t.Error("search page readiness")
	}
}
