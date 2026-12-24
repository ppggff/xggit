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
	readRun(t, a, wait, "repo.open", cmdexec.Args{Path: dir})
	s := a.current()
	p := s.current()
	if len(p.commits) != 2100 {
		t.Fatalf("open %d %s", len(p.commits), p.primaryJob.Result)
	}
	queue := make(chan func(), 60)
	a.uiPost = func(fn func()) { queue <- fn }
	next := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(8 * time.Second):
			t.Fatal("timeout awaiting history", len(p.commits), p.primaryJob.Result)
		}
	}
	scope := func(name string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("history.scope", cmdexec.Args{Page: p.id, Mode: "only", Target: "refs/heads/" + name}))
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
	if len(p.commits) != 2090 {
		st, _ := a.UICommandResult(initial.RequestID)
		t.Fatalf("uninterrupted %d %+v err=%v", len(p.commits), st.Tasks, st.Error)
	}
	if extra := summaryInput() - loaded; extra != 0 {
		t.Fatalf("branch subset reread known summaries, %d input bytes", extra)
	}
	r := scope("topic-000")
	next()
	if len(p.commits) != 200 || p.historyIndex.Len() != 2090 || !p.primaryJob.Busy {
		t.Fatalf("first window %d %s %s", len(p.commits), p.primaryJob.Result, r.Status)
	}
	cursor := p.commits[37].OID
	anchor := p.commits[49].OID
	choose := a.ExecuteUICommand(a.pageExportRequest("history.select", cmdexec.Args{Page: p.id, Mode: "replace", Commits: []string{cursor}, Cursor: cursor}))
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
	if view := p.historyViewportPosition(); view.Offset != 4 || p.graph.Rows[view.Row].Commit.OID != anchor {
		t.Fatalf("lost reading anchor %+v", view)
	}
	if len(p.commits) != 2090 || p.commit.OID != cursor || !p.selected.Has(cursor) {
		status, _ := a.UICommandResult(r.RequestID)
		t.Fatalf("filled %d history=%s selected=%t error=%v tasks=%+v", len(p.commits), p.primaryJob.Result, p.commit.OID == cursor, status.Error, status.Tasks)
	}
	// Queue a replacement before allowing the old full read to publish.
	first := scope("main")
	next()
	if len(p.commits) != 200 {
		t.Fatalf("missing provisional rows: %d", len(p.commits))
	}
	newest := scope("topic-002")
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	result, _ := a.UICommandResult(newest.RequestID)
	old, _ := a.UICommandResult(first.RequestID)
	if result.Status != "completed" || old.Status != "canceled" || len(p.commits) != 2090 || !p.appliedFilter.Included["refs/heads/topic-002"] {
		t.Fatalf("superseded scope %s/%s, %d", old.Status, result.Status, len(p.commits))
	}

	// A deep cursor stays in the first batch even when its absolute row changes.
	deep := p.commits[1100].OID
	pick := a.ExecuteUICommand(a.pageExportRequest("history.select", cmdexec.Args{Page: p.id, Mode: "replace", Commits: []string{deep}, Cursor: deep}))
	for p.detailJob.Busy || p.fileJob.Busy {
		next()
	}
	if got, _ := a.UICommandResult(pick.RequestID); got.Status != "completed" {
		t.Fatal(got.Error)
	}
	priorUndo := len(s.undo.past)
	beforeDeep := summaryInput()
	deepScope := scope("main")
	next()
	if p.historyStart == 0 || len(p.commits) != 200 || p.commit.OID != deep {
		t.Fatal("deep cursor not installed in first window", p.historyStart, p.row)
	}
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if done, _ := a.UICommandResult(deepScope.RequestID); done.Status != "completed" || p.historyStart != 0 || p.commit.OID != deep || len(s.undo.past) != priorUndo+1 {
		t.Fatal("full window lost deep cursor or wrote duplicate undo", done.Error)
	}
	if extra := summaryInput() - beforeDeep; extra != int64(10*(len(deep)+1)) {
		t.Fatalf("expected only ten missing IDs on stdin, got %d bytes", extra)
	}
	undo := a.ExecuteUICommand(a.pageExportRequest("history.undo", cmdexec.Args{}))
	for p.primaryJob.Busy || p.detailJob.Busy {
		next()
	}
	if done, _ := a.UICommandResult(undo.RequestID); done.Status != "completed" || !p.appliedFilter.Included["refs/heads/topic-002"] {
		t.Fatal("one undo must restore the previous branch", done.Error)
	}

}
