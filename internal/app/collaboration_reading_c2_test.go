package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationWindowedComparisonAndWorkingSnapshot(t *testing.T) {
	for _, kind := range []string{"comparison", "working"} {
		t.Run(kind, func(t *testing.T) {
			a, history, wait := collaborationFixture(t)
			s := a.current()
			p := history
			if kind == "comparison" {
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "message"})
				old, next := p.timeline.ID(1), p.timeline.ID(0)
				readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old, next}})
			} else {
				if err := os.WriteFile(filepath.Join(history.repo.Path, "other.txt"), []byte("working snapshot one\n"), 0600); err != nil {
					t.Fatal(err)
				}
				readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
				p = s.current()
			}
			wait(collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "toggle"}))
			anchor := collaborationAnchor(p)
			if anchor.Kind != kind || !discussion.Windowed(anchor) {
				t.Fatal("expected a fixed discussion target", anchor.Kind)
			}
			state := a.collaboration.store.Snapshot()
			const thread, root = "c2-thread", "c000"
			state.Threads[thread] = collaboration.Thread{ID: thread, Space: a.collaborationSpace(s), Root: root, Anchor: anchor, Revision: 1}
			for i := range 160 {
				id, parent := fmt.Sprintf("c%03d", i), root
				if i == 0 {
					parent = ""
				}
				state.Comments[id] = collaboration.Comment{
					ID: id, Thread: thread, Parent: parent, Body: "Comment " + id, Revision: 1, Created: int64(i + 1),
					Actor: collaboration.Actor{ID: "fixture", Name: "Fixture", Kind: "user"},
				}
			}
			if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
				t.Fatal(err)
			}
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + root})
			model := a.collaborationModel(s, p, true, nil)
			if !model.VirtualDiscussion || !model.Expanded || len(model.Comments) != 160 {
				t.Fatal("whole discussion was not activated", model.Label, len(model.Comments))
			}
			tt := ui.NewTester(a.view, 1300, 940)
			tt.Frame()
			box, ok := tt.Find("评论列表")
			if !ok {
				t.Fatal("whole discussion did not render a windowed list")
			}
			if err := tt.Click("讨论草稿"); err != nil {
				t.Fatal(err)
			}
			tt.Type("before scrolling")
			tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 2100)
			tt.Frame()
			reading := a.collaborationModel(s, p, true, nil).DiscussionReading
			if reading.Ordinal < 20 {
				t.Fatal("the composer never moved out of view", reading)
			}
			tt.Type(" and still typing")
			tt.Frame()
			state = a.collaboration.store.Snapshot()
			draft := state.Drafts[model.Draft.DraftID]
			draftAnchor, draftThread, err := discussion.DraftTarget(state, draft)
			if err != nil || draft.Body != "before scrolling and still typing" || draftThread != thread || !discussion.SameAnchor(draftAnchor, anchor) {
				t.Fatal("offscreen input lost its content or target", draft.Body, draftAnchor.Kind, err)
			}

			readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
			tt.Frame()
			saved := capturePage(p)
			restored := newPage(p.repo, p.Title(), p.Kind())
			applyPageInputs(restored, saved)
			if got := a.collaborationModel(s, p, true, nil).DiscussionReading; got != reading ||
				collaboration.DiscussionPosition(restored.notes.Reading(model.PanelKey)) != reading {
				t.Fatal("switching or restoring the page lost the reading position", reading, got)
			}

			if kind == "comparison" {
				readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{anchor.New}})
			} else {
				readRun(t, a, wait, "comparison.configure", compareExample{Scope: "all"})
			}
			newModel := a.collaborationModel(s, p, true, nil)
			if newModel.PanelKey == model.PanelKey || newModel.DiscussionReading.RowKey != "" {
				t.Fatal("new target borrowed the previous discussion position")
			}
			stale := collaboration.Request{
				Repository: a.repositoryCommandKey(s), Page: p.ID(), Kind: "scroll", Target: model.ScrollKey, Source: model.PanelKey,
				Reading: &collaboration.DiscussionAnchor{RowKey: "old-frame"}, Body: "0", Status: "0",
			}
			if v := a.submitCollaboration("collaboration.view", stale); v.Status != "rejected" {
				t.Fatal("accepted a reading report from the previous target", v)
			}
			if collaboration.DiscussionPosition(p.notes.Reading(model.PanelKey)) != reading ||
				!reflect.DeepEqual(a.collaboration.store.Snapshot().Drafts[draft.ID], draft) {
				t.Fatal("target transition changed the original saved reading or draft")
			}
		})
	}
}
