package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"

	"github.com/egoist/mygo"
)

func TestMessageSearchExportsFullFrozenQueryAfterCancelingPrefix(t *testing.T) {
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	dir := t.TempDir()
	git := func(input string, args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir}, args...)...)
		c.Stdin = strings.NewReader(input)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("", "init", "-qb", "main")
	var stream strings.Builder
	for i := 1; i <= 320; i++ {
		msg := "fix"
		if i%2 == 0 {
			msg = "other"
		}
		fmt.Fprintf(&stream, "commit refs/heads/main\nmark :%d\ncommitter QA <qa@example.invalid> %d +0000\ndata %d\n%s\n\n", i, 1700000000+i, len(msg), msg)
	}
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&stream, "reset refs/heads/t%d\nfrom :320\n\n", i)
	}
	git(stream.String(), "fast-import", "--quiet")
	// Keep the base traversal incomplete so this test exercises the Git
	// reader's cancellable prefix. A fully loaded base returns all matches
	// in the first callback.
	autoLimit := a.prefs.AutoHistoryLimit
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 25, 0
	readRun(t, a, wait, "repo.open", sourceExample{Path: dir})
	a.prefs.AutoHistoryLimit = autoLimit
	s := a.current()
	p := s.current()
	t.Cleanup(s.stop)
	queue := fileSelectionQueue(a)
	search := func(text string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Page: p.ID(), Query: cmdexec.Text(text), Kind: "message"}))
	}
	first := search("fix")
	fileSelectionApply(t, queue)
	w := historyWindow(p)
	if w.TotalKnown || w.Total != 0 || !w.HasMore || w.Loaded != 25 || p.timeline.Query().Text != "fix" {
		t.Fatalf("misleading prefix: %+v", w)
	}
	cancel := a.ExecuteUICommand(a.pageExportRequest("page.cancel", cmdexec.Address{Page: p.ID()}))
	if cancel.Status != "completed" || p.primaryJob.Busy {
		t.Fatal("failed to cancel pending fill", cancel.Error)
	}
	dest := filepath.Join(t.TempDir(), "all.json")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return dest, nil }
	export := a.ExecuteUICommand(a.pageExportRequest("results.export", searchExample{Page: p.ID(), Mode: "all", Format: "json"}))
	if export.Status != "accepted" || !feature.ExportFact.In(*export.Target).CountPending {
		t.Fatal(export.Status, export.Error)
	}
	<-entered
	latest := search("other")
	close(release)
	for p.primaryJob.Busy || p.detailJob.Busy || a.exports.Slot().Busy {
		fileSelectionApply(t, queue)
	}
	old, _ := a.UICommandResult(first.RequestID)
	current, _ := a.UICommandResult(latest.RequestID)
	done, _ := a.UICommandResult(export.RequestID)
	if old.Status != "canceled" || current.Status != "completed" || done.Status != "completed" || p.timeline.Query().Text != "other" || p.timeline.Len() != 160 {
		t.Fatal(old.Status, current.Status, done.Status, done.Error)
	}
	effect := feature.ExportFact.In(done.Receipts[len(done.Receipts)-1].Effects[0].After)
	if effect.Count != 160 || effect.CountPending {
		t.Fatalf("wrong final export count %+v", effect)
	}
	var snapshot struct {
		Query   gitread.Query
		Commits []gitread.Commit
	}
	data, err := os.ReadFile(dest)
	if err != nil || json.Unmarshal(data, &snapshot) != nil || len(snapshot.Commits) != 160 || snapshot.Query.Text != "fix" {
		t.Fatal("truncated or retargeted export", err)
	}
	for _, c := range snapshot.Commits {
		if c.Subject() != "fix" {
			t.Fatal("wrong exported traversal")
		}
	}
}
