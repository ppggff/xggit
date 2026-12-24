package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestTodoReviewFiltersAndEnglishControls(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	branch := strings.Repeat("long-segment/", 16) + "branch-tail"
	creationGit(t, history.repo.Path, "branch", branch)
	readRun(t, a, wait, "repo.open", cmdexec.Args{Path: history.repo.Path})
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s, p := a.current(), a.current().current()
	set := func(kind, target, status string) {
		t.Helper()
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: kind, Target: target, Status: status})
	}
	set("tag", "composite", "")
	set("branch", "refs/heads/"+branch, "")
	set("filter", "", "done")

	saved := decodeAppSavedPage(encodeAppSavedPage(capturePage(p)))
	restored := newPage(p.repo, "restored", "todo")
	applyPageInputs(restored, saved)
	if view := restored.todoListValue(); view.Tag != "composite" || view.Branch != "refs/heads/"+branch || view.Filter != "done" {
		t.Fatalf("page filters did not survive serialization: %+v", view)
	}

	tt := ui.NewTester(func(c *ui.Context) { a.collaborationView(c, s, p, false) }, 300, 540)
	visible := func(label string) {
		t.Helper()
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.X < 0 || rect.X+rect.W > 300 {
			t.Fatalf("%q is missing or clipped: %+v", label, rect)
		}
	}
	visible("类型：组合 Todo ×")
	visible("状态：已完成 / 已解决 ×")
	visible("清除分支筛选：refs/heads/" + branch)

	tt.SetLocale("en")
	for _, label := range []string{"Search mode · Filter", "Search Todos and comments", "New Todo",
		"Manage Todos", "Todo list", "Select a Todo or comment", "Type: Composite Todo ×", "Expand comments", "Comments · Threads: 0",
		"Status: Completed / Resolved ×"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing English control %q", label)
		}
	}
	visible("Status: Completed / Resolved ×")
	if err := tt.Click("Status: Completed / Resolved ×"); err != nil {
		t.Fatal(err)
	}
	if view := p.todoListValue(); view.Filter != "" || view.Tag != "composite" || view.Branch != "refs/heads/"+branch {
		t.Fatal("clear status changed unrelated page filters")
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "collaboration.view" || r.Status != "completed" {
		t.Fatalf("clear did not complete its stable command: %+v", r)
	}
	set("tag", "todo", "")
	tt.Frame()
	visible("Type: All Todos ×")

	set("find-mode", "locate", "")
	tt.Frame()
	for _, label := range []string{"Search mode · Find", "Find in Todos and comments", "Previous Match", "Next Match"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing English locate control %q", label)
		}
	}
}
