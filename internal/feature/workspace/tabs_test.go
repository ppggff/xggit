package workspace

import (
	"slices"
	"strconv"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/workspacenav"
)

type tabHost struct {
	featuretest.Host
	index, count int
	changes      []Change
}

func (h *tabHost) PageRange() (int, int) { return h.index, h.count }
func (h *tabHost) Coordinate(v Change) (feature.Intent[Host], error) {
	h.changes = append(h.changes, v)
	return nil, nil
}

func TestWorkspaceCommandContractsAndTargets(t *testing.T) {
	f := Feature()
	h := &tabHost{index: 0, count: 3}
	if f.Name != "workspace" || len(f.Commands) != 4 || len(f.States) != 1 || f.States[0].ID != "workspace" || len(f.Rules) != 2 || IsCommand("other") {
		t.Fatal("incomplete workspace manifest")
	}
	for i, tc := range []struct {
		args, kind string
		needs      feature.Needs
		want       Change
	}{
		{`{"repository":"repo"}`, "repository.closed", feature.NeedsRepository, Change{Action: CloseRepository, Repository: "repo"}},
		{`{"repository":"repo"}`, "repository.activated", feature.NeedsNothing, Change{Action: ActivateRepository, Repository: "repo"}},
		{`{"page":"tab"}`, "page.activated", feature.NeedsNothing, Change{Action: ActivatePage, Page: "tab"}},
		{`{"page":"q","repository":"repo","mode":"others"}`, "page.closed", feature.NeedsPage, Change{Action: ClosePage, Repository: "repo", Page: "q", Mode: "others"}},
	} {
		c := f.Commands[i]
		d := c.Definition()
		if !IsCommand(d.ID) || d.ID != string(tc.want.Action) || d.Async || !d.Candidate || !d.PageForm || d.Admission != feature.AdmitResolved || d.State != feature.StateWorkspace || d.Result != feature.ResultRepository || d.Needs != tc.needs || d.FrontOnly != (tc.needs != feature.NeedsNothing) {
			t.Fatal(d)
		}
		if _, err := c.Prepare(h, []byte(tc.args)); err != nil || len(h.changes) != i+1 || h.changes[i] != tc.want {
			t.Fatal(i, err, h.changes)
		}
		if _, err := c.Prepare(h, []byte(`{"unknown":1}`)); err == nil || len(h.changes) != i+1 {
			t.Fatal("foreign field admitted")
		}
		before := cmdkernel.Target{DestinationPageID: "before"}
		after := cmdkernel.Target{DestinationPageID: "after"}
		e := tc.want.Effect(before, after)
		if e.Kind != tc.kind || e.Before.DestinationPageID != "before" || e.After.DestinationPageID != "after" || tc.want.RepositoryTarget() != (i < 2) || tc.want.Activates() != (i == 1 || i == 2) {
			t.Fatal(e)
		}
		if tc.want.NeedsWindow(true, true) || tc.want.NeedsWindow(false, false) || tc.want.NeedsWindow(false, true) != tc.want.Activates() {
			t.Fatal("window guard", tc)
		}
	}
	if !f.Rules[0].AllowUnavailable || !f.Rules[1].AllowUnavailable || f.Rules[0].Unavailable(h, feature.Question{}) != "" || f.Rules[1].Unavailable(h, feature.Question{}) != "主历史页面不能关闭" || f.Rules[1].Unavailable(h, feature.Question{Arguments: []byte(`{"mode":"right"}`)}) != "" {
		t.Fatal("close availability")
	}
	if f.Commands[3].Definition().Undo != UndoClosePage {
		t.Fatal("page inverse missing")
	}
}
func TestWorkspaceHandoffFollowsActualFocus(t *testing.T) {
	for _, repo := range []bool{false, true} {
		for _, page := range []bool{false, true} {
			for _, closeCurrent := range []bool{false, true} {
				for a, want := range map[Action]bool{ActivateRepository: !repo, ActivatePage: !repo || !page, ClosePage: repo && closeCurrent, CloseRepository: repo, Action("invalid"): false} {
					if (Change{Action: a}).Leaves(repo, page, closeCurrent) != want {
						t.Fatal(a, repo, page, closeCurrent)
					}
				}
			}
		}
	}
}
func TestWorkspaceClosingAndCandidateOrder(t *testing.T) {
	repositories := workspacenav.Of("a", "b", "c")
	pages := workspacenav.Restore([]string{"main", "1", "2", "3", "4"}, 3)
	for _, tc := range []struct {
		tab, mode string
		closing   []string
		active    string
	}{
		{"main", "", nil, "3"}, {"main", "others", []string{"1", "2", "3", "4"}, "main"},
		{"1", "left", nil, "3"}, {"4", "right", nil, "3"}, {"x", "others", nil, "3"},
		{"2", "", []string{"2"}, "3"}, {"3", "", []string{"3"}, "2"},
		{"2", "others", []string{"1", "3", "4"}, "2"}, {"2", "left", []string{"1"}, "3"},
		{"2", "right", []string{"3", "4"}, "2"}, {"4", "left", []string{"1", "2", "3"}, "4"},
		{"1", "bad", nil, "3"},
	} {
		closed := Closing(pages, tc.tab, tc.mode)
		if !slices.Equal(closed, tc.closing) || (CloseReason(pages.IndexOf(tc.tab), pages.Len(), tc.mode) == "") != (len(closed) > 0) {
			t.Fatal(tc, closed)
		}
		repos, next := Next(Change{Action: ClosePage}, repositories, pages, "a", tc.tab, closed)
		want := slices.DeleteFunc(pages.Snapshot(), func(p string) bool { return slices.Contains(tc.closing, p) })
		if next.Current() != tc.active || !slices.Equal(next.Snapshot(), want) || repos.Current() != "a" || pages.Current() != "3" || pages.Len() != 5 {
			t.Fatal(tc, next.Snapshot(), next.Current())
		}
	}
	if CloseReason(4, 3, "left") != "没有可关闭的页面" {
		t.Fatal("stale range admitted")
	}
	for _, action := range []Action{ActivateRepository, ActivatePage} {
		r, p := Next(Change{Action: action}, repositories, pages, "b", "2", nil)
		if r.Current() != "b" || (p.Current() == "2") != (action == ActivatePage) || repositories.Current() != "a" || pages.Current() != "3" {
			t.Fatal(action, r, p)
		}
	}
	r, _ := Next(Change{Action: CloseRepository}, repositories, pages, "a", "3", nil)
	if r.Current() != "b" || r.Len() != 2 || repositories.Len() != 3 {
		t.Fatal("repository selection")
	}
	if got := Remove(r, []string{"b", "c"}); got.Len() != 0 || r.Len() != 2 {
		t.Fatal("batch removal")
	}
	if got := Reopened(pages, "x", 99); got.Current() != "x" || got.Index() != 5 || pages.Len() != 5 {
		t.Fatal("late insertion")
	}
	if got := Reopened(pages, "x", 1); got.Current() != "x" || got.Index() != 1 || got.At(2) != "1" {
		t.Fatal("restored slot")
	}
}

func TestPrepareTabChecksIdentityBeforeHandingOffInput(t *testing.T) {
	repos := workspacenav.Of(7)
	tabs := workspacenav.Of(1, 2)
	opened := TabOpening{Create: true, Activate: true}
	revisit := TabOpening{Activate: true, Revisit: true, MatchesMain: true}
	for _, tc := range []struct {
		v                   TabOpening
		owner, origin, dest int
		want                string
	}{
		{opened, 0, 0, 3, "建页来源已变化"}, {opened, 7, 1, 0, "建页来源已变化"}, {opened, 2, 1, 3, "建页来源已变化"}, {opened, 7, 9, 3, "建页来源已变化"},
		{opened, 7, 1, 1, "新页面身份已被占用"}, {opened, 7, 1, 11, "新页面身份已被占用"}, {TabOpening{}, 7, 1, 3, "要复用的页面已关闭"},
		{revisit, 7, 1, 2, "回访的工作树主页已变化"}, {TabOpening{Revisit: true, Activate: true}, 7, 1, 1, "回访的工作树主页已变化"},
		{TabOpening{Revisit: true, MatchesMain: true}, 7, 1, 1, "回访的工作树主页已变化"},
		{TabOpening{Create: true, Activate: true, Revisit: true, MatchesMain: true}, 7, 1, 1, "回访的工作树主页已变化"},
	} {
		inherit, err := PrepareTab(tc.v, repos, tc.owner, tc.origin, tc.dest, func(int) workspacenav.Tabs[int] { return tabs }, func(i int) string { return strconv.Itoa(i % 10) }, nil, nil)
		if inherit || err == nil || err.Error() != tc.want {
			t.Error(tc, inherit, err)
		}
	}
	get := func(int) workspacenav.Tabs[int] { return tabs }
	if _, err := PrepareTab(revisit, repos, 7, 0, 1, get, nil, nil, nil); err != nil {
		t.Fatal("same tab", err)
	}
	if _, err := PrepareTab(revisit, repos, 7, 1, 9, get, nil, func(current int) bool { return current == 1 }, nil); err != nil {
		t.Fatal("parked main", err)
	}
	if _, err := PrepareTab(TabOpening{Activate: true}, repos, 7, 1, 2, get, nil, func(int) bool { return false }, nil); err == nil || err.Error() != "评论输入尚未交接" {
		t.Fatal(err)
	}
	for _, preset := range []bool{false, true} {
		handed := false
		inherit, err := PrepareTab(opened, repos, 7, 1, 3, get, strconv.Itoa, func(p int) bool { handed = p == 1; return true }, func(p int) bool {
			if !handed || p != 3 {
				t.Fatal("options before handoff")
			}
			return preset
		})
		if err != nil || inherit == preset || tabs.Len() != 2 || tabs.Current() != 1 {
			t.Fatal(inherit, err)
		}
	}
}
