package workspace

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestLocateAndRecheckLiveTabs(t *testing.T) {
	repos := workspacenav.Of("a", "b")
	pages := workspacenav.Of(1, 2, 3, 4)
	matches := func(r, key string) bool { return key == r || key == "both" }
	if _, err := Repository(repos, "both", true, matches); err == nil || err.Error() != "仓库目标不唯一，请指定页面" {
		t.Fatal(err)
	}
	locate := func(v Change, closing bool) (string, int, error) {
		return Locate(v, closing, repos, matches, func(r string) int { return 1 },
			func(args cmdexec.Address, accept func(int) bool) (string, int, error) {
				if args.Page != "two" || accept(0) || !accept(2) {
					return "", 0, errors.New("bad page")
				}
				return "b", 2, nil
			})
	}
	activate := Change{Action: ActivateRepository}
	if r, p, err := locate(activate, false); err != nil || r != "a" || p != 1 {
		t.Fatal(r, p, err)
	}
	if _, _, err := locate(activate, true); err == nil {
		t.Fatal("closing")
	}
	activate.Repository = "both"
	if _, _, err := locate(activate, false); err == nil || err.Error() != "仓库目标不唯一，请指定来源" {
		t.Fatal(err)
	}
	activate.Repository = "missing"
	if _, _, err := locate(activate, false); err == nil {
		t.Fatal("missing repo")
	}
	close := Change{Action: ClosePage, Page: "two", Mode: "others"}
	if r, p, err := locate(close, false); err != nil || r != "b" || p != 2 {
		t.Fatal(r, p, err)
	}
	targets, err := ClosingRange(close, pages, 2, false, false, false)
	if err != nil || !slices.Equal(targets, []int{3, 4}) {
		t.Fatal(targets, err)
	}
	if _, err := ClosingRange(close, pages, 9, false, false, false); err == nil {
		t.Fatal("missing")
	}
	if _, err := ClosingRange(Change{Action: ClosePage}, pages, 1, false, false, false); err == nil {
		t.Fatal("main")
	}
	if _, err := ClosingRange(activate, pages, 1, false, true, false); err == nil {
		t.Fatal("window")
	}
	current := func(string) workspacenav.Tabs[int] { return pages }
	if Recheck(close, true, repos, "missing", nil, 2, targets) == nil || Recheck(close, true, repos, "a", current, 2, targets) != nil || Recheck(close, true, repos, "a", current, 2, targets[:1]) == nil || Recheck(activate, true, repos, "a", current, 2, nil) == nil || Recheck(close, false, repos, "a", current, 2, targets) == nil {
		t.Fatal("guard")
	}
}
func TestClosingPublishesForwardAndStagesReverse(t *testing.T) {
	tabs := workspacenav.Of("main", "a", "b", "c")
	targets := []string{"a", "b", "c"}
	captured := ForUndo(tabs, append([]string{"main"}, targets...), func(p string) string {
		if p == "b" {
			return strings.Repeat("!", 257<<10)
		}
		return p
	}, func(p string, s *string, i int) string { return *s + strconv.Itoa(i) })
	if !slices.Equal(captured, []string{"c3", "a1"}) {
		t.Fatal(captured)
	}
	before := cmdkernel.Target{DestinationPageID: "original", Facts: cmdkernel.Facts{feature.WorkspaceFact.Of(&feature.WorkspaceSummary{ActivePage: "main"})}}
	effects := Effects(Change{Action: ClosePage}, before, before, targets, func(p string) (string, *feature.WorkspaceSummary, *feature.WorkspaceSummary) {
		return p, &feature.WorkspaceSummary{ActivePage: p, PageOpen: true}, &feature.WorkspaceSummary{ActivePage: "next"}
	})
	if len(effects) != 3 || feature.WorkspaceFact.In(before).ActivePage != "main" || before.DestinationPageID != "original" {
		t.Fatal(effects, before)
	}
	for i, f := range effects {
		if f.Kind != "page.closed" || f.Before.DestinationPageID != targets[i] || f.After.DestinationPageID != targets[i] || !feature.WorkspaceFact.In(f.Before).PageOpen || feature.WorkspaceFact.In(f.After).PageOpen {
			t.Fatal(i, f)
		}
	}
	if effects := Effects[string](Change{Action: ActivatePage}, before, before, nil, nil); len(effects) != 1 || effects[0].Kind != "page.activated" {
		t.Fatal(effects)
	}
	for _, v := range []struct {
		action                   Action
		parked, offline, history bool
		want                     Continuation
	}{
		{CloseRepository, true, true, true, SaveSessions}, {ClosePage, true, false, false, NoFollowup},
		{ActivateRepository, true, false, false, RestoreReading}, {ActivateRepository, false, false, false, NoFollowup},
		{ActivatePage, true, true, false, RememberPage}, {ActivatePage, true, false, true, RestoreReading},
		{ActivatePage, false, true, true, RememberHistory},
	} {
		if got := (Change{Action: v.action}).Followup(v.parked, v.offline, v.history); got != v.want {
			t.Fatal(v, got)
		}
	}
}
func TestInverseAndReceiptUseTheSameOrder(t *testing.T) {
	original := workspacenav.Of("main", "other")
	next := Inverse(original, false, "new", 99)
	if next.Current() != "new" || original.Contains("new") || !slices.Equal(Inverse(next, true, "new", 0).Snapshot(), original.Snapshot()) {
		t.Fatal(next, original)
	}
	describe := func(repos workspacenav.Tabs[int]) *feature.WorkspaceSummary {
		return Describe(repos, 2, next, 2, "new", func(int) workspacenav.Tabs[string] { return original }, func(i int) (string, string) { return strconv.Itoa(i), "src" }, func(s string) string { return s })
	}
	if got := describe(workspacenav.Of(2, 1)); !got.RepositoryOpen || !got.PageOpen || got.ActiveRepository != "2" || got.ActivePage != "new" || got.ActiveSourceID != "src" {
		t.Fatal(got)
	}
	if got := describe(workspacenav.Of(1)); got.RepositoryOpen || got.PageOpen || got.ActivePage != "main" {
		t.Fatal(got)
	}
	if got := describe(workspacenav.Of[int]()); *got != (feature.WorkspaceSummary{}) {
		t.Fatal(got)
	}
	id := func(s *string) string { return *s }
	page := "a"
	if !ValidClosed("a", &page, 1, true, id) || ValidClosed("a", nil, 1, true, id) || ValidClosed("b", &page, 1, true, id) {
		t.Fatal("identity")
	}
	if p, err := Reopening[string](true, nil, nil); p != nil || err != nil {
		t.Fatal(p, err)
	}
	if p, err := Reopening(false, &page, func(string) (string, error) { return "", errors.New("failed") }); err == nil || p != nil {
		t.Fatal(p, err)
	}
	if p, err := Reopening(false, &page, func(s string) (string, error) { return s, nil }); err != nil || p == &page || *p != page {
		t.Fatal(p, err)
	}
	owner := gitread.Placeholder("other")
	owner.Common = "common"
	if p := PageRepository("path", owner); p == owner || p.Common != "common" || p.Location() != "path" {
		t.Fatal(p)
	}
}

func TestByIDChecksUniquenessBeforeSourceAndSuitability(t *testing.T) {
	tabs := workspacenav.Of(1, 2)
	byID := func(args cmdexec.Address, duplicate, allowed, matches bool) (int, string, error) {
		return ByID(args, tabs, func(i int) workspacenav.Tabs[string] {
			if i == 1 || duplicate {
				return workspacenav.Of("", "page")
			}
			return workspacenav.Of("other")
		}, func(p string) string { return p }, func(string) bool { return allowed }, func(int, string, string) bool { return matches })
	}
	for _, v := range []struct {
		id, repo          string
		dup, allow, match bool
		message           string
	}{
		{"", "", false, true, true, "请明确指定页面 ID"},
		{"page", "src", true, false, false, "页面目标不唯一"},
		{"none", "", false, true, true, "目标页面已关闭或不支持此阅读操作"},
		{"page", "", false, false, true, "目标页面已关闭或不支持此阅读操作"},
		{"page", "src", false, true, false, "页面与指定仓库来源不匹配"},
		{"page", "", false, true, false, ""},
		{"page", "src", false, true, true, ""},
	} {
		r, p, err := byID(cmdexec.Address{Page: v.id, Repository: v.repo}, v.dup, v.allow, v.match)
		if v.message != "" {
			if err == nil || err.Error() != v.message || r != 0 || p != "" {
				t.Fatal(v, r, p, err)
			}
		} else if r != 1 || p != "page" || err != nil {
			t.Fatal(v, r, p, err)
		}
	}
}

func TestWorkspaceHandoffSelectsOnlyAffectedResources(t *testing.T) {
	for _, tc := range []struct {
		action Action
		want   Handoff
	}{
		{ActivateRepository, Handoff{CancelActive: true}}, {ActivatePage, Handoff{CancelActive: true, StopPage: true}},
		{ClosePage, Handoff{CloseTabs: true, SaveClosed: true}}, {CloseRepository, Handoff{RetireRepository: true}},
		{"", Handoff{}},
	} {
		got, err := (Change{Action: tc.action}).Handoff(false, func() bool {
			if tc.action != ClosePage {
				t.Fatal("unrelated undo projection")
			}
			return false
		})
		if err != nil || got != tc.want {
			t.Error(tc, got, err)
		}
	}
	v := Change{Action: ClosePage}
	if _, err := v.Handoff(false, func() bool { return true }); err == nil || err.Error() != "缺少原关闭页面撤销发布合同" {
		t.Fatal(err)
	}
	if h, err := v.Handoff(true, nil); err != nil || h != (Handoff{CloseTabs: true}) {
		t.Fatal(h, err)
	}
}
