package discussion

import (
	"slices"
	"strings"
	"testing"
	"time"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/sourceread"
	"xggit/internal/workingcommentread"
)

func TestCommitDestinationRetainsExactPairAndParent(t *testing.T) {
	old, id := strings.Repeat("1", 40), strings.Repeat("2", 40)
	co := gitread.Commit{OID: id, Parents: []string{"first", old}}
	a := collaboration.Anchor{Kind: "commit", OID: id, New: id, Old: old}
	locate := func(a collaboration.Anchor) Destination {
		d, err := Locate(a, "thread:123")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := locate(a)
	if p := d.CommitPage(co, "empty"); p.Parent != 1 || p.Old != old || p.New != id || len(p.Selected) != 1 || !d.OpenView(View{}).Open {
		t.Fatal(p)
	}
	if p := d.CommitPage(gitread.Commit{}, "empty"); p.Parent != -1 || p.Old != "empty" {
		t.Fatal(p)
	}
	a.Kind, a.OID, a.Path, a.Line, a.EndLine, a.Side = "line", "", "file", 3, 3, "new"
	d = locate(a)
	p := d.CommitPage(co, "empty")
	if p.Commit != id || !p.DiffLine || !slices.Equal(p.Selected, []string{old, id}) || d.OpenView(View{}).Thread != "123" {
		t.Fatal(p)
	}
	if side, n := DestinationLine(a); side != "new" || n != 3 {
		t.Fatal(side, n)
	}
	a.Old = id
	d = locate(a)
	if p := d.CommitPage(co, ""); !p.SourceLine || p.DiffLine || len(p.Selected) != 1 {
		t.Fatal(p)
	}
	if side, n := DestinationLine(a); side != "source" || n != 3 {
		t.Fatal(side, n)
	}
	a.Kind = "repo"
	if d := locate(a); d.Route != RepositoryRoute || d.Thread != "123" {
		t.Fatal(d)
	}
	if side, n := DestinationLine(a); side != "" || n != 0 {
		t.Fatal(side, n)
	}
	if _, err := Locate(collaboration.Anchor{Kind: "commit"}, ""); err == nil {
		t.Fatal("empty commit")
	}
}

func TestLocationRechecksLoadedContentAndOriginalWorktree(t *testing.T) {
	c := lineContent()
	content := func() Content { return c }
	a, err := c.Line("new", 8, 9)
	if err != nil {
		t.Fatal(err)
	}
	v := VisibleLocation{Path: c.Path, HasDiff: true}
	pending := PendingLocation{Kind: pagekind.History, Path: c.Path, Comparison: gitread.Comparison{Old: a.Old, New: a.New}}
	if !pending.Matches(a) || !v.Matches(a, content) {
		t.Fatal("same diff")
	}
	a.Context = "wrong"
	if !pending.Matches(a) || v.Matches(a, content) {
		t.Fatal("a pending match skipped the final context check")
	}
	a.Old, a.Line, a.EndLine = a.New, 1, 1
	a.Context = sourceread.LineFingerprint("text", 1, 1)
	pending.SourceRev, pending.Mode = a.New, 1
	v.HasSource, v.Source, v.Revision, v.Preview, v.Text = true, a.Path, a.New, 1, func() string { return "text" }
	if !pending.Matches(a) || !v.Matches(a, content) {
		t.Fatal("fixed source")
	}
	a.Kind = "commit"
	a.OID = a.New
	pending.Commit = a.OID
	if !pending.Matches(a) {
		t.Fatal("single commit")
	}
	if !v.Matches(c.Anchor, content) {
		t.Fatal("comparison")
	}
	a = c.Anchor
	pending.Kind = pagekind.Compare
	if !pending.Matches(a) {
		t.Fatal("pair")
	}
	a.Kind, a.Worktree = "working", "right"
	if pending.Matches(a) {
		t.Fatal("reused pending worktree")
	}
	pages := []string{"other", "right"}
	loc := func(x string) string { return x }
	if p, err := LocationPage(a, "other", slices.All(pages), loc); err != nil || p != "right" {
		t.Fatal(p, err)
	}
	if _, err := LocationPage(a, "other", slices.All(pages[:1]), loc); err == nil {
		t.Fatal("missing worktree")
	}
	if p, err := LocationPage(a, "right", slices.All(pages[:1]), loc); err != nil || p != "right" {
		t.Fatal(p, err)
	}
}

func TestWorkingLineFollowsVerifiedMoveButPreservesDraftIdentity(t *testing.T) {
	base := lineContent()
	doc := DisplaySource{Kind: pagekind.Working, Commit: "display", Head: "later", Location: "folder", Working: true, Target: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "display", New: "WORKTREE", Scope: "all"}}}
	c := doc.Content(base.Path, base.Document)
	if c.Anchor.OID != "display" || c.Anchor.Source != "all" || c.Anchor.Worktree != "folder" {
		t.Fatal(c.Anchor)
	}
	if v := (DisplaySource{Selected: 2}).Anchor(); v.Kind != "comparison" {
		t.Fatal(v)
	}
	a, err := c.Line("new", 8, 9)
	if err != nil {
		t.Fatal(err)
	}
	a.Line, a.EndLine = 18, 19
	key := collaboration.AnchorEditor(a)
	pos := workingcommentread.Location{Status: "current", Path: c.Path, Line: 8, End: 9}
	if _, ok := ShownLine(key, true, 0, pagekind.Working, false); !ok || !c.HasLine(key, a, pos, nil) {
		t.Fatal("missed verified line")
	}
	if _, ok := ShownLine(key, true, 0, pagekind.Working, true); ok {
		t.Fatal("loading")
	}
	if row, ok := c.WorkingLine(a, pos); !ok || row.Line != 8 || row.End != 9 {
		t.Fatal(row)
	}
	d, err := LocateWorking(a, "t", pos)
	if err != nil || !d.Current || d.Location.Line != 8 || !d.OpenView(View{}).Expanded[key] || WorkingTitle("x/y") != "未提交 · y" {
		t.Fatal(d, err)
	}
	if loc, e := Locate(a, "thread:t"); e != nil || loc.Route != WorkingRoute {
		t.Fatal(loc, e)
	}
	if _, err := LocateWorking(a, "t", workingcommentread.Location{Status: "pending"}); err == nil {
		t.Fatal("pending")
	}
	yes := func() bool { return true }
	read := func() (string, collaboration.Anchor, string, bool) { return key, a, "old", true }
	if !DraftAt(a, key, c.Path, yes, read, func() string { return "old" }) || DraftAt(a, key, c.Path, yes, read, func() string { return "new" }) || DraftAt(a, key, "other", yes, nil, nil) {
		t.Fatal("reused another document")
	}
	if c.HasLine(key, a, workingcommentread.Location{}, func() bool { return false }) || !c.HasLine(key, a, workingcommentread.Location{}, yes) {
		t.Fatal("draft fallback")
	}
	a.Source = "unknown"
	if _, ok := c.WorkingLine(a, pos); ok {
		t.Fatal("different scope")
	}
	d, err = LocateWorking(a, "t", workingcommentread.Location{Status: "legacy"})
	if err != nil || d.Current || !d.OpenView(View{}).HistoryOpen || d.Scope != "unstaged" {
		t.Fatal(d, err)
	}
}

func TestWorkingLocationValidityIncludesGenerationAndRetry(t *testing.T) {
	projection := &Projection{generation: 1}
	repo := &gitread.Repo{Path: "work", Head: "a"}
	key := projection.WorkingKey(repo, 3, "before")
	now := time.Unix(99, 0)
	rows := map[string]workingcommentread.Location{"one": {Status: "history"}}
	cache := WorkingLocations{}.Updated(key, rows, 2, now)
	if cache.Count() != 1 || cache.Revision() != 1 || cache.Due(key, now.Add(14*time.Second)) || !cache.Due(key, now.Add(15*time.Second)) {
		t.Fatal(cache)
	}
	current := func() string { return projection.WorkingKey(repo, 3, "before") }
	v := cache.Current(false, false, false, "", current)
	if !v.Ready() || WorkingRow(v, "one").Status != "history" || WorkingRow(v, "gone").Status != "pending" {
		t.Fatal(v)
	}
	projection.generation++
	if cache.Current(false, false, false, "", current).Ready() || cache.Current(true, false, false, "", nil).Ready() || !cache.Due(current(), now) {
		t.Fatal("old rows visible")
	}
	if cache.Summary(pagekind.Working, State{}, true, false, nil) != nil {
		t.Fatal("closed panel")
	}
	notes := State{}.WithView(View{Open: true})
	if v := cache.Summary(pagekind.Working, notes, true, true, func() (*Projection, collaboration.Anchor, string, WorkingRows) {
		return projection, collaboration.Anchor{}, "work", v
	}); v.Revision != 1 {
		t.Fatal(v)
	}
	if BranchKey("main", nil, "a", repo, "source", gitread.Executor{}, nil, 1) == BranchKey("main", nil, "a", repo, "source", gitread.Executor{}, nil, 2) {
		t.Fatal("epoch ignored")
	}
}

func TestLocationRoutesKeepTheOriginalThreadAndPendingLine(t *testing.T) {
	todo, err := Locate(collaboration.Anchor{Kind: "todo"}, "thread:1")
	if err != nil || todo.Route != TodoRoute {
		t.Fatal(todo, err)
	}
	repo, err := Locate(collaboration.Anchor{Kind: "repo"}, "thread:two")
	if err != nil || repo.Route != RepositoryRoute {
		t.Fatal(repo, err)
	}
	if view := repo.ThreadView(View{Open: true, Thread: "one"}); !view.Open || view.Thread != "two" {
		t.Fatal(view)
	}
	ref := strings.Repeat("a", 40)
	d, err := Locate(collaboration.Anchor{Kind: "line", Path: "file", Side: "new", Old: "left", New: ref, Line: 7}, "thread:3")
	if err != nil || d.Route != CommitRoute || d.Title(func(id string) string { return id[:6] }) != "评论位置 · aaaaaa" {
		t.Fatal(d, err)
	}
	notes := State{}.AtCommit(d, d.CommitPage(gitread.Commit{}, "empty"))
	d.Anchor.Old, d.Anchor.Line = ref, 9
	if a := notes.Comment(); a == nil || a.Line != 7 || a.Old != "left" || notes.Line() != 0 {
		t.Fatal(a, notes.Line())
	}
	source := State{}.AtCommit(d, d.CommitPage(gitread.Commit{}, "empty"))
	if source.Line() != 9 || source.Comment() != nil {
		t.Fatal(source.Line(), source.Comment())
	}
	if kept := source.AtCommit(Destination{}, CommitDestination{}); kept.Line() != 9 {
		t.Fatal(kept.Line())
	}
}

func TestReusePreservesExpandedEditorsAndPanelState(t *testing.T) {
	anchor := collaboration.Anchor{Kind: "line", Path: "other.txt", Line: 8, EndLine: 9, Side: "new", New: strings.Repeat("a", 40)}
	key := collaboration.AnchorEditor(anchor)
	original := State{}.WithView(View{Thread: "prior", Expanded: map[string]bool{"other": true}, HistoryOpen: true, Positions: map[string]float32{"other": 2}})
	v := original.AtReading(anchor, "thread:new")
	if v.Thread() != "new" || !v.Expanded(key) || !v.Expanded("other") || v.Open() || !v.HistoryOpen() || v.Position("other") != 2 || v.Mount() != original.Mount()+1 || original.Expanded(key) || original.Thread() != "prior" {
		t.Fatal(original.View(), v.View())
	}
	same := v.AtReading(anchor, "new")
	if same.Mount() != v.Mount() {
		t.Fatal("reopened a mounted editor")
	}
	if got := (State{}).AtReading(anchor, "thread:thread:id"); got.Thread() != "thread:id" || !got.Expanded(key) {
		t.Fatal(got.View())
	}
	nonline := v.AtReading(collaboration.Anchor{Kind: "commit"}, "commit-thread")
	if !nonline.Open() || !nonline.Expanded(key) || nonline.Thread() != "commit-thread" || v.Open() {
		t.Fatal(nonline.View())
	}
}
func TestWorkingDestinationUsesVerifiedLineAndOriginalEditor(t *testing.T) {
	a := collaboration.Anchor{Kind: "line", Path: "old", Worktree: "tree", Line: 2, EndLine: 2, Side: "new"}
	dest, err := LocateWorking(a, "thread", workingcommentread.Location{Status: "current", Path: "moved", Line: 9, End: 10})
	if err != nil {
		t.Fatal(err)
	}
	s := State{}.AtWorking(dest)
	dest.Location.Line = 100
	if !s.Open() || s.Comment() == nil || s.Comment().Path != "moved" || s.Comment().Line != 9 || !s.Expanded(collaboration.AnchorEditor(a)) {
		t.Fatal(s.View(), s.Comment())
	}
	old, err := LocateWorking(a, "thread", workingcommentread.Location{Status: "history"})
	if err != nil {
		t.Fatal(err)
	}
	if shown := (State{}).AtWorking(old); !shown.HistoryOpen() || shown.HistoryThread() != "thread" || shown.Comment() != nil {
		t.Fatal(shown.View())
	}
	for _, anchor := range []collaboration.Anchor{{Kind: "line"}, {Kind: "commit", Worktree: "tree"}} {
		if _, ok := DisplayedWorkingLine(anchor, workingcommentread.Location{}, nil); ok {
			t.Fatal("looked up a non-working line")
		}
	}
}
