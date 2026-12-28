package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
)

func TestMergeStatsPublicationKeepsFileSelectionAndRejectsSupersededTarget(t *testing.T) {
	a, _, wait := readingFixture(t)
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=QA", "-c", "user.email=qa@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v %s %v", args, out, err)
		}
		return string(out)
	}
	git("init", "-qb", "main")
	if err := os.WriteFile(filepath.Join(dir, "zzz-deleted"), []byte("a deleted file with unrelated content\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "base")
	git("switch", "-qc", "other")
	git("rm", "-q", "--", "zzz-deleted")
	const added = 1024
	for i := 0; i < added; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file%04d", i)), []byte("first\nsecond\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "files")
	git("switch", "-q", "main")
	git("commit", "--allow-empty", "-qm", "mainline")
	git("merge", "-q", "--no-ff", "-m", "merge", "other")
	readRun(t, a, wait, "repo.open", sourceExample{Path: dir})
	s := a.current()
	p := s.current()
	t.Cleanup(s.stop)
	merge := s.repo.Head
	ordinary := p.timeline.Commits()[0].Parents[0]
	selectID := func(id string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("history.select", historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{id}, Cursor: id}))
	}
	wait(selectID(ordinary))
	queue := fileSelectionQueue(a)
	r := selectID(merge)
	fileSelectionApply(t, queue)
	if !p.statsJob.Busy || p.detail.Next().Selected || !a.filesPage(p).Summary().PartialList || p.files.Len() != 1 || p.CurrentPath() != "file0000" || !p.hasDiff() {
		t.Fatal("first file was not independently readable", p.CurrentPath(), p.files.Len())
	}
	body := p.fileBody.Model()
	version := p.bodyDocumentVersion
	fileSelectionApply(t, queue)
	if p.fileBody.Model() != body || p.bodyDocumentVersion != version || p.files.Partial() {
		t.Fatal("full list replaced the displayed document or stayed partial")
	}
	if !p.statsJob.Busy || p.detailJob.Busy || p.detail.Next().Selected || p.files.Len() != added+1 || !a.filesPage(p).Summary().StatisticsLoading {
		t.Fatal("file list was not usable ahead of statistics", p.statsJob.Result)
	}
	other := p.files.Files()[p.files.Len()/2].Path
	file := a.ExecuteUICommand(a.pageExportRequest("file.select", fileSelectionInput{Page: p.ID(), Path: other}))
	if file.Status != "accepted" {
		t.Fatal("early file selection rejected", file.Error)
	}
	for p.statsJob.Busy || p.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	done, _ := a.UICommandResult(r.RequestID)
	chosen, _ := a.UICommandResult(file.RequestID)
	if done.Status != "completed" || chosen.Status != "completed" || p.CurrentPath() != other || p.SourcePath() != other || p.SourceRevision() != merge || !p.hasDiff() || p.files.Files()[250].Stats == nil || a.filesPage(p).Summary().StatisticsLoading {
		t.Fatal("late stats disturbed selected file", done.Error, chosen.Error, p.CurrentPath())
	}
	// Invalidate the comparison, cancel after the first readable file, and drain the late list.
	git("config", "diff.algorithm", "patience")
	selectID(ordinary)
	for p.detailJob.Busy {
		fileSelectionApply(t, queue)
	}
	old := selectID(merge)
	fileSelectionApply(t, queue)
	if !p.statsJob.Busy {
		t.Fatal("expected fresh counts")
	}
	canceled := a.ExecuteUICommand(a.pageExportRequest("page.cancel", cmdexec.Address{Page: p.ID()}))
	if canceled.Error != nil {
		t.Fatal(canceled.Error)
	}
	fileSelectionApply(t, queue)
	st, _ := a.UICommandResult(old.RequestID)
	if st.Status != "canceled" || !a.filesPage(p).Summary().PartialList || a.filesPage(p).Summary().StatisticsLoading || p.files.Len() != 1 || p.CurrentPath() != "file0000" {
		t.Fatal("canceled list was installed or reported complete", st.Status)
	}
	selectID(ordinary)
	fileSelectionApply(t, queue)
	old = selectID(merge)
	fileSelectionApply(t, queue)
	fileSelectionApply(t, queue)
	if !p.statsJob.Busy || p.files.Partial() {
		t.Fatal("expected pending totals on the complete list")
	}
	newer := selectID(ordinary)
	// Both the superseded statistics job and the new detail job deliver once.
	fileSelectionApply(t, queue)
	fileSelectionApply(t, queue)
	st, _ = a.UICommandResult(old.RequestID)
	latest, _ := a.UICommandResult(newer.RequestID)
	if st.Status != "canceled" || latest.Status != "completed" || p.CommitID() != ordinary || p.files.Len() != 0 {
		t.Fatal(st.Status, latest.Status, p.CommitID())
	}
}
