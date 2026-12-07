package app

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/settingsview"
)

func TestManagementSectionsKeepIndependentDrafts(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	auxiliaryRun(t, a, "settings.open", uiCommandArgs{})
	a.editSetting("font", "unsaved setting", "test")
	original := cloneReadingPrefs(a.settingsDraft)
	tt := ui.NewTester(a.managementView, 1000, 700)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err, tt.Texts())
		}
		tt.Frame()
	}
	for _, category := range settingsview.Categories() {
		click(category.Label)
		count := 0
		for _, label := range tt.Texts() {
			if label == category.Label {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("settings category %q appears %d times", category.Label, count)
		}
	}
	click("阅读与 Diff")
	if a.settingsCategory != "reading" {
		t.Fatal("horizontal settings tab did not use category command")
	}
	click("仓库管理")
	if a.managementDestination() != "catalog" || !a.settings || !a.catalog.panel.Open {
		t.Fatal("catalog did not become the visible section", a.managementError)
	}
	auxiliaryRun(t, a, "catalog.filter", uiCommandArgs{Query: uiText("pending catalog query")})
	click("草稿")
	if a.managementDestination() != "drafts" {
		t.Fatal(a.managementError)
	}
	click("AI 授权")
	if a.managementDestination() != "grants" || !tt.HasText("暂无客户端") {
		t.Fatal("grant section did not show the current repository state", a.managementError)
	}
	click("设置")
	if a.managementDestination() != "settings" || a.settingsCategory != "reading" ||
		!reflect.DeepEqual(original, a.settingsDraft) || a.catalog.panel.Query != "pending catalog query" {
		t.Fatal("section changes lost an owned draft")
	}
	click("关闭")
	if a.managementDestination() != "" || a.settings || a.catalog.panel.Open {
		t.Fatal("closing left a hidden panel open", a.managementError)
	}
}

func TestManagementRestoresClosedPageAndOriginalEditorRefills(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", uiCommandArgs{})
	origin := s.current()
	collabRun(t, a, origin, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	m := a.collaborationModel(s, origin, false, nil)
	r := m.Draft
	r.Title, r.Body = "QA draft", "keep exact body"
	collabRun(t, a, origin, "collaboration.draft", r)
	collabRun(t, a, origin, "collaboration.view", collaboration.Request{Kind: "edit"})
	collabRun(t, a, origin, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	m = a.collaborationModel(s, origin, false, nil)
	if m.Draft.Body != r.Body || m.Draft.Title != r.Title {
		t.Fatal("original editor did not refill")
	}
	readRun(t, a, wait, "page.close", uiCommandArgs{Page: origin.id})
	if s.current() != p || s.pages.Len() != 1 {
		t.Fatal("fixture did not close origin")
	}
	auxiliaryRun(t, a, "settings.open", uiCommandArgs{Target: "drafts"})
	tt := ui.NewTester(a.managementView, 940, 650)
	if !tt.HasText("页面已关闭") {
		t.Fatal("missing closed-page indicator", tt.Texts())
	}
	if err := tt.Click("恢复草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	q := s.current()
	m = a.collaborationModel(s, q, false, nil)
	saved := a.collaboration.store.Snapshot()
	if q == p || q == origin || q.kind != "todo" || a.managementDestination() != "" ||
		m.Draft.Title != r.Title || m.Draft.Body != r.Body || len(saved.Drafts) != 1 || len(saved.Todos) != 0 {
		t.Fatal("closed-page recovery lost the draft or published data", a.managementError, m.Publish)
	}
}

func TestTodoLegacyManagementPanelsStayClosedAfterRestore(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", uiCommandArgs{})
	s := a.current()
	p := s.current()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	draft := a.collaborationModel(s, p, false, nil).Draft
	draft.Title, draft.Body = "Saved Todo draft", "Keep the original text"
	collabRun(t, a, p, "collaboration.draft", draft)
	before := a.collaboration.store.Snapshot()
	tt := ui.NewTester(func(c *ui.Context) { a.collaborationView(c, s, p, false) }, 940, 650)
	for _, target := range []string{"drafts", "grants", "todo:missing"} {
		saved := capturePage(p)
		saved.Collaboration.Editing = target
		applyPageInputs(p, saved)
		if target == "todo:missing" && p.collaboration.Editing != target {
			t.Fatal("expected the projection to handle an unavailable editor")
		}
		tt.Frame()
		m := a.collaborationModel(s, p, false, nil)
		if m.Editing != "" || m.Publish != "" || tt.HasText("已保存草稿（包含已关闭页面）") ||
			tt.HasText("AI 访问仅限本仓库 Todo 与评论；默认关闭。") {
			t.Fatal("Todo exposed a legacy management panel", target, tt.Texts())
		}
	}
	for _, target := range []string{"drafts", "grants"} {
		r := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.id, Kind: "edit", Target: target})
		if r.Error == nil {
			t.Fatal("retired management target was accepted", target)
		}
	}
	if !reflect.DeepEqual(a.collaboration.store.Snapshot(), before) {
		t.Fatal("retiring the panels changed the collaboration store")
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	if m := a.collaborationModel(s, p, false, nil); m.Draft.Body != draft.Body {
		t.Fatal("the saved draft did not refill", m.Draft)
	}
}
