package discussion

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
)

func lineContent() Content {
	start, end := strings.Repeat("1", 40), strings.Repeat("2", 40)
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 5, NewStart: 8, Lines: []string{" shared", "-before", "+after", "\\ No newline", "", " next"}}}}
	return Content{Anchor: collaboration.Anchor{OID: end, Old: start, New: end, Kind: "comparison"}, Path: "file.txt", Document: filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil)}
}
func TestAnchorBindsSideAndOnlyFullyReadLines(t *testing.T) {
	c := lineContent()
	for _, tc := range []struct {
		side      string
		at        int
		rev, text string
	}{{"old", 5, c.Anchor.Old, "before"}, {"new", 8, c.Anchor.New, "after"}} {
		a, err := c.Line(tc.side, tc.at, tc.at+2)
		if err != nil || a.Line != tc.at || a.EndLine != tc.at+2 || a.Kind != "line" || a.Side != tc.side || a.Path != "file.txt" || a.OID != tc.rev || a.Context != collaboration.Hash("shared\n"+tc.text+"\nnext\n") {
			t.Fatal(a, err)
		}
		key := collaboration.AnchorEditor(a)
		if b, err := ParseAnchor(key); err != nil || !SameAnchor(a, b) || !MatchesAnchor(collaboration.State{}, key, a) {
			t.Fatal(b, err)
		}
		for _, edit := range []func(*collaboration.Anchor){
			func(b *collaboration.Anchor) { b.Path = "x" }, func(b *collaboration.Anchor) { b.Side = "" }, func(b *collaboration.Anchor) { b.Line++ }, func(b *collaboration.Anchor) { b.EndLine++ }, func(b *collaboration.Anchor) { b.Context = "other" }, func(b *collaboration.Anchor) { b.Worktree = "another" }, func(b *collaboration.Anchor) { b.Source = "another" }, func(b *collaboration.Anchor) { b.Snapshot = "old" }, func(b *collaboration.Anchor) { b.New = "new" }, func(b *collaboration.Anchor) { b.Old = "old" },
		} {
			b := a
			edit(&b)
			ak, ok := AnchorKey(a)
			bk, valid := AnchorKey(b)
			if SameAnchor(a, b) || ak == bk || !ok || !valid {
				t.Fatal("line identity lost", b)
			}
		}
	}
	for _, tc := range []struct {
		side       string
		start, end int
	}{{"left", 1, 2}, {"old", 0, 1}, {"new", 4, 2}, {"old", 4, 5}, {"new", 9, 11}} {
		if _, err := c.Line(tc.side, tc.start, tc.end); err == nil {
			t.Fatalf("accepted invalid range: %+v", tc)
		}
	}
	if _, err := (Content{Path: "file"}).Line("old", 1, 1); err == nil {
		t.Fatal("accepted missing patch")
	}
	c.Anchor.Worktree = "tree"
	c.Anchor.OID = "head"
	if a, err := c.Line("old", 5, 5); err != nil || a.OID != "head" || !Working(a) {
		t.Fatal(a, err)
	}
	if _, err := ParseAnchor("anchor:???"); err == nil {
		t.Fatal("malformed editor")
	}
}
func TestDraftTargetsPreserveSpaceAndParent(t *testing.T) {
	s := discussionData()
	p := discussionPage()
	if p.CommitLoaded("") || !p.CommitLoaded("1") || !p.CommitLoaded("2") || p.CommitLoaded("3") {
		t.Fatal("unverified commit")
	}
	for _, tc := range []struct {
		editor, id, target, parent string
		rev                        uint64
	}{
		{"todo:new", "todo.create", "", "", 0}, {"todo:new-composite", "todo.create", "", "", 0}, {"todo:one", "todo.update", "one", "", 5}, {"item-note:one:ref", "todo.update", "one", "", 5},
		{"thread:commit:1", "thread.create", "1", "", 0}, {"thread:todo:one", "thread.create", "one", "", 0},
		{"reply-to:c", "comment.reply", "t", "c", 4}, {"reply:t", "comment.reply", "t", "", 4}, {"convert:t", "todo.create-from-thread", "t", "", 4}, {"comment:c", "comment.edit", "c", "", 7},
	} {
		r, cmd, err := DraftRequest(s, "s", "p", tc.editor)
		if err != nil || cmd != tc.id || r.DraftID != "p/"+tc.editor || r.Page != "p" || r.Repository != "s" || r.Parent != tc.parent || r.Target != tc.target || r.ExpectedRevision != tc.rev {
			t.Fatal(tc, r, cmd, err)
		}
		switch tc.editor {
		case "todo:new-composite":
			if r.TodoType != collaboration.TodoComposite {
				t.Fatal("lost type")
			}
		case "todo:one":
			if r.Title != "alpha" || r.Body != "first body" {
				t.Fatal("lost text")
			}
		case "convert:t":
			if r.Body != "root" {
				t.Fatal("used a retracted comment")
			}
		case "item-note:one:ref":
			if r.Body != "note" {
				t.Fatal("lost item note")
			}
		}
		a, thread, err := DraftTarget(s, collaboration.Draft{Space: "s", Kind: tc.editor})
		if err != nil {
			t.Fatal(err)
		}
		if tc.target == "t" || tc.id == "comment.edit" {
			if thread != "t" || !SameAnchor(a, s.Threads["t"].Anchor) {
				t.Fatal(tc, thread, a)
			}
		}
	}
	for _, editor := range []string{"bad", "todo:foreign", "item-note:one", "item-note:one:missing", "item-note:foreign:item", "reply-to:bad", "reply:z", "convert:z", "comment:missing", "thread:missing", "anchor:??", "unknown:t"} {
		if _, _, err := DraftRequest(s, "s", "p", editor); err == nil {
			t.Fatal(editor)
		}
	}
	for _, editor := range []string{"bad", "reply:z", "reply-to:unknown", "unknown:t", "thread:missing"} {
		if _, _, err := DraftTarget(s, collaboration.Draft{Space: "s", Kind: editor}); err == nil {
			t.Fatal(editor)
		}
	}
	a := collaboration.Anchor{Kind: "commit", OID: "1"}
	editor := collaboration.AnchorEditor(a)
	if r, id, err := DraftRequest(s, "s", "p", editor); err != nil || id != "thread.create" || r.Anchor != a || r.Kind != "commit" || r.OID != "1" {
		t.Fatal(r, id, err)
	}
	d := collaboration.Draft{ID: "p/todo:one", Space: "s", Page: "p", Kind: "todo:one", Anchor: a, Title: "mine", Body: "draft", BaseRevision: 2}
	s.Drafts[d.ID] = d
	if r, _, err := DraftRequest(s, "s", "p", d.Kind); err != nil || r.Anchor != a || r.Body != "draft" || r.Title != "mine" || r.ExpectedRevision != 2 {
		t.Fatal("stored base was replaced")
	}
	if b, thread, err := DraftTarget(s, d); err != nil || b != a || thread != "" {
		t.Fatal(b)
	}
	th := s.Threads["t"].Anchor
	if !MatchesAnchor(s, "reply:t", th) || !MatchesAnchor(s, "reply-to:c", th) || MatchesAnchor(s, "missing", th) || !MatchesAnchor(s, "thread:commit:1", a) || MatchesAnchor(s, "thread:commit:2", a) {
		t.Fatal("editor bound to wrong destination")
	}
}
func TestAnchorWindowAndLocationStayWithinSpace(t *testing.T) {
	s := discussionData()
	for _, tc := range []struct {
		a  collaboration.Anchor
		ok bool
	}{
		{collaboration.Anchor{Kind: "commit"}, true}, {lineContent().Anchor, true}, {collaboration.Anchor{Kind: "comparison", Old: "HEAD", New: "ref"}, false},
		{collaboration.Anchor{Kind: "working", Worktree: "tree"}, true}, {collaboration.Anchor{Kind: "working", Snapshot: "s", OID: strings.Repeat("a", 40)}, true}, {collaboration.Anchor{Kind: "working", Snapshot: "s", OID: "HEAD"}, false}, {collaboration.Anchor{Kind: "todo", Todo: "one"}, false}, {collaboration.Anchor{Kind: "repo"}, false},
	} {
		if Windowed(tc.a) != tc.ok || !SameAnchor(tc.a, tc.a) {
			t.Fatal(tc)
		}
		if _, ok := AnchorKey(tc.a); !ok {
			t.Fatal(tc)
		}
	}
	if a, err := Location(s, "s", "thread:t"); err != nil || a != s.Threads["t"].Anchor {
		t.Fatal(err)
	}
	if a, err := Location(s, "s", "one"); err != nil || a != s.Todos["one"].Anchor {
		t.Fatal(err)
	}
	for _, id := range []string{"thread:z", "thread:missing", "foreign", "absent"} {
		if _, err := Location(s, "s", id); err == nil {
			t.Fatal(id)
		}
	}
	if CheckOpen(nil, "s", "") != nil || CheckOpen(nil, "s", "one") == nil {
		t.Fatal("unavailable store")
	}
	if item, err := Item(s.Todos["one"], "5", "ref"); err != nil || item.Note != "note" {
		t.Fatal(err)
	}
	for _, a := range [][2]string{{"bad", "ref"}, {"4", "ref"}, {"5", "other"}} {
		if _, err := Item(s.Todos["one"], a[0], a[1]); err == nil {
			t.Fatal(a)
		}
	}
}
