package app

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
)

func TestProgressiveBranchHistoryRetainsLiveSelectionAndReading(t *testing.T) {
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	dir := t.TempDir()
	git := func(input string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = bytes.NewBufferString(input)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("", "init", "-q", "-b", "main")
	var records bytes.Buffer
	for i := 1; i <= 2100; i++ {
		fmt.Fprintf(&records, "commit refs/heads/main\nmark :%d\ncommitter QA <qa@example.invalid> %d +0000\ndata 4\nline\n\n", i, 1700000000+i)
	}
	for i := 0; i < 129; i++ {
		fmt.Fprintf(&records, "reset refs/heads/topic-%03d\nfrom :2090\n\n", i)
	}
	git(records.String(), "fast-import", "--quiet")
	store := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	t.Cleanup(func() { diagnostic.Default = store })
	diagnostic.Default.Configure(diagnostic.Config{Level: "debug", CaptureGit: true})
	summaryInput := func() int64 {
		var total int64
		for _, e := range diagnostic.Default.Snapshot() {
			if e.Operation == "log" && e.Detail != nil && slices.Contains(e.Detail.Args, "--stdin") {
				for _, arg := range e.Detail.Args {
					if strings.HasSuffix(arg, "%x00%s") {
						total += e.Detail.InputBytes
					}
				}
			}
		}
		return total
	}
	readRun(t, a, wait, "repo.open", sourceExample{Path: dir})
	s := a.current()
	p := s.current()
	if p.timeline.Len() != 2100 {
		t.Fatalf("open %d %s", p.timeline.Len(), p.primaryJob.Result)
	}
	queue := make(chan func(), 60)
	a.uiPost = func(fn func()) { queue <- fn }
	next := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(8 * time.Second):
			t.Fatal("timeout awaiting history", p.timeline.Len(), p.primaryJob.Result)
		}
	}
	scope := func(name string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("history.scope", historyMenuInput{Page: p.ID(), Mode: "only", Target: "refs/heads/" + name}))
	}
	// In the native startup path the first open can finish with the default
	// executor before its independent version probe is installed.
	a.connections.VerifyStartup(a.connectionsHost())
	for gitTask(a).Busy {
		next()
	}
	if !gitProgram(a).Verified || p.historyIndex.Binding().Executor() == gitProgram(a).Active {
		t.Fatal("startup verification did not complete the executor descriptor")
	}
	loaded := summaryInput()
	if loaded == 0 {
		t.Fatal("initial summary read missing from trace")
	}
	initial := scope("topic-001")
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if p.timeline.Len() != 2090 {
		st, _ := a.UICommandResult(initial.RequestID)
		t.Fatalf("uninterrupted %d %+v err=%v", p.timeline.Len(), st.Tasks, st.Error)
	}
	if extra := summaryInput() - loaded; extra != 0 {
		t.Fatalf("branch subset reread known summaries, %d input bytes", extra)
	}
	r := scope("topic-000")
	next()
	if p.timeline.Len() != 200 || p.historyIndex.Len() != 2090 || !p.primaryJob.Busy {
		t.Fatalf("first window %d %s %s", p.timeline.Len(), p.primaryJob.Result, r.Status)
	}
	cursor := p.timeline.ID(37)
	anchor := p.timeline.ID(49)
	choose := a.ExecuteUICommand(a.pageExportRequest("history.select", historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{cursor}, Cursor: cursor}))
	if choose.Status != "accepted" && choose.Status != "completed" {
		t.Fatal(choose.Error)
	}
	pos := p.historyViewportPosition()
	pos.Row = 49
	pos.Offset = 4
	p.restoreHistoryPosition(pos)
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if view := p.historyViewportPosition(); view.Offset != 4 || p.timeline.VisibleID(view.Row) != anchor {
		t.Fatalf("lost reading anchor %+v", view)
	}
	if p.timeline.Len() != 2090 || p.CommitID() != cursor || !p.timeline.Selected().Has(cursor) {
		status, _ := a.UICommandResult(r.RequestID)
		t.Fatalf("filled %d history=%s selected=%t error=%v tasks=%+v", p.timeline.Len(), p.primaryJob.Result, p.CommitID() == cursor, status.Error, status.Tasks)
	}
	// Queue a replacement before allowing the old full read to publish.
	first := scope("main")
	next()
	if p.timeline.Len() != 200 {
		t.Fatalf("missing provisional rows: %d", p.timeline.Len())
	}
	newest := scope("topic-002")
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	result, _ := a.UICommandResult(newest.RequestID)
	old, _ := a.UICommandResult(first.RequestID)
	if result.Status != "completed" || old.Status != "canceled" || p.timeline.Len() != 2090 || !p.timeline.AppliedFilter().Included["refs/heads/topic-002"] {
		t.Fatalf("superseded scope %s/%s, %d", old.Status, result.Status, p.timeline.Len())
	}

	// A deep cursor stays in the first batch even when its absolute row changes.
	deep := p.timeline.ID(1100)
	pick := a.ExecuteUICommand(a.pageExportRequest("history.select", historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{deep}, Cursor: deep}))
	for p.detailJob.Busy || p.fileJob.Busy {
		next()
	}
	if got, _ := a.UICommandResult(pick.RequestID); got.Status != "completed" {
		t.Fatal(got.Error)
	}
	priorUndo := s.undo.Len(false)
	beforeDeep := summaryInput()
	deepScope := scope("main")
	next()
	if p.timeline.Start() == 0 || p.timeline.Len() != 200 || p.CommitID() != deep {
		t.Fatal("deep cursor not installed in first window", p.timeline.Start(), p.timeline.Row())
	}
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if done, _ := a.UICommandResult(deepScope.RequestID); done.Status != "completed" || p.timeline.Start() != 0 || p.CommitID() != deep || s.undo.Len(false) != priorUndo+1 {
		t.Fatal("full window lost deep cursor or wrote duplicate undo", done.Error)
	}
	if extra := summaryInput() - beforeDeep; extra != int64(10*(len(deep)+1)) {
		t.Fatalf("expected only ten missing IDs on stdin, got %d bytes", extra)
	}
	undo := a.ExecuteUICommand(a.pageExportRequest("history.undo", cmdexec.Empty{}))
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if done, _ := a.UICommandResult(undo.RequestID); done.Status != "completed" || !p.timeline.AppliedFilter().Included["refs/heads/topic-002"] {
		t.Fatal("one undo must restore the previous branch", done.Error)
	}

}
