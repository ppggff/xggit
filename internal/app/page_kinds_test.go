package app

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"xggit/internal/pagekind"
)

// Each row lists what a kind of page can do. A missing ability means that the
// callers must do nothing for it.
func TestPageBehaviorTable(t *testing.T) {
	fields := reflect.TypeFor[pageBehavior]()
	for kind, want := range map[pagekind.Kind]string{
		pagekind.History:  "ready=historyReady settled=historySettled details=commitHasDetails target=queryTarget top=historyTop view=detailView refresh=refreshHistoryPage restore=restoreHistoryPage",
		pagekind.File:     "ready=historyReady settled=historySettled details=commitHasDetails locator=fileLocator top=historyTop view=detailView refresh=refreshHistoryPage restore=restoreHistoryPage",
		pagekind.Revision: "ready=historyReady settled=historySettled details=commitHasDetails target=queryTarget revive=reviveRevision reopen=reopenRevision top=historyTop view=detailView refresh=refreshHistoryPage restore=restoreHistoryPage",
		pagekind.Working:  "settled=detailSettled details=hasFileRoots target=workingTarget top=filesTop view=detailView refresh=refreshDetailPage restore=restoreDetailPage",
		pagekind.Compare:  "settled=detailSettled details=comparisonHasDetails target=comparisonTarget revive=reviveComparison reopen=reopenComparison top=filesTop view=detailView refresh=refreshDetailPage restore=restoreDetailPage",
		pagekind.Stash:    "settled=detailSettled details=hasFileRoots target=stashTarget view=detailView refresh=refreshDetailPage restore=restoreDetailPage",
		pagekind.Artifact: "settled=hasSource target=artifactTarget view=artifactPageView refresh=refreshArtifactPage restore=restoreArtifactPage",
		pagekind.Search:   "ready=searchReady settled=primaryCompleted details=hasMatches target=searchTarget revive=reviveSearch reopen=reopenSearch top=searchTop view=matchesView refresh=refreshSearchPage restore=restoreSearchPage",
		pagekind.Blame:    "ready=blameShown settled=blameShown locator=blameLocator top=blameTop view=blameView refresh=refreshBlamePage restore=restoreDetailPage",
		pagekind.Tag:      "ready=tagShown settled=hasTag target=tagTarget revive=reviveTag reopen=reopenTag top=tagTop view=tagView refresh=refreshTagPage restore=restoreTagPage",
		pagekind.Todo:     "settled=TodoSettled details=todoHasDetails top=todoTop view=todoPageView refresh=refreshTodoPage restore=restoreTodoPage",
		pagekind.Commit:   "settled=detailSettled view=detailView refresh=refreshDetailPage restore=restoreDetailPage",
		"later":           "settled=detailSettled view=detailView refresh=refreshDetailPage restore=restoreDetailPage",
	} {
		v, has := reflect.ValueOf(behaviorOf(kind)), []string{}
		for i := range fields.NumField() {
			if f := v.Field(i); !f.IsNil() {
				// Generic functions use the runtime suffix "[...]". The last dot
				// in that suffix is not a package or method separator.
				name := strings.TrimSuffix(runtime.FuncForPC(f.Pointer()).Name(), "[...]")
				has = append(has, fields.Field(i).Name+"="+name[strings.LastIndex(name, ".")+1:])
			}
		}
		if got := strings.Join(has, " "); got != want {
			t.Errorf("%q\n got %s\nwant %s", kind, got, want)
		}
		if b := behaviorOf(kind); (b.revive == nil) != (b.reopen == nil) || (b.locator != nil) != kind.Traits().ByPath || b.locator != nil && b.target != nil {
			t.Errorf("%q can be described but not found again, or the reverse", kind)
		}
	}
}

func TestPagesWithoutAnAbilityStayIdle(t *testing.T) {
	for _, kind := range []pagekind.Kind{pagekind.Stash, pagekind.Artifact, "later"} {
		p := newPage(nil, "", kind)
		if primaryPageReady(p) || p.pageListTopDisabled() != "当前页面没有可滚动的列表" {
			t.Errorf("%q", kind)
		}
		if _, _, move, err := p.pageListTopPlan(); err == nil || move != nil {
			t.Errorf("%q scrolls a list it does not have", kind)
		}
	}
	if detailsPanelAvailable(newPage(nil, "", pagekind.Blame)) || pageIdentityFor(newPage(nil, "", pagekind.Todo)) != (pageIdentity{}) {
		t.Error("a page claims an ability it does not have")
	}
	if got := recentTypedRebuildReason(navVisit{PageKind: pagekind.Stash, PageTarget: &navPageTarget{}}); got != "此类最近页面暂不支持重建" {
		t.Error(got)
	}
}

func TestPaneSplitKeepsItsOwnBounds(t *testing.T) {
	for _, tc := range []struct {
		kind        pagekind.Kind
		saved, want float32
	}{
		{pagekind.Search, 9, 0}, {pagekind.Search, 10, 10}, {pagekind.Search, 90, 90}, {pagekind.Search, 91, 0},
		{pagekind.Todo, 79, 0}, {pagekind.Todo, 80, 80}, {pagekind.Todo, 4000, 4000}, {pagekind.Todo, 4001, 0},
		{pagekind.History, 50, 0}, {pagekind.Blame, 50, 0}, {"later", 50, 0},
	} {
		if got := tabRules().Normalize(tc.kind, tabLayout{PaneSplit: tc.saved}, 1, 1).PaneSplit; got != tc.want {
			t.Errorf("%q %v: %v, want %v", tc.kind, tc.saved, got, tc.want)
		}
	}
}
