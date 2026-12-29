package navigator

import (
	"errors"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestNavigatorSourcesRetainCompactCommitsAndCurrentReadingIdentity(t *testing.T) {
	repo := &gitread.Repo{Common: "repo", Path: "/tree"}
	common := repo.Identity()
	oid := strings.Repeat("a", 40)
	other := strings.Repeat("b", 40)
	file := Record{Kind: "page", Common: common, Worktree: repo.Path, PageKind: pagekind.File, Target: oid, Path: "saved"}
	visits := Records([]Record{file, {Kind: "commit", Common: common, Worktree: repo.Path, Target: oid}, {Kind: "commit", Common: "other", Worktree: repo.Path, Target: "foreign"}})
	stars := []bookmark.Bookmark{{Kind: "commit", Target: oid, Label: "given"}, {Kind: "file", Target: oid, Path: "saved"}, {Kind: "blame", Target: oid, Path: "live"}, {Kind: "branch", Target: "gone"}, {Kind: "remote", Target: "ref"}}
	wanted := visits.SavedCommits(common, repo.Path, stars, []bookmark.Bookmark{{Kind: "commit", Target: "recent"}})
	if len(wanted) != 2 || !wanted[oid] || !wanted["recent"] {
		t.Fatal(wanted)
	}
	if count, save := Searchable.Capacity(100, func() map[string]bool { return wanted }); count != 2 || save == nil {
		t.Fatal(count)
	}
	if count, save := Expanded.Capacity(100, nil); count != 100 || save != nil {
		t.Fatal(count)
	}
	owner := func(int) (string, string) { return common, repo.Path }
	page := func(int) (string, string) { return repo.Path, "page" }
	b := NewBuilder[int, int](10)
	c := Collect(b, 1, original, gitread.Short, func(v item) string { return v.SourceKey(owner, page) })
	trees := []gitread.Worktree{{Path: "/other", Branch: "main", Head: oid}}
	refs := []gitread.Ref{{Name: "ref", Kind: "remote"}, {Name: "hidden", Kind: "branch"}}
	c.Session(1, repo, trees, "name", "source")
	c.Page(1, 2, 2, PageRow{Title: "page", Path: "live", Commit: oid, Kind: pagekind.Blame, Worktree: repo.Path})
	c.Page(1, 3, 2, PageRow{Title: "version", Revision: oid, Kind: pagekind.Tag, Worktree: repo.Path})
	c.Catalog(0, "label", "/catalog", "group", true, true)
	c.RecentPaths([]string{repo.Path, "ssh:host/path"})
	c.References(trees, refs, func(s string) (bool, bool, bool) { return s == "hidden", true, false })
	c.Commits(2, 8, wanted, func(i int) (string, string, string, int) {
		if i == 0 {
			return oid, "title", "user", 5
		}
		return other, "compact", "user", 22
	})
	c.Bookmarks(stars, true, visits, refs, func(r Record) int {
		if r.Path == "live" {
			return 2
		}
		return 0
	}, func(int) string { return "live" }, func(string) error { return errors.New("source changed") })
	c.Bookmarks([]bookmark.Bookmark{{Kind: "custom", Target: "fallback"}}, false, visits, refs, nil, nil, nil)
	c.RecentPages(visits, func(Record) (int, string) { return 2, "" })
	c.Command("repo.open", "Open", "", CommandKeywords("repo.open", "打开", "Open"), false)
	c.Command("history.main", "History", "", CommandKeywords("history.main", "历史", "History"), true)
	source := b.Publish()
	if source.Commits().Len() != 1 || source.Commits().At(0).Target != other {
		t.Fatal(source.Commits().Len())
	}
	var live, missing, saved, starred, command bool
	for _, row := range source.Rows() {
		if row.Owner != 0 && (row.Common != common || row.SourceID != "source" || row.Worktree != repo.Path) {
			t.Fatal("missing owner", row)
		}
		if row.Target == "foreign" || row.ID == "" {
			t.Fatal(row)
		}
		live = live || row.Page == 2 && row.Target == oid && row.Recent && row.Current
		missing = missing || row.Target == "gone" && row.Disabled != ""
		saved = saved || row.RecentID == RecordID(file) && row.Disabled == "source changed"
		starred = starred || row.Kind == "commit" && row.Target == oid && row.Star && row.Recent
		command = command || row.Command == "history" && row.Owner == 1
	}
	if !live || !missing || !saved || !starred || !command {
		t.Fatal(live, missing, saved, starred, command)
	}
	for _, id := range []string{"navigation.files.select", "diagnostics.copy", "ui.commands", "ui.result"} {
		if CommandVisible(id, false, false) {
			t.Fatal(id)
		}
	}
	if !CommandVisible("navigation.files.open", false, false) || !CommandVisible("diagnostics.copy", false, true) {
		t.Fatal("visible actions hidden")
	}
}
