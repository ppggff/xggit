package app

import (
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestRenamedComparisonTreeKeepsOldSource(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	creationGit(t, p.repo.Path, "mv", "other.txt", "renamed.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "rename")
	next, err := p.repo.Resolve(t.Context(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	q := showFile(t, a, req, wait)(automation.GitRequest{Old: p.repo.Head, New: next, Path: "renamed.txt", Side: "old"})
	checkComparisonEndpoints(t, q)
	for _, step := range []struct{ id, mode string }{{"detail.mode", "tree"}, {"page.refresh", ""}, {"detail.mode", "changes"}} {
		readRun(t, a, wait, step.id, displayExample{Mode: step.mode})
		if !q.hasSource() || q.SourcePath() != "other.txt" || q.File().OldPath != "other.txt" {
			t.Fatalf("%s lost old source: %q %s", step.id, q.SourcePath(), q.info.Notice())
		}
	}
}

func TestComparisonRowsRefreshAfterEndpointLoad(t *testing.T) {
	_, p, _, _, _ := cliUIFixture(t)
	q := newPage(p.repo, "test", "compare")
	{
		updatedComparison := q.Comparison()
		updatedComparison.Old, updatedComparison.New = p.ParentAt(0), p.CommitID()
		q.installPageState(q.WithComparison(updatedComparison))
	}
	q.installPageState(q.WithCommit(p.Commit()))
	before := q.historyListProjection()
	old, err := p.repo.Commit(t.Context(), q.Comparison().Old)
	if err != nil {
		t.Fatal(err)
	}
	q.compare = q.compare.WithEnds([2]gitread.Commit{old, {}})
	after := q.historyListProjection()
	if before.mode != "endpoints" || before.key == after.key || after.layout.Metadata(1).Author != old.Author {
		t.Fatal("cached placeholder survived endpoint load")
	}
	if after.key != q.historyListProjection().key {
		t.Fatal("unstable row key")
	}
}

func TestExplicitComparisonAfterInspect(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	old, next := p.ParentAt(0), p.CommitID()
	sel := wait(selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{old, next}}))
	if sel.Error != nil {
		t.Fatal(sel.Error)
	}
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	q := a.current().current()
	pair := q.Comparison()
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: old})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	reopen := showFile(t, a, req, wait)(automation.GitRequest{Old: pair.Old, New: pair.New})
	checkComparisonEndpoints(t, reopen)
	if reopen == q || !q.compare.Visiting() || reopen.Comparison() != pair {
		t.Fatal("whole comparison must preserve the inspection and show the requested pair")
	}
}

func TestSearchSelectionDuringReadingRestore(t *testing.T) {
	for _, action := range []string{"keep", "change", "change-and-back"} {
		t.Run(action, func(t *testing.T) {
			a, p, wait, req, _ := cliUIFixture(t)
			s := a.current()
			q := showFile(t, a, req, wait)(automation.GitRequest{Old: p.repo.Head, New: p.repo.Head, Path: "README.md"})
			saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(q)))
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
			readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
			origin := s.current()
			readRun(t, a, wait, "search.select", searchExample{Path: "README.md", Line: "3"})
			cold := newPage(s.repo, saved.Title, saved.Kind)
			applyPageInputs(cold, saved)
			cold.awaitRestore(&saved)
			s.pages.Replace(s.pages.IndexOf(q), cold)
			queue := fileSelectionQueue(a)
			opening := a.ExecuteUICommand(a.pageExportRequest("search.open", cmdexec.Address{Page: origin.ID()}))
			if opening.Status != "accepted" {
				t.Fatal("preparation", opening.Status, opening.Error)
			}
			fileSelectionApply(t, queue)
			if !origin.sourceJob.Busy || !cold.primaryJob.Busy || s.current() != origin {
				t.Fatalf("not waiting for dormant page: %v %v %s", origin.sourceJob.Busy, cold.primaryJob.Busy, s.current().Kind())
			}
			var selection cmdexec.Result
			if action != "keep" {
				selection = a.ExecuteUICommand(a.pageExportRequest("search.select", searchExample{Page: origin.ID(), Path: "other.txt", Line: "1"}))
				if selection.Error != nil {
					t.Fatal(selection.Error)
				}
				if action == "change-and-back" {
					selection = a.ExecuteUICommand(a.pageExportRequest("search.select", searchExample{Page: origin.ID(), Path: "README.md", Line: "3"}))
				}
			}
			got := waitReadLifecycle(t, a, queue, opening)
			if selection.RequestID != "" {
				selection, _ = a.UICommandResult(selection.RequestID)
				selection = waitReadLifecycle(t, a, queue, selection)
			}
			if action == "keep" {
				if got.Status != "completed" || s.current() != cold {
					t.Fatal("unchanged selection did not arrive")
				}
				return
			}
			if selection.Status != "completed" || got.Status == "completed" || len(presentationFacts(got, "page.activated")) != 0 {
				t.Fatalf("selection=%s stale open=%s", selection.Status, got.Status)
			}
			if s.current() != origin {
				t.Errorf("late open took focus after selecting a different hit")
			}
		})
	}
}

func checkComparisonEndpoints(t *testing.T, p *page) {
	t.Helper()
	for i, c := range p.comparison().Commits() {
		id := [2]string{p.Comparison().Old, p.Comparison().New}[i]
		want, err := p.repo.Commit(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if c.OID != id || c.Author != want.Author || c.Time != want.Time || c.Subject() != want.Subject() {
			t.Fatalf("missing comparison endpoint %d: %q, want %s", i, c.OID, id)
		}
	}
}
