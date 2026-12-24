package app

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestCollaborationInlineC2PreservesDiffAndDraft(t *testing.T) {
	for _, columns := range []string{"2", "1"} {
		t.Run(columns+"-columns", func(t *testing.T) {
			t.Run("short", func(t *testing.T) { checkInlineC2DiffAndDraft(t, 2, columns) })
			t.Run("long", func(t *testing.T) { checkInlineC2DiffAndDraft(t, 180, columns) })
		})
	}
}

func checkInlineC2DiffAndDraft(t *testing.T, count int, columns string) {
	t.Helper()
	a, p, wait := collaborationFixture(t)
	const file = "inline-c2.txt"
	var data strings.Builder
	for i := 1; i <= 200; i++ {
		fmt.Fprintf(&data, "Code line %03d for inline discussion\n", i)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, file), []byte(data.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("also changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", file, "other.txt"}, {"commit", "-m", "C2 inline discussion"}} {
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("C2 inline discussion"), Kind: "message"})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: file})
	readRun(t, a, wait, "editor.configure", cmdexec.Args{Scope: "page", Columns: columns})
	anchor, err := collaborationLineAnchor(p, "new", 18, 18)
	if err != nil {
		t.Fatal(err)
	}
	s := a.current()
	state := a.collaboration.store.Snapshot()
	const thread, root = "inline-c2-thread", "inline-root"
	state.Threads[thread] = collaboration.Thread{ID: thread, Space: a.collaborationSpace(s), Root: root, Anchor: anchor, Revision: 1}
	for i := range count {
		id, parent := fmt.Sprintf("inline-%03d", i), root
		if i == 0 {
			id, parent = root, ""
		}
		state.Comments[id] = collaboration.Comment{
			ID: id, Thread: thread, Parent: parent, Body: fmt.Sprintf("Inline comment %03d", i), Revision: 1,
			Created: int64(i + 1), Actor: collaboration.Actor{ID: "fixture", Name: "Fixture", Kind: "user"},
		}
	}
	if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	panel := anchorEditor(anchor)
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, s, p) }, 900, 600)
	code, ok := tt.Find("New text")
	if !ok {
		t.Fatal("Diff not installed", a.error)
	}
	tt.Scroll(code.X+code.W/2, code.Y+100, 0, 200)
	tt.Frame()
	offset := p.fileBodyReadingValue().Diff.Y
	if offset <= 0 || offset >= 250 {
		t.Fatal("fixture must be scrolled above the discussion", offset)
	}
	// The only annotation lies below the top visible source line. A constant
	// outer offset therefore keeps that line and its pixel position fixed.
	checkPose := func(phase string) {
		t.Helper()
		if got := p.fileBodyReadingValue().Diff.Y; math.Abs(got-offset) > 1 {
			t.Fatalf("%s moved the Diff viewport from %.2f to %.2f", phase, offset, got)
		}
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	tt.Frame()
	checkPose("expanding the discussion")
	withoutReply, ok := tt.Find("评论列表")
	if !ok {
		t.Fatal("missing bounded line discussion")
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + root})
	tt.Frame()
	checkPose("opening the reply")
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("before scroll")
	box, ok := tt.Find("评论列表")
	if !ok {
		t.Fatal("missing bounded line discussion")
	}
	if count == 2 {
		if withoutReply.H <= 52 || box.H <= withoutReply.H || box.H >= 320 {
			t.Fatal("short discussion did not grow to fit its reply", withoutReply.H, box.H)
		}
		tt.Wheel(box.X+box.W/2, box.Y+box.H/2, 0, 90)
		tt.Advance(time.Second)
		checkPose("wheel over a short discussion")
	} else {
		tt.Scroll(box.X+box.W/2, box.Y+min(box.H, 200), 0, 2100)
		tt.Frame()
		checkPose("scrolling inside the discussion")
		if reading := p.collaboration.DiscussionReading[panel]; reading.Ordinal < 20 || box.H != 320 {
			t.Fatal("long discussion is not capped or did not scroll", reading, box.H, a.error)
		}
		// At the end, a second wheel event still belongs to the discussion.
		x, y := box.X+box.W/2, box.Y+min(box.H, 200)
		tt.Scroll(x, y, 0, 100000)
		tt.Frame()
		end := p.collaboration.DiscussionReading[panel]
		tt.Wheel(x, y, 0, 90)
		tt.Advance(time.Second)
		checkPose("wheel at the end of the discussion")
		if got := p.collaboration.DiscussionReading[panel]; got != end {
			t.Fatal("wheel past the end moved the saved discussion anchor", end, got)
		}
		tt.Wheel(x, y, 0, -160)
		tt.Advance(time.Second)
		if got := p.collaboration.DiscussionReading[panel]; got.Ordinal >= end.Ordinal {
			t.Fatal("wheel up did not move the discussion", end, got)
		}
		checkPose("scrolling back up inside the discussion")
	}
	reading := p.collaboration.DiscussionReading[panel]
	tt.Type(" and still typing")
	tt.Frame()
	draftID := p.id + "/reply-to:" + root
	if got := a.collaboration.store.Snapshot().Drafts[draftID].Body; got != "before scroll and still typing" {
		t.Fatal("offscreen draft differed", got)
	}
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: p.id})
	tt.Frame()
	checkPose("switching pages")
	if p.collaboration.DiscussionReading[panel] != reading {
		t.Fatal("switching pages lost the inner position")
	}

	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	stale := a.submitCollaboration("collaboration.view", collaboration.Request{
		Repository: a.repositoryCommandKey(s), Page: p.id, Kind: "scroll", Source: panel, Target: panel,
		Body: "2", Status: "0", Reading: &collaboration.DiscussionAnchor{RowKey: "old-file"},
	})
	if stale.Status != "rejected" || p.collaboration.DiscussionReading[panel] != reading {
		t.Fatal("stale file report changed the saved position", stale)
	}
	if got := a.collaboration.store.Snapshot().Drafts[draftID].Body; got != "before scroll and still typing" {
		t.Fatal("file switch lost the draft", got)
	}
}
