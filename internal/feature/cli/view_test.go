package cli

import (
	"slices"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/workspacesnapshot"
)

func TestViewVersionIncludesListIdentityAndRetainsWireOrder(t *testing.T) {
	slot := cmdexec.Slot{Busy: true, Seq: 5}
	v := ViewVersion{Scene: "s", Document: "d", Preview: 1, Side: "old", Commit: "c", Selection: 3, Row: 4,
		File: VersionOf(slot.LoadStatus()), Detail: JobVersion{6, false}, History: JobVersion{7, true}, Pending: true, Generation: 8,
		Options: filelist.Options{}.WithFilter("f"), Todo: "todo", Steering: 9, DetailsHidden: true, Modal: true}
	rows := ComparisonRows("row", workspacesnapshot.AppListFind{Query: "q"}, true)
	if rows != cmdkernel.Key([]any{"row", workspacesnapshot.AppListFind{Query: "q"}, true}) {
		t.Fatal("row key")
	}
	token := v.Token(rows)
	if token != cmdkernel.Key([]any{"s", "d", 1, "old", "c", 3, rows, 4, 5, true, 6, false, 7, true, true, 8, v.Options, "todo", 9, true, false, true}) {
		t.Fatal("ordered identity changed")
	}
	if token == v.Token("other rows") {
		t.Fatal("row change")
	}
	for _, change := range []func(*ViewVersion){
		func(v *ViewVersion) { v.Side = "new" },
		func(v *ViewVersion) { v.Generation++ },
		func(v *ViewVersion) {
			v.Options = filelist.Restore("f", workspacesnapshot.AppFilesLayout{}, workspacesnapshot.AppFilesOrder{FileSort: filelist.SortNameDescending})
		},
	} {
		next := v
		change(&next)
		if token == next.Token(rows) || token != v.Token(rows) {
			t.Fatal("stale token", next)
		}
	}
}

func TestResolvePageDoesNotReadUnapprovedRepositories(t *testing.T) {
	pages := [][]string{{"hidden"}, {"current", "other"}}
	dir := PageDirectory{Repositories: 2, Selected: 0, Allowed: func(i int) bool { return i == 1 },
		Current: func(i int) int { return 0 },
		Count: func(i int) int {
			if i == 0 {
				t.Fatal("read inaccessible pages")
			}
			return len(pages[i])
		},
		ID: func(i, j int) string { return pages[i][j] },
	}
	check := func(id string, wantS, wantPage int, status string) {
		t.Helper()
		if s, p, got := dir.ResolvePage(id); s != wantS || p != wantPage || got != status {
			t.Fatal(id, s, p, got)
		}
	}
	check("", -1, -1, "inaccessible")
	check("hidden", -1, -1, "inaccessible")
	check("other", 1, 1, "ready")
	dir.Selected = 1
	check("", 1, 0, "ready")
	dir.Repositories = 0
	check("", -1, -1, "unavailable")
}

func TestDisplayedFileMayLagSelectionAndGrantedTargets(t *testing.T) {
	v := NewView[int](automation.Request{Instance: "i", Run: "run"}, "ready")
	v.View, v.Repository = "token", "r"
	active := ViewReading{Pending: true, Source: true, Commit: "new"}
	high := func() string { return "new.go" }
	v.ProjectReading(active, nil, high)
	if v.Displayed != nil || v.Selected.Path != "new.go" || v.Selection == nil {
		t.Fatal(v)
	}
	active.Loading = true
	v.ProjectReading(active, func() ViewTarget { return ViewTarget{Kind: "file", Path: "old.go"} }, high)
	if v.Displayed.Path != "old.go" || v.Selected.Path != "new.go" {
		t.Fatal(v)
	}
	v.ProjectDiscussion("thread:a", func(repo, kind, id string) uint64 {
		if repo != "r" || kind != "thread" || id != "a" {
			t.Fatal(repo, kind, id)
		}
		return 3
	})
	if v.Selected.Ref != "xggit:i:r:thread:3" || v.Displayed != v.Selected {
		t.Fatal(v)
	}
	v.ProjectSelection([]string{"targets"}, true, false, func() []ViewTarget { return []ViewTarget{{Kind: "line"}} }, func() []ViewTarget { return []ViewTarget{{Kind: "file-body"}} })
	if len(v.Selection) != 1 || len(v.Targets) != 2 || v.Targets[1].Kind != "line" {
		t.Fatal(v)
	}
	busy := cmdexec.LoadStatus{Busy: true}
	idle := cmdexec.LoadStatus{}
	v.ProjectStatus(false, false, busy, idle, idle, nil, func() bool { return false })
	if v.Readiness != "loading" {
		t.Fatal(v)
	}
	v.ProjectSelection([]string{"targets"}, true, false, nil, nil)
	v.ProjectPanels([]string{"panels"}, false, false, true, true)
	if !v.Panels["todo"] || v.Panels["fileList"] || !v.Panels["discussion"] {
		t.Fatal(v)
	}
	v.ProjectFocus([]string{"focus"}, func() string { return Focus(true, nil) })
	if v.Focus != "panel" || Focus(false, func() (string, bool) { return "source", true }) != "source" || Focus(false, func() (string, bool) { return "hidden", false }) != "" {
		t.Fatal(v)
	}
}

func TestViewGrantKeepsSearchSummarySeparateFromFind(t *testing.T) {
	v := View[int]{View: "frame"}
	access := ViewAccess{Include: []string{"actions", "find", "search"}, Local: true, History: true, Registered: true, ContentRead: true, Scope: Scope{write: true}}
	available := func() string { return "available" }
	v.ProjectActions(access, available, available, available, func() bool { return true })
	if v.Actions["ui.background"] != "view_not_ready" || v.Actions["ui.filter"] != "available" {
		t.Fatal(v)
	}
	n := 0
	observe := func() FindView[int] { n++; return FindView[int]{Index: n} }
	v.ProjectSearch(access, observe, func(find FindView[int]) Data { return Data{"index": find.Index} })
	if n != 1 || v.Find.Index != 1 || v.Search["index"] != 1 {
		t.Fatal(n, v)
	}
	access.Local = false
	v.Search = nil
	v.ProjectSearch(access, observe, nil)
	if n != 2 || v.Find.Index != 2 || v.Search != nil {
		t.Fatal(n, v)
	}
	v.View = ""
	v.ProjectActions(access, nil, nil, nil, nil)
	v.ProjectJobs(nil, true, true, nil, nil, nil)
	window := func() *int { return new(int) }
	jobs := func() PublicJobs {
		return PublicJobs{Metadata: Job{Name: "meta", Loading: true}, History: Job{Name: "history", Loading: true}, File: Job{Name: "file"}}
	}
	v.ProjectJobs([]string{"jobs"}, true, true, window, nil, jobs)
	if v.HistoryWindow == nil || v.HistoryResult != "" || !slices.Equal(v.Jobs, []string{"history", "meta"}) {
		t.Fatal(v)
	}
	v = View[int]{}
	v.ProjectJobs([]string{"jobs"}, false, true, nil, func() (*int, string) { return window(), "result" }, jobs)
	if v.HistoryWindow == nil || v.HistoryResult != "result" {
		t.Fatal(v)
	}
}

func TestContextDoesNotFallThroughDuplicateRepositoryIdentity(t *testing.T) {
	d := PageDirectory{Repositories: 3, Allowed: func(i int) bool { return i != 0 }, Count: func(i int) int {
		if i != 1 {
			t.Fatal("inspected unrelated repository", i)
		}
		return 2
	}, ID: func(i, j int) string { return []string{"a", "b"}[j] }}
	if i, j := d.ContextPage("b"); i != 1 || j != 1 {
		t.Fatal(i, j)
	}
	if i, j := d.ContextPage("missing"); i != -1 || j != -1 {
		t.Fatal(i, j)
	}
	d.Allowed = func(i int) bool { return false }
	if i, j := d.ContextPage("a"); i != -1 || j != -1 {
		t.Fatal(i, j)
	}
}
