package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui/editor"
)

func TestFileBodyIndependentArtifactAndWorktreeSnapshotContinuation(t *testing.T) {
	for _, kind := range []string{"artifact", "worktree"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			defer s.stop()
			var saved savedPage
			var want []byte
			if kind == "artifact" {
				readRun(t, a, wait, "artifact.open", tabExample{Kind: "diff"})
				p = s.current()
				want = bytes.Clone(p.fileBody.Raw())
				if len(want) == 0 || !p.hasSource() {
					t.Fatal("missing actual artifact")
				}
				reading := p.fileBodyReadingValue().Code
				reading.GoToOpen, reading.GoToText = true, "+2:3"
				reading.Selections = []editor.Selection{{Anchor: 2, Head: 2}}
				restoreBodySourceFixture(p, reading)
				saved = capturePage(p)
			} else {
				want = []byte("unsaved working file\nsecond line\n")
				if err := os.WriteFile(filepath.Join(p.repo.Path, p.CurrentPath()), want, 0600); err != nil {
					t.Fatal(err)
				}
				saved = capturePage(p)
				saved.Kind = "compare"
				saved.Comparison = gitread.Comparison{New: "WORKTREE"}
				saved.SourceRev = "WORKTREE"
				saved.Mode, saved.Side, saved.Scope, saved.Preview = 1, 0, "", 1
			}
			q := newPage(p.repo, "restored", saved.Kind)
			q.awaitRestore(&saved)
			s.pages.Append(q)
			queue := fileSelectionQueue(a)
			count := a.commands.Len()
			a.readRestoredPage(s, q)
			deadline := time.After(10 * time.Second)
			for q.primaryJob.Busy || q.fileJob.Busy {
				select {
				case callback := <-queue:
					callback()
				case <-deadline:
					t.Fatal("snapshot body did not settle", q.primaryJob.Err, q.fileJob.Err, a.error)
				}
			}
			if !q.hasSource() || !bytes.Equal(q.fileBody.Raw(), want) || bodyTextForTest(t, q, "source") != string(want) || q.fileJob.Result != "ok" {
				t.Fatal("installed identity did not continue actual body", q.fileJob.Result, q.fileJob.Err, a.error)
			}
			if q.restoring() || q.fileJob.Command != nil || a.commands.Len() != count || q.bodyViewport.Delivery().Kind != "" {
				t.Fatal("snapshot continuation replayed a command or navigation")
			}
			if kind == "artifact" {
				reading := q.fileBodyReadingValue().Code
				if reading.GoToText != "+2:3" || !reading.GoToOpen || reading.Selections[0].Head != 2 {
					t.Fatal("restored draft was applied instead of installed", reading)
				}
			}
		})
	}
}

func TestFileBodySnapshotLateSuccessAndFailureRejectReplacementPage(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[failed], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			defer s.stop()
			saved := capturePage(p)
			saved.Kind, saved.ArtifactKind = "artifact", "diff"
			if failed {
				saved.Comparison.New = "missing-revision"
			}
			q := newPage(p.repo, "restored", "artifact")
			q.awaitRestore(&saved)
			s.pages.Append(q)
			queue := fileSelectionQueue(a)
			count := a.commands.Len()
			a.readRestoredPage(s, q)
			fileSelectionApply(t, queue) // Accept identity, then launch its body read.
			if !q.fileJob.Busy {
				t.Fatal("test did not start concrete body", a.error)
			}
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("body result missing")
			}
			replacement := newPage(p.repo, "replacement", "artifact")
			replacement.installPageState(replacement.WithID(q.ID()))
			replacement.timeline = replacement.timeline.WithDraft(replacement.timeline.Draft().WithText("unsubmitted replacement draft"))
			s.pages.Replace(s.pages.Len()-1, replacement)
			before := p.fileBody.Model()
			callback()
			if q.fileBody.Model() != nil || replacement.fileBody.Model() != nil || p.fileBody.Model() != before || replacement.timeline.Draft().Text() != "unsubmitted replacement draft" || q.fileJob.Result != "canceled" || a.commands.Len() != count {
				t.Fatal("late snapshot body acquired replacement page", failed, q.fileJob.Result)
			}
		})
	}
}

func TestFileBodyMissingExecutionContractPreservesExistingTask(t *testing.T) {
	a, p, _ := readingFixture(t)
	defer a.current().stop()
	canceled := false
	p.fileJob = cmdexec.Slot{Seq: 500, Busy: true, Cancel: func() { canceled = true }}
	a.readCommandFileBody(p, "file", p.File(), 1)
	if canceled || p.fileJob.Seq != 500 || !p.fileJob.Busy || a.error != "正文读取缺少正式执行合同" {
		t.Fatal("missing body contract replaced a live task")
	}
}
