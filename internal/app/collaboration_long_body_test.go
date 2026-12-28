package app

import (
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationLongBodyCopiesAcrossHosts(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	s := a.current()
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("Second")})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	body := strings.Repeat("Review details 中文 Arabic العربية with emoji 🙂\n\n", 440) + "End of the review"
	checkCopy := func(t *testing.T, render func(*ui.Context), width int) {
		t.Helper()
		tt := ui.NewTester(render, width, 660)
		tt.Frame()
		rect, ok := tt.Find(body)
		if !ok {
			t.Fatal("missing selectable long comment", a.error)
		}
		tt.ClickAt(rect.X+min(26, rect.W/2), rect.Y+8)
		tt.Command("selectAll")
		tt.Command("copy")
		if got := tt.Clipboard(); got != body {
			t.Fatalf("copied %d bytes, want the original %d bytes", len(got), len(body))
		}
	}

	anchor, err := collaborationLineAnchor(history, "new", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	wait(collabRun(t, a, history, "thread.create", collaboration.Request{Kind: anchor.Kind, Anchor: anchor, OID: anchor.OID, Body: body}))
	collabRun(t, a, history, "collaboration.view", collaboration.Request{Kind: "expand", Target: anchorEditor(anchor), Status: "true"})
	t.Run("Diff", func(t *testing.T) {
		for _, width := range []int{760, 1100} {
			checkCopy(t, func(c *ui.Context) { a.fileView(c, s, history) }, width)
		}
	})

	created := wait(collabRun(t, a, history, "thread.create", collaboration.Request{Kind: "commit", OID: history.CommitID(), Body: body}))
	if created.Status != "completed" {
		t.Fatal(created.Error)
	}
	collabRun(t, a, history, "collaboration.view", collaboration.Request{Kind: "expand", Target: anchorEditor(collaborationAnchor(history)), Status: "true"})
	t.Run("commit", func(t *testing.T) {
		checkCopy(t, func(c *ui.Context) { a.collaborationView(c, s, history, true) }, 760)
	})

	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	for _, thread := range a.collaboration.store.Snapshot().Threads {
		if thread.Anchor.Kind == "commit" {
			collabRun(t, a, todo, "collaboration.view", collaboration.Request{Kind: "select", Target: "thread:" + thread.ID})
			break
		}
	}
	panel := a.collaborationModel(s, todo, false, nil).PanelKey
	collabRun(t, a, todo, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	t.Run("Todo", func(t *testing.T) {
		checkCopy(t, func(c *ui.Context) { a.collaborationView(c, s, todo, false) }, 1100)
	})
}
