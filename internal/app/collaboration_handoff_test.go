package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationTodoInlineCreateAndUpdateShowsSavedDetails(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	tt := ui.NewTester(a.view, 1200, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("新建 Todo")
	click("Todo 标题")
	tt.Type("Review inline layout")
	click("Todo 正文")
	tt.Type("Keep the description aligned")
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	tt.Frame()
	click("创建 Todo")
	state := a.collaboration.snapshot()
	todo := state.Todos[p.notes.List().Selected]
	if p.notes.Editing() != "" || len(state.Drafts) != 0 || todo.Title != "Review inline layout" ||
		todo.Body != "Keep the description aligned" || !tt.HasText(todo.Title) || !tt.HasText(todo.Body) {
		t.Fatalf("created Todo did not open its saved details: %+v", todo)
	}
	click("编辑 Todo")
	click("Todo 标题")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Review existing Todo in place")
	click("Todo 正文")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Edit this description in place")
	click("收起")
	state = a.collaboration.snapshot()
	if !tt.HasText(todo.Body) || len(state.Drafts) != 1 || state.Todos[todo.ID].Revision != todo.Revision {
		t.Fatal("collapsing did not retain the edit as a draft")
	}
	click("编辑 Todo")
	click("保存")
	state = a.collaboration.snapshot()
	updated := state.Todos[todo.ID]
	if p.notes.List().Selected != todo.ID || p.notes.Editing() != "" || len(state.Drafts) != 0 ||
		updated.Revision != todo.Revision+1 || updated.Status != todo.Status || updated.Title != "Review existing Todo in place" ||
		updated.Body != "Edit this description in place" || !tt.HasText(updated.Title) || !tt.HasText(updated.Body) {
		t.Fatalf("saving did not return to the updated details: %+v", updated)
	}
}

func TestCollaborationHandoffCompositionBlocksBeforeSteering(t *testing.T) {
	for _, kind := range []string{"todo", "commit", "line"} {
		t.Run(kind, func(t *testing.T) {
			a, h, wait := collaborationFixture(t)
			readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			other := a.current().current()
			p := h
			if kind == "todo" {
				p = other
				other = h
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
			} else {
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				target := "thread:commit:" + p.CommitID()
				if kind == "line" {
					readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
					anchor, err := collaborationLineAnchor(p, "new", 1, 1)
					if err != nil {
						t.Fatal(err)
					}
					target = anchorEditor(anchor)
				}
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: target})
			}
			tt := ui.NewTester(a.view, 1200, 900)
			tt.Frame()
			tt.Frame()
			bodyLabel := "讨论草稿"
			if kind == "todo" {
				bodyLabel = "Todo 正文"
			}
			if err := tt.Click(bodyLabel); err != nil {
				t.Fatal(err)
			}
			tt.Type("saved ")
			tt.Compose("候选", 2)
			cancelled := false
			a.current().undoRun.cancel = func() { cancelled = true }
			before := a.collaboration.store.Snapshot()
			roots := a.commands.Len()
			request := a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: other.ID()})))
			result := a.ExecuteUICommand(request)
			if result.Status != "rejected" || result.Error == nil || result.Error.Code != "input_in_progress" {
				t.Fatalf("not rejected %+v error=%+v", result, result.Error)
			}
			if a.current().current() != p || cancelled || a.commands.Len() != roots {
				t.Fatal("rejection had navigation/steering effects")
			}
			after := a.collaboration.store.Snapshot()
			b, _ := json.Marshal(before)
			c, _ := json.Marshal(after)
			if string(b) != string(c) {
				t.Fatal("composition rejection saved input")
			}
			same := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
			if same.Error != nil {
				t.Fatal("same page blocked", same.Error)
			}
			if kind == "todo" {
				r := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Kind: "close"})
				if r.Error == nil || r.Error.Code != "input_in_progress" {
					t.Fatal("closing editor not blocked", r.Error)
				}
			}
			tt.Type("中文")
			tt.Frame()
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
			tt.Frame()
			found := false
			for _, d := range a.collaboration.store.Snapshot().Drafts {
				if d.Page == p.ID() && d.Body == "saved 中文" {
					found = true
				}
			}
			if !found {
				t.Fatal("confirmed text lost")
			}
		})
	}
}

func TestCollaborationHandoffPendingSaveKeepsPage(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	other := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	path := filepath.Join(filepath.Dir(prefPath()), "collaboration.json")
	backup := path + ".before-handoff-test"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	tt.Type(" pending")
	if a.collaboration.local.Count() != 1 {
		t.Fatal("failed save not pending")
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: other.ID()}))))
	if result.Error == nil || result.Error.Code != "input_save_failed" || a.current().current() != p {
		t.Fatal("pending input navigated", result.Error)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重试保存草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.collaboration.local.Count() != 0 {
		t.Fatal("retry not saved")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
	for _, d := range a.collaboration.store.Snapshot().Drafts {
		if d.Page == p.ID() && d.Body != "saved pending" {
			t.Fatal("draft changed", d.Body)
		}
	}
}

func TestCollaborationHandoffBeforeFrame(t *testing.T) {
	for _, mode := range []string{"save", "failure", "foreign-draft"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			other := a.current().current()
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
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
			draft := a.collaborationModel(a.current(), p, true, nil).Draft
			path := filepath.Join(filepath.Dir(prefPath()), "collaboration.json")
			backup := path + ".old"
			if mode == "failure" {
				if err := os.Rename(path, backup); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				defer func() { os.Remove(path); os.Rename(backup, path) }()
			}
			cancelled := false
			a.current().undoRun.cancel = func() { cancelled = true }
			hook = func() {
				if a.collaboration.store.Snapshot().Drafts[draft.DraftID].Body != "saved" {
					t.Fatal("probe missed no-frame window")
				}
				if mode == "foreign-draft" {
					draft.Body = "foreign overwrite"
					v := a.submitCollaboration("collaboration.draft", draft)
					if v.Error == nil || v.Error.Code != "input_in_progress" {
						t.Fatal("overwrote local native input", v.Error)
					}
					return
				}
				result := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: other.ID()}))))
				if mode == "save" {
					if result.Error != nil || a.current().current() != other {
						t.Fatal("handoff failed", result.Error)
					}
				} else {
					if result.Error == nil || result.Error.Code != "input_save_failed" || a.current().current() != p || cancelled {
						t.Fatal("failed handoff steered", result.Error, cancelled)
					}
					if a.collaboration.local.Draft(draft.DraftID).Body != "saved local" {
						t.Fatal("failed candidate not pending")
					}
				}
			}
			tt.Type(" local")
			if mode != "failure" && a.collaboration.store.Snapshot().Drafts[draft.DraftID].Body != "saved local" {
				t.Fatal("lost native edit")
			}
		})
	}
}

func TestCollaborationHandoffMergeIsIdempotent(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	var hook func()
	tt := ui.NewTester(func(c *ui.Context) {
		if hook != nil {
			fn := hook
			hook = nil
			fn()
		}
		a.view(c)
	}, 1200, 900)
	if err := tt.Click("Todo 标题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("title")
	draft := a.collaborationModel(a.current(), p, false, nil).Draft
	hook = func() {
		state := a.collaboration.store.Snapshot()
		d := state.Drafts[draft.DraftID]
		d.Body = "new independent body"
		state.Drafts[d.ID] = d
		if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
			t.Fatal(err)
		}
		before, _, _, _ := a.collaboration.store.Summary()
		for i := 0; i < 3; i++ {
			if err := a.handoffCollaborationInput(a.current(), p); err != nil {
				t.Fatal(err)
			}
		}
		after, _, _, _ := a.collaboration.store.Summary()
		if after != before+1 {
			t.Fatalf("duplicate saves: %d -> %d", before, after)
		}
		result := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Kind: "edit"})
		if result.Error != nil {
			t.Fatal(result.Error)
		}
	}
	tt.Type(" local")
	saved := a.collaboration.store.Snapshot().Drafts[draft.DraftID]
	if saved.Title != "title local" || saved.Body != "new independent body" {
		t.Fatalf("bad merge: %+v", saved)
	}
}

func TestCollaborationHandoffResumeProtectsSource(t *testing.T) {
	for _, composing := range []bool{false, true} {
		t.Run(fmt.Sprint(composing), func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			dest := a.current().current()
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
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
			draft := a.collaborationModel(a.current(), p, true, nil).Draft
			editorKind := p.notes.Editing()
			resume := func() {
				result := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: dest.ID(), Kind: "resume", Target: draft.DraftID})
				if composing {
					if result.Error == nil || result.Error.Code != "input_in_progress" || p.notes.Editing() == "" {
						t.Fatal("source detached", result.Error)
					}
				} else {
					if result.Error != nil {
						t.Fatal(result.Error)
					}
				}
			}
			if composing {
				tt.Compose("候选", 2)
				resume()
			} else {
				hook = resume
				tt.Type(" local")
				d := a.collaboration.store.Snapshot().Drafts[dest.ID()+"/"+editorKind]
				if d.Body != "saved local" {
					t.Fatal("lost source text", d.Body)
				}
			}
		})
	}
}

// Synthetic shared-space sessions exercise the admission boundary; this is not
// evidence of a real SSH/source activation flow.
func TestCollaborationResumeRejectsOtherSourceLiveEditor(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	draft := a.collaborationModel(a.current(), p, true, nil).Draft
	draft.Body = "saved"
	collabRun(t, a, p, "collaboration.draft", draft)
	dest := newPage(p.repo, "other-source-todo", "todo")
	other := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	a.sessions.Append(other)
	before := a.collaboration.store.Snapshot().Revision
	_, err := discussion.Resolve(&discussionHost{featureHost: featureHost{a}}, "collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(other), Page: dest.ID(), Kind: "resume", Target: draft.DraftID})
	if err == nil || p.notes.Editing() == "" || a.collaboration.store.Snapshot().Revision != before {
		t.Fatal("cross-source editor migrated", err)
	}
}
