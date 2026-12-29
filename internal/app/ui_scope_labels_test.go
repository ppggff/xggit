package app

import (
	"reflect"
	"testing"
	"xggit/internal/feature/history"
)

func TestScopeLabelsKeepNativeFilterValueAndIndependentDraft(t *testing.T) {
	a, s, p, tt := keyboardFixture(t)
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/main": true})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted search"))
	scope := history.SummarizeScope(s.current().timeline.Included(), s.current().timeline.Hidden())
	draft := captureInputs(p)
	settleKeyboard(tt)
	if err := tt.Click("侧边栏过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("topic")
	settleKeyboard(tt)
	if s.current().sidebar.Filter() != "topic" {
		t.Fatalf("label entered input: %q", s.current().sidebar.Filter())
	}
	if !reflect.DeepEqual(scope, history.SummarizeScope(s.current().timeline.Included(), s.current().timeline.Hidden())) || !reflect.DeepEqual(draft, captureInputs(p)) {
		t.Fatal("name filter changed history scope or draft")
	}
	if err := tt.Click("侧栏选项"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("侧栏显示", "仅引用"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !reflect.DeepEqual(scope, history.SummarizeScope(s.current().timeline.Included(), s.current().timeline.Hidden())) || !reflect.DeepEqual(draft, captureInputs(p)) {
		t.Fatal("sidebar mode changed history scope or draft")
	}
	if a.UIState().Repositories[0].SidebarFilter != "topic" {
		t.Fatal("query lost raw filter")
	}
}
