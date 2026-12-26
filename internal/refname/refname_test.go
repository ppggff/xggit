package refname

import (
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func TestNamesTellKindLabelAndGroup(t *testing.T) {
	for _, tt := range []struct{ name, kind, label, group, text string }{
		{"refs/heads/topic/a", "branch", "topic/a", "BRANCHES", "分支"},
		{"refs/remotes/origin/topic/a", "remote", "origin/topic/a", "REMOTE / origin", "远程分支"},
		{"refs/tags/v1", "tag", "v1", "TAGS", "标签"},
		{"HEAD", "commit", "HEAD", "", "分支"},
	} {
		r := gitread.Ref{Name: tt.name, Kind: tt.kind}
		if Label(tt.name) != tt.label || Group(r) != tt.group || KindLabel(tt.name) != tt.text || IsReference(tt.kind) != (tt.group != "") {
			t.Error(tt.name, Label(tt.name), Group(r), KindLabel(tt.name), IsReference(tt.kind))
		}
	}
}

func TestHasHistoryRefusesOnlyKnownNamesWithoutCommit(t *testing.T) {
	refs := []gitread.Ref{{Name: "refs/tags/blob", Kind: "tag", TargetType: "blob"}, {Name: "refs/heads/a", Kind: "branch", TargetType: "commit"}}
	if HasHistory(refs, "refs/tags/blob") || !HasHistory(refs, "refs/heads/a") || !HasHistory(refs, "refs/heads/unknown") {
		t.Fatal("wrong references have a history")
	}
}

func TestWorktreeNamesExtendOnlyCollisions(t *testing.T) {
	names := WorktreeNames([]gitread.Worktree{{Path: "/a/src/p"}, {Path: "/b/src/p"}, {Path: "/c/p"}, {Path: "/a/docs"}, {Path: "/p"}})
	for path, want := range map[string]string{"/a/src/p": "a/src/p", "/b/src/p": "b/src/p", "/c/p": "c/p", "/a/docs": "docs", "/p": "/p"} {
		if names[path] != want {
			t.Errorf("%s = %q, want %q", path, names[path], want)
		}
	}
}

func fixture() []gitread.Ref {
	return []gitread.Ref{
		{Name: "refs/heads/topic", Kind: "branch", OID: "a", Upstream: "refs/remotes/origin/other"},
		{Name: "refs/remotes/origin/other", Kind: "remote", OID: "a"},
		{Name: "refs/remotes/fork/topic", Kind: "remote", OID: "a"},
		{Name: "refs/heads/plain", Kind: "branch", OID: "b"},
		{Name: "refs/tags/v1", Kind: "tag", OID: "a"},
	}
}

func keys(badges []Badge) (out []string) {
	for _, b := range badges {
		out = append(out, b.Key())
	}
	return out
}

func TestIndexKeepsItsOwnReadingAndNoticesChanges(t *testing.T) {
	refs, trees := fixture(), []gitread.Worktree{{Path: "/w", Head: "a"}}
	x := NewIndex(refs, trees)
	if !x.Matches(refs, trees) || (*Index)(nil).Matches(nil, nil) {
		t.Fatal("wrong match")
	}
	if r, ok := x.Lookup("refs/tags/v1"); !ok || r.Kind != "tag" {
		t.Fatal(r, ok)
	}
	if r, ok := x.Lookup("refs/tags/v2"); ok || r != (gitread.Ref{}) {
		t.Fatal(r, ok)
	}
	trees[0].Head = "b"
	if x.Matches(refs, trees) {
		t.Fatal("a moved worktree kept the reading")
	}
	trees[0].Head = "a"
	refs[0].OID = "b"
	if x.Matches(refs, trees) || x.Refs().At(0).OID != "a" {
		t.Fatal("an edit in place reached the reading or was missed")
	}
}

func TestBadgesOrderAndFoldTheTrackedRemote(t *testing.T) {
	head := Head{Path: "/w/main", Branch: "topic", OID: "a"}
	trees := []gitread.Worktree{{Path: "/w/main", Head: "a"}, {Path: "/b/same", Head: "a"}, {Path: "/a/same", Head: "a"}}
	x := NewIndex(fixture(), trees)
	got := x.Badges(head, "a")
	want := []string{"worktree:/w/main", "refs/heads/topic", "refs/remotes/fork/topic", "refs/tags/v1", "worktree:/b/same", "worktree:/a/same"}
	if !slices.Equal(keys(got), want) {
		t.Fatal(keys(got))
	}
	texts := []string{}
	for _, b := range got {
		texts = append(texts, b.Text())
	}
	if !slices.Equal(texts, []string{"HEAD", "⇄ topic", "fork/topic", "tag: v1", "WT: b/same", "WT: a/same"}) || got[1].Upstream != "refs/remotes/origin/other" {
		t.Fatal(texts, got[1])
	}
	shown := x.VisibleBadges(head, 2, func(oid string) bool { return oid == "a" || oid == "b" })
	if len(shown) != 2 || !slices.Equal(shown["a"], got) || !slices.Equal(shown["b"], x.Badges(head, "b")) || x.VisibleBadges(head, 0, func(string) bool { return true }) != nil {
		t.Fatal(shown)
	}
	if x.Badges(head, "c") != nil {
		t.Fatal("a commit without names has badges")
	}
}

func TestTrackingNeedsOneRemoteTipOfTheWholeReading(t *testing.T) {
	for name, edit := range map[string]func([]gitread.Ref) []gitread.Ref{
		"diverged":     func(r []gitread.Ref) []gitread.Ref { r[1].OID = "b"; return r },
		"no upstream":  func(r []gitread.Ref) []gitread.Ref { r[0].Upstream = ""; return r },
		"local":        func(r []gitread.Ref) []gitread.Ref { r[3].OID, r[0].Upstream = "a", r[3].Name; return r },
		"missing":      func(r []gitread.Ref) []gitread.Ref { r[0].Upstream = "refs/remotes/none"; return r },
		"empty tips":   func(r []gitread.Ref) []gitread.Ref { r[0].OID, r[1].OID = "", ""; return r },
		"last decides": func(r []gitread.Ref) []gitread.Ref { d := r[1]; d.OID = "b"; return append(r, d) },
	} {
		if x := NewIndex(edit(fixture()), nil); x.tracking != nil {
			t.Error(name, "paired", x.tracking)
		}
	}
	// The remote folds by name, also where an earlier duplicate points.
	refs := fixture()
	last := refs[1]
	last.OID, refs[0].OID = "b", "b"
	x := NewIndex(append(refs, last), nil)
	if slices.Contains(keys(x.Badges(Head{}, "a")), last.Name) || slices.Contains(keys(x.Badges(Head{}, "b")), last.Name) {
		t.Fatal("the tracked remote is shown on its own")
	}
}

func TestHeadBadgeNamesTheBranchThatPointsElsewhere(t *testing.T) {
	branch := []gitread.Ref{{Name: "refs/heads/topic", Kind: "branch", OID: "b"}}
	for name, tt := range map[string]struct {
		refs  []gitread.Ref
		trees []gitread.Worktree
		head  Head
		want  string
	}{
		"elsewhere": {branch, nil, Head{"/w", "topic", "a"}, "HEAD → topic"},
		"absent":    {nil, nil, Head{"/w", "topic", "a"}, "HEAD → topic"},
		"detached":  {branch, nil, Head{"/w", "", "a"}, "HEAD"},
		"listed":    {branch, []gitread.Worktree{{Path: "/w", Head: "a"}}, Head{"/w", "topic", "a"}, "HEAD → topic"},
	} {
		if got := NewIndex(tt.refs, tt.trees).Badges(tt.head, "a"); len(got) != 1 || got[0].Label != tt.want || got[0].Path != "/w" || got[0].OID != "a" {
			t.Error(name, got)
		}
	}
	// The list of worktrees may be older than the repository's own HEAD.
	stale := NewIndex(branch, []gitread.Worktree{{Path: "/w", Head: "a"}})
	got := stale.VisibleBadges(Head{"/w", "topic", "c"}, 2, func(oid string) bool { return oid == "a" || oid == "c" })
	for _, oid := range []string{"a", "c"} {
		if len(got[oid]) != 1 || got[oid][0].Kind != "worktree" || got[oid][0].OID != oid {
			t.Error("HEAD has no badge at", oid, got)
		}
	}
	if got := NewIndex(nil, nil).Badges(Head{Path: "/w"}, ""); got != nil {
		t.Fatal("an unborn HEAD has a badge", got)
	}
}

func TestBadgesPutTheCurrentBranchThenLocalThenRemoteNamesFirst(t *testing.T) {
	refs := []gitread.Ref{
		{Name: "refs/remotes/a/first", OID: "a", Kind: "remote"},
		{Name: "refs/heads/able", OID: "a", Kind: "branch", Upstream: "refs/remotes/origin/gone"},
		{Name: "refs/heads/topic", OID: "a", Kind: "branch"},
	}
	got := NewIndex(refs, nil).Badges(Head{Branch: "topic"}, "a")
	if want := []string{"refs/heads/topic", "refs/heads/able", "refs/remotes/a/first"}; !slices.Equal(keys(got), want) {
		t.Fatal(keys(got))
	}
	if got[1].Upstream != "" {
		t.Fatal("an upstream that was not read is shown as tracked", got[1])
	}
}

func TestPublishedReferenceViewsSortWithoutRewritingTheIndex(t *testing.T) {
	rows := []gitread.Ref{{Name: "b", OID: "b1"}, {Name: "a"}, {Name: "b", OID: "b2"}}
	x := NewIndex(rows, nil)
	original := x.Refs()
	ascending := func(a, b gitread.Ref) int { return strings.Compare(a.Name, b.Name) }
	sorted := original.Sorted(ascending)
	if sorted.Len() != 3 || sorted.At(0) != rows[1] || sorted.At(1) != rows[0] || sorted.At(2) != rows[2] || original.Shares(sorted) || original.Lends(rows) || !x.Matches(rows, nil) {
		t.Fatal("sorting changed the snapshot or equal-name order")
	}
	if !sorted.Shares(sorted.Sorted(ascending)) || !sorted.Slice(1, 3).Matches([]gitread.Ref{rows[0], rows[2]}) || original.Slice(0, 0).Lends(rows) {
		t.Fatal("unexpected snapshot sharing")
	}
	changed := original.At(0)
	changed.OID = "changed"
	if original.At(0).OID == changed.OID || !original.Matches(rows) {
		t.Fatal("row was lent out")
	}
}
