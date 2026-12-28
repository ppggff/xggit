package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationNavigationAdmission(t *testing.T) {
	cases := []struct {
		name, id string
		args     tabExample
		allowed  bool
	}{
		{"new-todo", "todo.open", tabExample{Mode: "new"}, false},
		{"undo-close", "history.undo", tabExample{}, false},
		{"catalog-close", "catalog.close", tabExample{}, false},
		{"workspace", "workspace.open", tabExample{}, false},
		{"clear-selection", "history.select", tabExample{Mode: "clear"}, false},
		{"other-file", "file.select", tabExample{Path: "README.md"}, false},
		{"same-file", "file.select", tabExample{Path: "other.txt"}, true},
		{"back", "navigation.back", tabExample{}, false},
		{"forward", "navigation.forward", tabExample{}, false},
		{"already-main", "history.main", tabExample{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
			if tc.id == "history.undo" || tc.id == "catalog.close" {
				ensureUndoStorage(t, a)
			}
			if tc.id == "history.undo" {
				other := newPage(p.repo, "background", "todo")
				a.current().pages.Append(other)
				readRun(t, a, wait, "page.close", cmdexec.Address{Page: other.ID()})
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
					s.navigation = trailFixture([]visit{currentVisit(other), currentVisit(p)}, 1)
				} else {
					s.navigation = trailFixture([]visit{currentVisit(p), currentVisit(other)}, 0)
				}
			}
			before := a.collaboration.store.Snapshot().Revision
			cancelled := false
			a.current().undoRun.cancel = func() { cancelled = true }
			args := tc.args
			switch tc.id {
			case "catalog.close":
				args.Repository = a.repositoryCommandKey(a.current())
			case "navigation.back", "navigation.forward", "history.main", "history.undo":
			default:
				args.Page = p.ID()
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
				if a.current().current() != p || p.CurrentPath() != "other.txt" || a.collaboration.store.Snapshot().Revision != before {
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
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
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
			draftID := p.ID() + "/" + p.notes.Editing()
			var result cmdexec.Result
			hook = func() {
				args := tabExample{Page: p.ID()}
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
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	todo := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	tt.Compose("候选", 2)
	result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(cmdexec.Address{Page: todo.ID()}))))
	if result.Error == nil || result.Error.Code != "input_in_progress" || a.current().current() != p {
		t.Fatal("background origin bypassed foreground guard", result.Error)
	}
	// New background Todo does not activate and must not be blocked.
	result = a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(actionExample{Page: todo.ID(), Mode: "new"}))))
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
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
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
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	tt.Frame()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	tt.Frame()
	if p.notes.Editing() != "todo:"+first {
		t.Fatal("opening without a target lost the editor")
	}
	if err := tt.Click("Todo 正文"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("候选", 2)
	result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(actionExample{Page: p.ID(), Target: first}))))
	if result.Error == nil || result.Error.Code != "input_in_progress" || p.notes.Editing() != "todo:"+first {
		t.Fatal("targeted open dismissed an active composition", result.Error)
	}
	tt.Type("Confirmed first edit")
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	tt.Frame()
	readRun(t, a, wait, "todo.open", actionExample{Target: second})
	tt.Frame()
	if a.current().current() != p || p.notes.List().Selected != second || p.notes.Editing() != "" || !tt.HasText("Second task body") {
		t.Fatalf("targeted open did not show the second task in reading mode: %+v", p.notes.Panel())
	}
	state := a.collaboration.store.Snapshot()
	if state.Drafts[p.ID()+"/todo:"+first].Body != "Confirmed first edit" || state.Todos[first].Body != "First task body" {
		t.Fatal("switching targets lost or published the first draft")
	}
}

func TestCollaborationInvalidTodoTargetDoesNotSaveInput(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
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
		result := a.ExecuteUICommand(a.pageCommandRequest("todo.open", string(cmdexec.EncodeArgs(actionExample{Page: p.ID(), Target: "missing"}))))
		after, _, _, _ := a.collaboration.store.Summary()
		if result.Error == nil || before != after || a.current().current() != p {
			t.Fatal("invalid target saved or navigated", result.Error)
		}
	}
	tt.Type(" local")
}
