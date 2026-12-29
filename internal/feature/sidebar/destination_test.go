package sidebar

import (
	"errors"
	"slices"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestActivationNeverFallsBackToAnotherRow(t *testing.T) {
	rows := []Row{{Header: true, Target: Branches}, {Kind: "branch", Target: "main"}, {Kind: "tag", Target: "tree"}, {Kind: "tag", Target: "history"}, {Kind: "file", Target: "rev", Path: "a:b"}}
	p := Projection{key: "rows", rows: rows}
	b := Binding{Run: "run", Epoch: 1, Repository: &gitread.Repo{Path: "repo"}, Cursor: "filtered-out"}
	lookups := 0
	f := Front{Present: true, Window: true, Page: "p", Binding: b, RepositoryMatches: func(id string) bool { return id == "repo" }, HasHistory: func(id string) bool { return id == "history" }, Project: func() Projection { lookups++; return p }}
	n := Navigate{Direction: "activate", Page: "p", Repository: "repo", ProjectionToken: p.Token(b)}
	if _, err := n.Destination(f); err == nil || lookups != 1 {
		t.Fatal("activated the first visible row instead of the original")
	}
	for i, want := range []Route{MoveCursor, LocateHistory, OpenTag, LocateHistory, OpenPage} {
		n.Target = RowKey(rows[i])
		lookups = 0
		d, err := n.Destination(f)
		if err != nil || d.Route != want || lookups != 1 || i > 0 && (d.Key != n.Target || d.Row != rows[i]) {
			t.Fatal(i, d, err, lookups)
		}
	}
	n.Direction = "next"
	if d, err := n.Destination(f); err != nil || d.Route != MoveCursor {
		t.Fatal(d, err)
	}
	n.Direction = "activate"
	for _, change := range []func(*Front){func(v *Front) { v.Window = false }, func(v *Front) { v.Covered = true }, func(v *Front) { v.Page = "replaced" }, func(v *Front) { v.Binding.Instance++ }, func(v *Front) { v.Binding.Cursor = "moved" }, func(v *Front) { v.Binding.Epoch = 0 }} {
		next := f
		change(&next)
		if _, err := n.Destination(next); err == nil {
			t.Fatal("invalid binding")
		}
	}
	list := RowsOf(rows)
	rows[1].Target = "changed"
	key := RowKey(list.At(1))
	if list.Len() != 5 || list.At(1).Target != "main" || list.CursorIndex("missing") != 0 || list.Exact("missing") != -1 {
		t.Fatal("row ownership")
	}
	for i, r := range list.All() {
		if r != list.At(i) {
			t.Fatal(i)
		}
	}
	if i, s, e, err := list.Select(State{}, cmdkernel.Owner{}, key); err != nil || i != 1 || s.Cursor() != key || e.After.Reference != key {
		t.Fatal(i, s, e, err)
	}
	if _, _, _, err := list.Select(State{}, cmdkernel.Owner{}, "missing"); err == nil {
		t.Fatal("moved stale cursor")
	}
}
func TestProjectionCachesRowsButNotCursorAndMaps(t *testing.T) {
	r := &gitread.Repo{Path: "repo"}
	s := State{}.WithCollapsed(map[string]bool{Branches: true})
	row := Row{Header: true, Target: Branches}
	src := Source{State: s}
	count := 0
	project := func(p Projection) Projection {
		return src.Project(p, "refs", r, 7, func() ([]Row, State) { count++; return []Row{row}, s })
	}
	p := project(Projection{})
	src.State = s.WithCursor("moved")
	q := project(p)
	if count != 1 || p.Key() != q.Key() || !q.AllCollapsed() || !q.Closed(Branches) || q.LabelFocus(0) != 0 {
		t.Fatal(count, q)
	}
	rows, folds := q.Snapshot()
	rows[0].Target = "z"
	folds.Collapsed[Branches] = false
	if q.List().At(0) != row || !q.Closed(Branches) || AllCollapsed(nil, folds) || AllCollapsed([]Row{row}, folds) {
		t.Fatal("mutable projection")
	}
	a, b := q.Collapsed()
	if !slices.Equal(a, []string{Branches}) || b == nil || q.Describe(s, nil).Filter != "" || q.Page(s, nil, "t").Token != "t" || q.Token(Binding{}) != "" {
		t.Fatal("summary")
	}
	if d := q.Directories(); len(d) != 1 || d[0].Expanded || d[0].Key != RowKey(row) {
		t.Fatal(d)
	}
	src.State = s.WithMode(References)
	project(q)
	src.State = s.WithMode(Selected)
	src.Dynamic = true
	src.ReferenceMode = "all"
	project(q)
	if count != 3 {
		t.Fatal("reused old scope")
	}
	x := Row{Kind: "file", Target: "revision", Path: "path"}
	if x.Starred(nil) || !x.Starred([]bookmark.Bookmark{x.Bookmark()}) || s.ArrangedFavorites().Group(Favorites).Order != Custom {
		t.Fatal("favorite")
	}
}
func TestRequestChecksTargetBeforeReadingRows(t *testing.T) {
	off := func() bool { return false }
	open := func(addr cmdexec.Address) (int, string, error) { return 1, addr.Page, nil }
	args := Expand{Page: "p", Tree: "sidebar", Expanded: cmdexec.Bool(false)}
	if got, err := ExpansionFor(args, off, open); err != nil || got.Owner != 1 || got.Page != "p" || got.Files {
		t.Fatal(got, err)
	}
	if _, err := ExpansionFor(args, func() bool { return true }, open); err == nil {
		t.Fatal("covered")
	}
	args.Expanded = nil
	if _, err := ExpansionFor(args, off, open); err == nil {
		t.Fatal("missing expansion")
	}
	if _, err := ExpansionFor(args, off, func(cmdexec.Address) (int, string, error) { return 0, "", errors.New("missing") }); err == nil || err.Error() != "missing" {
		t.Fatal(err)
	}
	if got, err := ExpansionFor(Expand{Tree: "files"}, nil, open); err != nil || !got.Files {
		t.Fatal(got, err)
	}
	for _, env := range []Environment{{}, {Epoch: 1}, {Epoch: 1, Available: true, Token: func() string { return "stale" }}, {Epoch: 1, Available: true, Token: func() string { return "t" }}} {
		if _, err := (Request{Token: "t"}).Plan(State{}, env); err == nil {
			t.Fatal("invalid owner")
		}
	}
	asked := false
	rows := []Row{{Header: true, Target: Branches}}
	env := Environment{Epoch: 1, Available: true, Writable: true, Snapshot: func() ([]Row, Folds) { return rows, Folds{} }, Containers: func([]Row, Folds) []Row { asked = true; return rows }, Project: func(State) []Row { return rows }}
	if _, err := (Request{Expanded: cmdexec.Bool(false)}).Plan(State{}, env); err != nil || !asked {
		t.Fatal(err, asked)
	}
}
