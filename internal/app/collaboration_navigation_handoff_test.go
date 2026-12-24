package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestCollaborationNavigationAdmission(t *testing.T) {
	cases := []struct {
		name, id string
		args     cmdexec.Args
		allowed  bool
	}{
		{"new-todo", "todo.open", cmdexec.Args{Mode: "new"}, false},
		{"undo-close", "history.undo", cmdexec.Args{}, false},
		{"catalog-close", "catalog.close", cmdexec.Args{}, false},
		{"workspace", "workspace.open", cmdexec.Args{}, false},
		{"clear-selection", "history.select", cmdexec.Args{Mode: "clear"}, false},
		{"other-file", "file.select", cmdexec.Args{Path: "README.md"}, false},
		{"same-file", "file.select", cmdexec.Args{Path: "other.txt"}, true},
		{"back", "navigation.back", cmdexec.Args{}, false},
		{"forward", "navigation.forward", cmdexec.Args{}, false},
		{"already-main", "history.main", cmdexec.Args{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
			if tc.id == "history.undo" || tc.id == "catalog.close" {
				ensureUndoStorage(t, a)
			}
			if tc.id == "history.undo" {
				other := newPage(p.repo, "background", "todo")
				a.current().pages.Append(other)
				readRun(t, a, wait, "page.close", cmdexec.Args{Page: other.id})
			}
			anchor, err := collaborationLineAnchor(p, "new", 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
			tt := ui.NewTester(a.view, 1200, 900)
			tt.Frame()
			tt.Frame()
			if err := tt.Click("讨论草稿"); err != nil {
				t.Fatal(err)
			}
			tt.Type("saved")
			tt.Compose("候选", 2)
			if tc.id == "navigation.back" || tc.id == "navigation.forward" {
				other := newPage(p.repo, "other-history", "history")
				s := a.current()
				s.pages.Append(other)
				if tc.id == "navigation.back" {
					s.navigation = navigation{visits: []visit{currentVisit(other), currentVisit(p)}, index: 1}
				} else {
					s.navigation = navigation{visits: []visit{currentVisit(p), currentVisit(other)}, index: 0}
				}
			}
			before := a.collaboration.store.Snapshot().Revision
			cancelled := false
			a.current().undo.cancel = func() { cancelled = true }
			args := tc.args
			switch tc.id {
			case "catalog.close":
				args.Repository = a.repositoryCommandKey(a.current())
			case "navigation.back", "navigation.forward", "history.main", "history.undo":
			default:
				args.Page = p.id
			}
			result := a.ExecuteUICommand(a.pageCommandRequest(tc.id, string(cmdexec.EncodeArgs(args))))
			if tc.allowed {
				if result.Error != nil {
					t.Fatal(result.Error)
				}
				wait(result)
			} else {
				if result.Status != "rejected" || result.Error == nil || result.Error.Code != "input_in_progress" || cancelled {
					t.Fatalf("navigation not blocked before steering: status=%s error=%+v cancelled=%v", result.Status, result.Error, cancelled)
				}
				if a.current().current() != p || p.currentPath != "other.txt" || a.collaboration.store.Snapshot().Revision != before {
					t.Fatal("rejected command changed state")
				}
			}
		})
	}
}

func TestCollaborationNavigationUnframedConfirmedText(t *testing.T) {
	for _, id := range []string{"todo.open", "file.select", "history.select"} {
		t.Run(id, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
			anchor, err := collaborationLineAnchor(p, "new", 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
			var hook func()
			tt := ui.NewTester(func(c *ui.Context) {
				if hook != nil {
					fn := hook
					hook = nil
					fn()
				}
				a.view(c)
			}, 1200, 900)
			tt.Frame()
			tt.Frame()
			if err := tt.Click("讨论草稿"); err != nil {
				t.Fatal(err)
			}
			tt.Type("saved")
			draftID := p.id + "/" + p.collaboration.Editing
			var result cmdexec.Result
			hook = func() {
				args := cmdexec.Args{Page: p.id}
				switch id {
				case "todo.open":
					args.Mode = "new"
				case "file.select":
					args.Path = "README.md"
				case "history.select":
					args.Mode = "clear"
				}
				result = a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
				if result.Error != nil {
					t.Fatal(result.Error)
				}
				if a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved latest" {
					t.Fatal("admitted before saving latest text")
				}
			}
			tt.Type(" latest")
			result = wait(result)
			if result.Error != nil {
				t.Fatal(result.Error)
			}
			if a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved latest" {
				t.Fatal("navigation lost saved draft")
			}
		})
	}
}

func TestCollaborationTodoReuseGuardsActualForeground(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{Mode: "new"})
	todo := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: p.id})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.commit.OID})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	tt.Compose("候选", 2)
	result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Page: todo.id}))))
	if result.Error == nil || result.Error.Code != "input_in_progress" || a.current().current() != p {
		t.Fatal("background origin bypassed foreground guard", result.Error)
	}
	// New background Todo does not activate and must not be blocked.
	result = a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Page: todo.id, Mode: "new"}))))
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	wait(result)
	if a.current().current() != p {
		t.Fatal("background creation activated")
	}
}

func TestTodoOpenTargetSwitchesDetailAndRetainsDraft(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	p := a.current().current()
	for _, title := range []string{"First task", "Second task"} {
		collabRun(t, a, p, "todo.create", collaboration.Request{Title: title, Body: title + " body"})
	}
	ids := map[string]string{}
	for id, todo := range a.collaboration.store.Snapshot().Todos {
		ids[todo.Title] = id
	}
	first, second := ids["First task"], ids["Second task"]
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "select", Target: first})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:" + first})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("Todo 正文"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Pending first edit")
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: history.id})
	tt.Frame()
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	tt.Frame()
	if p.collaboration.Editing != "todo:"+first {
		t.Fatal("opening without a target lost the editor")
	}
	if err := tt.Click("Todo 正文"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("候选", 2)
	result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Target: first}))))
	if result.Error == nil || result.Error.Code != "input_in_progress" || p.collaboration.Editing != "todo:"+first {
		t.Fatal("targeted open dismissed an active composition", result.Error)
	}
	tt.Type("Confirmed first edit")
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: history.id})
	tt.Frame()
	readRun(t, a, wait, "todo.open", cmdexec.Args{Target: second})
	tt.Frame()
	if a.current().current() != p || p.todo.Selected != second || p.collaboration.Editing != "" || !tt.HasText("Second task body") {
		t.Fatalf("targeted open did not show the second task in reading mode: %+v", p.collaboration)
	}
	state := a.collaboration.store.Snapshot()
	if state.Drafts[p.id+"/todo:"+first].Body != "Confirmed first edit" || state.Todos[first].Body != "First task body" {
		t.Fatal("switching targets lost or published the first draft")
	}
}

func TestCollaborationInvalidTodoTargetDoesNotSaveInput(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.commit.OID})
	var hook func()
	tt := ui.NewTester(func(c *ui.Context) {
		if hook != nil {
			fn := hook
			hook = nil
			fn()
		}
		a.view(c)
	}, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	hook = func() {
		before, _, _, _ := a.collaboration.store.Summary()
		result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Target: "missing"}))))
		after, _, _, _ := a.collaboration.store.Summary()
		if result.Error == nil || before != after || a.current().current() != p {
			t.Fatal("invalid target saved or navigated", result.Error)
		}
	}
	tt.Type(" local")
}
