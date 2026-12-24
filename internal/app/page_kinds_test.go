package app

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/pagekind"
)

// Each row lists what a kind of page can do. A missing ability means that the
// callers must do nothing for it.
func TestPageBehaviorTable(t *testing.T) {
	fields := reflect.TypeFor[pageBehavior]()
	for kind, want := range map[pagekind.Kind]string{
		pagekind.History:  "ready settled details target top view refresh restore",
		pagekind.File:     "ready settled details locator top view refresh restore",
		pagekind.Revision: "ready settled details target revive reopen top view refresh restore",
		pagekind.Working:  "settled details target top view refresh restore",
		pagekind.Compare:  "settled details target revive reopen top view refresh restore",
		pagekind.Stash:    "settled details target view refresh restore",
		pagekind.Artifact: "settled target view refresh restore",
		pagekind.Search:   "ready settled details target revive reopen top view refresh restore",
		pagekind.Blame:    "ready settled locator top view refresh restore",
		pagekind.Tag:      "ready settled target revive reopen top view refresh restore",
		pagekind.Todo:     "settled details top view refresh restore",
		pagekind.Commit:   "settled view refresh restore",
		"later":           "settled view refresh restore",
	} {
		v, has := reflect.ValueOf(behaviorOf(kind)), []string{}
		for i := range fields.NumField() {
			if !v.Field(i).IsNil() {
				has = append(has, fields.Field(i).Name)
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
		if got := normalizeTabLayout(tc.kind, tabLayout{PaneSplit: tc.saved}, 1, 1).PaneSplit; got != tc.want {
			t.Errorf("%q %v: %v, want %v", tc.kind, tc.saved, got, tc.want)
		}
	}
}
