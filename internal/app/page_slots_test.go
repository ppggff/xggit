package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/pages"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readwait"
)

func TestSlotWaitFollowsOnlyItsOwnRead(t *testing.T) {
	var w pages.Primary[string]
	if w.Owns(0) || w.Reading(0) {
		t.Fatal("an empty slot owns a read that never started")
	}
	w = w.Begin("a", 1)
	w = w.Stop(1)
	if next, waiting := w.Next(), w.Pending(); next != "a" || !waiting || w.Reading(1) || !w.Owns(1) {
		t.Fatal("a stopped read lost its target or its late receipt", w)
	}
	w = w.Begin("b", 2)
	w = w.Stop(1)
	w = w.Drop(1)
	if !w.Reading(2) || w.Owns(1) || w.Next() != "b" {
		t.Fatal("an old read ended the current one", w)
	}
	w = w.Drop(2)
	if next, waiting := w.Next(), w.Pending(); next != "" || waiting || !w.Owns(2) {
		t.Fatal("a dropped read kept its target or lost its late receipt", w)
	}
	w = w.Begin("c", 3)
	w = w.Park("d")
	if w.Owns(3) || w.Phase() != readwait.Parked || w.Next() != "d" {
		t.Fatal("a replaced target still accepts its read", w)
	}
	w = w.Replace("e")
	if w.Phase() != readwait.Parked || w.Next() != "e" {
		t.Fatal("a waiting slot stopped waiting for its new target", w)
	}
	w = w.Begin("f", 4)
	w = w.Replace("g")
	if w.Phase() != readwait.Parked || w.Owns(4) || w.Next() != "g" {
		t.Fatal("a replaced target still accepts its read", w)
	}
	w = w.Begin("h", 5)
	w = w.Drop(5)
	w = w.Replace("i")
	if w.Phase() != readwait.Idle || w.Owns(5) || w.Next() != "i" {
		t.Fatal("an idle slot started to wait or kept an old read", w)
	}
}

// listedHistory returns a page whose list and detail came from real reads.
func listedHistory(t *testing.T) (*App, *page, chan func()) {
	t.Helper()
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	refs, err := p.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a.current().refs = refs
	q := fileSelectionQueue(a)
	runOnPage(t, a, q, p, "history.filters.clear", `{}`)
	if p.timeline.Len() != 2 {
		t.Fatal("fixture list is incomplete", p.timeline.Len())
	}
	return a, p, q
}

func runOnPage(t *testing.T, a *App, q chan func(), p *page, id, args string) cmdexec.Result {
	t.Helper()
	r := finishHistorySelection(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, args)))
	settlePage(t, q, p)
	return r
}

// waitingHistoryCopy adds a saved history page that shows the second file of a
// commit, which no read opens by default.
func waitingHistoryCopy(t *testing.T, a *App, source *page, q chan func()) *page {
	t.Helper()
	if r := runOnPage(t, a, q, source, "file.select", `{"path":"other.txt"}`); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	saved := capturePage(source)
	saved.Inputs = &pageInputs{Text: "draft"}
	dest := newPage(source.repo, saved.Title, "history")
	saved.PageID = dest.ID()
	dest.awaitRestore(&saved)
	s := a.current()
	s.pages.Append(dest)
	s.pages.Select(dest)
	return dest
}

func settlePage(t *testing.T, q chan func(), p *page) {
	t.Helper()
	for p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.statsJob.Busy {
		fileSelectionApply(t, q)
	}
}

// reachRestoreStage runs a restore up to the named read.
func reachRestoreStage(t *testing.T, a *App, q chan func(), p *page, stage string) {
	t.Helper()
	a.maintainPageRestores()
	for {
		at := ""
		switch {
		case p.detailJob.Busy:
			at = "detail"
		case (p.listTarget() != nil || p.searchWaiting()) && p.primaryJob.Busy && !p.restorePending():
			at = "list"
		case p.restoring() && p.primaryJob.Busy:
			at = "identity"
		}
		if at == stage {
			return
		}
		if at == "" {
			t.Fatal("restore ended before", stage, p.primaryJob.Err, p.detailJob.Err)
		}
		fileSelectionApply(t, q)
	}
}

// Whichever read of a restore is canceled, the page is saved as it was, does
// not read again by itself, and a refresh reaches the saved file.
func TestHistoryStoppedRestoreKeepsSavedPageAndRetries(t *testing.T) {
	for _, stage := range []string{"identity", "list", "detail"} {
		t.Run(stage, func(t *testing.T) {
			a, source, q := listedHistory(t)
			p := waitingHistoryCopy(t, a, source, q)
			want := *p.primary.Next().saved
			reachRestoreStage(t, a, q, p, stage)
			if r := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`)); r.Status != "completed" {
				t.Fatal(r.Status, r.Error)
			}
			if p.primaryJob.Busy || p.detailJob.Busy || p.primary.Phase() == readwait.Reading || p.detail.Phase() == readwait.Reading {
				t.Fatal("canceled read still runs", p.primary.Phase(), p.detail.Phase())
			}
			history, detail := p.primaryJob.Seq, p.detailJob.Seq
			a.maintainPageRestores()
			if p.primaryJob.Seq != history || p.detailJob.Seq != detail || p.restoreParked() {
				t.Fatal("canceled restore started again")
			}
			if stage != "detail" {
				if got := p.primary.Next().saved; got == nil || got.Commit != want.Commit || got.CurrentPath != want.CurrentPath || p.primary.Phase() != readwait.Stopped || primaryPageReady(p) {
					t.Fatal("saved target lost", got)
				}
			} else if p.detail.Next().Path != want.CurrentPath {
				t.Fatal("file to reopen lost", p.detail.Next().Path)
			}
			// Canceling a detail asks for a new selection, so only then is the
			// commit no longer part of the saved page.
			if got := pageSnapshot(p); stage != "detail" && (got.Commit != want.Commit || got.CurrentPath != want.CurrentPath) || got.Inputs == nil || got.Inputs.Text != "draft" {
				t.Fatal("page is not saved as it was", got.Commit, got.CurrentPath, got.Inputs)
			}
			r := runOnPage(t, a, q, p, "page.refresh", `{}`)
			if r.Status != "completed" || p.CommitID() != want.Commit || p.CurrentPath() != "other.txt" || !primaryPageReady(p) || p.timeline.Draft().Text() != "draft" {
				t.Fatal("retry did not restore the page", r.Status, r.Error, p.CommitID(), p.CurrentPath(), p.timeline.Draft().Text())
			}
			if p.primary.Phase() != readwait.Idle || p.detail.Phase() != readwait.Idle {
				t.Fatal("a shown page still waits", p.primary.Phase(), p.detail.Phase())
			}
		})
	}
}

// A detail read belongs to what the list selects. Once that is replaced its
// result must not be shown, even when nothing else about the page changed.
func TestDetailReadEndsWithItsTarget(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*page)
		keep   bool
	}{
		"unchanged":     {func(*page) {}, true},
		"read stopped":  {func(p *page) { p.detail.PendingDetail = p.detail.Stop(p.detailJob.Seq) }, true},
		"target parked": {func(p *page) { p.detail.PendingDetail = p.detail.Retarget(p.detail.Next().Selected) }, false},
		"newer read":    {func(p *page) { p.detail.PendingDetail = p.detail.Begin(p.detail.Next(), p.detailJob.Seq+1) }, false},
		"list replaced": {stopHistoryDetailReads, false},
		"page awaited":  {func(p *page) { saved := capturePage(p); p.awaitRestore(&saved) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			plan, result := snapshotDetailCandidateForTest(t, a, p)
			if !p.detail.Reading(p.detailJob.Seq) {
				t.Fatal("fixture has no running detail read", p.detail.Phase())
			}
			tc.change(p)
			plan.job.Seq = plan.generation // Leave the slot as the only thing that knows.
			body := p.fileBody.Model()
			if installed := a.installSnapshotDetailResult(plan, result); installed != tc.keep || (p.fileBody.Model() != body) != tc.keep {
				t.Fatal("wrong detail result shown", installed)
			}
		})
	}
}

// Selecting while the list and the detail are read leaves one consistent
// target, whichever result arrives last.
func TestHistoryLateDetailNeverReplacesANewSelection(t *testing.T) {
	a, p, q := listedHistory(t)
	newest, older := p.timeline.ID(0), p.timeline.ID(1)
	choose := func(id string) cmdexec.Result {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.select", `{"mode":"replace","commits":["`+id+`"]}`))
		if r.Status != "accepted" {
			t.Fatal(r.Status, r.Error)
		}
		return r
	}
	choose(older)
	first := p.detailJob.Seq
	late := <-q // The first result is ready but not delivered.
	last := choose(newest)
	if p.detail.Owns(first) || !p.detail.Reading(p.detailJob.Seq) || !p.detail.Next().Selected {
		t.Fatal("new selection does not own the detail read")
	}
	late()
	if p.CommitID() != newest || !p.detail.Reading(p.detailJob.Seq) {
		t.Fatal("late detail replaced the new selection", p.CommitID())
	}
	if r := finishHistorySelection(t, a, q, last); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	settlePage(t, q, p)
	if p.CommitID() != newest || !detailMatchesSnapshot(p) || p.detail.Phase() != readwait.Idle {
		t.Fatal("selection not shown", p.CommitID(), p.detail.Phase())
	}
}

// Both slots leave the reading phase when a read fails, with or without a
// result to publish.
func TestFailedReadsEndTheirSlots(t *testing.T) {
	a, p, q := listedHistory(t)
	commits, detail := p.timeline.Commits(), p.detail.shown
	r := runOnPage(t, a, q, p, "history.search", `{"query":"((","kind":"message","regexp":true}`)
	if r.Status != "failed" || p.primary.Phase() != readwait.Idle || !reflect.DeepEqual(p.timeline.Commits(), commits) || p.detail.shown != detail {
		t.Fatal("failed search left its read or changed the list", r.Status, p.primary.Phase())
	}
	p.detail.PendingDetail = p.detail.ReopenFile("other.txt")
	plan, err := a.prepareDetailRead(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan.snapshot, plan.resources = true, taskResources{err: errors.New("no binding")}
	a.beginDetailRead(plan, nil)
	settlePage(t, q, p)
	if p.detail.Phase() != readwait.Stopped || p.detail.Next().Path != "other.txt" || p.detail.shown != detail {
		t.Fatal("detail that could not start still reads", p.detail.Phase(), p.detail.Next().Path)
	}
}

// A list that could not be rebuilt keeps its saved target. Changes in the
// repository must neither read over it nor try again on every frame.
func TestExternalChangeLeavesAnUnfinishedListAlone(t *testing.T) {
	a, source, q := listedHistory(t)
	p := waitingHistoryCopy(t, a, source, q)
	reachRestoreStage(t, a, q, p, "list")
	p.primaryJob.Stop()
	saved := p.listTarget()
	if saved == nil || p.primary.Phase() != readwait.Stopped {
		t.Fatal("list target lost", p.primary.Phase())
	}
	p.externalDirty = true
	seq := p.primaryJob.Seq
	a.maintainExternalReads()
	if p.primaryJob.Seq != seq || p.listTarget() != saved {
		t.Fatal("external change read over a saved list")
	}
	r := runOnPage(t, a, q, p, "page.refresh", `{}`)
	if r.Status != "completed" || p.CommitID() != saved.Commit || p.CurrentPath() != saved.CurrentPath {
		t.Fatal("retry did not restore the list", r.Status, r.Error, p.CommitID(), p.CurrentPath())
	}
}

func TestPrimaryReadThatDidNotStartKeepsWaiting(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	saved := &savedPage{Kind: "history", Path: "/repo", CurrentPath: "file.go"}
	p.awaitRestore(saved)
	p.primaryJob.Seq++
	p.beginPrimary(p.primary.Next(), nil) // The job ended before it could run.
	if p.primary.Phase() != readwait.Stopped || p.restoreSnapshot() != saved || p.restoreLocation() != "/repo" {
		t.Fatal("saved page lost", p.primary.Phase())
	}
	p.primary = p.primary.Clear()
	p.primaryJob.Seq++
	p.beginPrimary(primaryTarget{}, nil)
	if p.primary.Phase() != readwait.Idle || p.restoreUnfinished() {
		t.Fatal("an ordinary read left a target behind", p.primary.Phase())
	}
}

// finishRead delivers posted results until the job has ended.
func finishRead(t *testing.T, q chan func(), j *cmdexec.Slot) {
	t.Helper()
	for seq := j.Seq; j.Busy && j.Seq == seq; {
		fileSelectionApply(t, q)
	}
}

// A saved page that is parked again starts over; the read that was running for
// it publishes nothing, although it is still the last one on the job.
func TestRestoreReadEndsWithItsTarget(t *testing.T) {
	for _, stage := range []string{"identity", "list"} {
		t.Run(stage, func(t *testing.T) {
			a, source, q := listedHistory(t)
			p := waitingHistoryCopy(t, a, source, q)
			reachRestoreStage(t, a, q, p, stage)
			next := p.primary.Next()
			p.primary = p.primary.Park(next)
			finishRead(t, q, &p.primaryJob)
			if p.primary.Next() != next || p.primary.Phase() != readwait.Parked || p.primaryReady || p.timeline.Len() != 0 {
				t.Fatal("read published for a target it no longer owns", p.primary.Phase(), p.timeline.Len())
			}
		})
	}
}

// A result that may not be published still ends its read.
func TestRefusedResultsEndTheirSlots(t *testing.T) {
	for _, stage := range []string{"identity", "list", "detail"} {
		t.Run(stage, func(t *testing.T) {
			a, source, q := listedHistory(t)
			p := waitingHistoryCopy(t, a, source, q)
			reachRestoreStage(t, a, q, p, stage)
			a.current().commandEpoch++
			if stage == "detail" {
				finishRead(t, q, &p.detailJob)
				if p.detail.Phase() != readwait.Stopped || p.detail.Next().Path != "other.txt" {
					t.Fatal("refused detail still reads", p.detail.Phase(), p.detail.Next().Path)
				}
				return
			}
			finishRead(t, q, &p.primaryJob)
			if p.primary.Phase() != readwait.Stopped || p.primary.Next().saved == nil {
				t.Fatal("refused restore still reads", p.primary.Phase())
			}
		})
	}
}

// A read the scheduler turns away leaves the running one in charge.
func TestReadThatIsNotAdmittedLeavesTheRunningOne(t *testing.T) {
	a, source, q := listedHistory(t)
	p := waitingHistoryCopy(t, a, source, q)
	s := a.current()
	reachRestoreStage(t, a, q, p, "identity")
	identity := p.primary
	if err := a.beginPageRestore(&cmdexec.Execution{}, nil, s, p, a.snapshotReadResources(p.repo.Location())); err != nil || p.primary != identity {
		t.Fatal("refused restore took over", err, p.primary.Phase())
	}
	reachRestoreStage(t, a, q, p, "list")
	saved, read := p.listTarget(), p.primaryJob.Seq
	list := &historyReadPlan{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: &cmdexec.Execution{}, resources: a.snapshotReadResources(p.repo.Location())}
	a.beginHistoryRead(list, nil)
	if list.generation != 0 || p.listTarget() != saved || !p.primary.Reading(read) {
		t.Fatal("refused list read took over", list.generation, p.primary.Phase())
	}
	reachRestoreStage(t, a, q, p, "detail")
	detail, err := a.prepareDetailRead(source, nil)
	if err != nil {
		t.Fatal(err)
	}
	detail.page, detail.job, detail.execution, detail.resources = p, &p.detailJob, &cmdexec.Execution{}, list.resources
	read = p.detailJob.Seq
	a.beginDetailRead(detail, nil)
	if detail.generation != 0 || !p.detail.Reading(read) {
		t.Fatal("refused detail read took over", detail.generation, p.detail.Phase())
	}
	settlePage(t, q, p)
	if p.CommitID() != saved.Commit || p.CurrentPath() != saved.CurrentPath {
		t.Fatal("running restore did not finish", p.CommitID(), p.CurrentPath())
	}
}

func TestVersionSideReadLeavesTheDetailTarget(t *testing.T) {
	a, p, q := listedHistory(t)
	p.detail.PendingDetail = p.detail.ReopenFile("other.txt")
	r := runOnPage(t, a, q, p, "file.side", `{"side":"old"}`)
	if r.Status != "completed" || p.Side() != 1 || p.detail.Next().Side != nil || p.detail.Next().Path != "other.txt" {
		t.Fatal("version side changed the detail target", r.Status, r.Error, p.Side(), p.detail.Next())
	}
}

func TestReplacedDetailTargetWithdrawsAVersionSide(t *testing.T) {
	a, p, q := listedHistory(t)
	raw := p.fileBody.Text()
	r := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
	if r.Status != "accepted" || p.detail.Next().Side == nil {
		t.Fatal(r.Status, r.Error)
	}
	p.detail.PendingDetail = p.detail.Retarget(false)
	finishRead(t, q, &p.fileJob)
	if p.Side() != 0 || p.fileBody.Text() != raw || readingValue(p).PendingSide != "" {
		t.Fatal("withdrawn version was installed", p.Side(), p.detail.Next())
	}
}

func TestShallowBoundaryKeepsTheFileToReopen(t *testing.T) {
	a, p, _ := listedHistory(t)
	{
		updatedCommit := p.Commit()
		updatedComparison := p.Comparison()
		updatedCommit.Shallow, updatedComparison.Old = true, ""
		p.installPageState(p.WithCommit(updatedCommit).WithComparison(updatedComparison))
	}
	saved := &savedPage{CurrentPath: "other.txt"}
	p.reopenAt(saved)
	plan, err := a.prepareDetailRead(p, nil)
	if err != nil || plan.Kind != detailShallow {
		t.Fatal(err, plan)
	}
	plan.snapshot, plan.resources = true, a.snapshotReadResources(p.repo.Location())
	a.taskBinding = plan.resources.binding
	defer func() { a.taskBinding = nil }()
	a.beginDetailRead(plan, nil)
	if !plan.installed || p.detail.Phase() != readwait.Idle || p.detail.Next().Path != "other.txt" || p.detail.Next().Reading != saved || p.CurrentPath() != "" || p.Comparison().Old != "" {
		t.Fatal("boundary lost the file to reopen", plan.installed, p.detail.Phase(), p.detail.Next().Path)
	}
}

func TestSelectingAPairWithdrawsARequestedMode(t *testing.T) {
	a, p, q := listedHistory(t)
	if r := a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)); r.Status != "accepted" || p.detail.Next().Mode == nil {
		t.Fatal(r.Status, r.Error)
	}
	r := runOnPage(t, a, q, p, "history.select", `{"mode":"replace","commits":["`+p.timeline.ID(0)+`","`+p.timeline.ID(1)+`"]}`)
	if r.Status != "completed" || p.Mode() != 0 || p.detail.Next().Mode != nil || p.Comparison().Old != p.timeline.ID(1) {
		t.Fatal("mode asked for the old selection was applied", r.Status, r.Error, p.Mode())
	}
}

// A worktree whose restore was canceled or failed is read again when the user
// returns to it. A background return leaves it alone.
func TestReturningToAWorktreeRetriesItsStoppedRestore(t *testing.T) {
	a, home, q := listedHistory(t)
	s := a.current()
	path := linkedNavigationTree(t, s)
	activate := func(to string) cmdexec.Result {
		r := finishHistorySelection(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("worktree.activate", `{"path":"`+to+`"}`)))
		settlePage(t, q, s.current())
		return r
	}
	if r := activate(path); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	saved := capturePage(s.current())
	if r := activate(home.repo.Path); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	cold := newPage(home.repo, saved.Title, "history")
	saved.PageID = cold.ID()
	cold.awaitRestore(&saved)
	cold.primaryJob.Seq++
	cold.beginPrimary(cold.primary.Next(), nil) // Ends at once, as a failed read does.
	s.workPages[path] = cold
	if cold.restoreParked() || !cold.restorePending() {
		t.Fatal("restore is not stopped", cold.primary.Phase())
	}
	if r := activate(path); r.Status != "completed" || s.current() != cold || !primaryPageReady(cold) || cold.CommitID() != saved.Commit {
		t.Fatal("return did not restore the worktree", r.Status, r.Error, cold.primary.Phase())
	}
}

func TestUndoWaitsForAStoppedRestore(t *testing.T) {
	a, p, q := listedHistory(t) // Clearing the filters can be undone.
	if _, reason := a.undoReady(a.current(), false); reason != "" {
		t.Fatal(reason)
	}
	saved := capturePage(p)
	p.awaitRestore(&saved)
	a.maintainPageRestores()
	p.primaryJob.Stop()
	if _, reason := a.undoReady(a.current(), false); reason == "" {
		t.Fatal("undo would read over the saved page")
	}
	if r := runOnPage(t, a, q, p, "history.undo", `{}`); r.Status == "completed" || p.primary.Next().saved == nil {
		t.Fatal("undo replaced the saved page", r.Status)
	}
}

func waitingCopy(t *testing.T, a *App, saved savedPage) *page {
	t.Helper()
	s := a.current()
	dest := newPage(s.repo, saved.Title, saved.Kind)
	saved.PageID = dest.ID()
	dest.awaitRestore(&saved)
	s.pages.Append(dest)
	s.pages.Select(dest)
	return dest
}

// Saved search results follow the same rules as a saved list, but the page
// stays usable: a new search replaces them, and only once it has succeeded.
func TestStoppedSearchRestoreIsKeptUntilASearchSucceeds(t *testing.T) {
	stops := map[string]func(*App, *page){
		"canceled": func(_ *App, p *page) { cancelPageHistoryRead(p) },
		"refused":  func(a *App, _ *page) { a.current().commandEpoch++ },
	}
	for name, stop := range stops {
		for _, next := range []string{"refresh", "search"} {
			t.Run(name+" "+next, func(t *testing.T) {
				a, source, _ := resultSearchFixture(t)
				q := fileSelectionQueue(a)
				saved := capturePage(source)
				p := waitingCopy(t, a, saved)
				reachRestoreStage(t, a, q, p, "list")
				stop(a, p)
				finishRead(t, q, &p.primaryJob)
				a.maintainPageRestores()
				if p.primaryJob.Busy || !p.searchWaiting() || pageSnapshot(p).AppliedSearch != "e" {
					t.Fatal("stopped search lost its target or restarted", p.primaryJob.Busy)
				}
				if next == "refresh" {
					if r := runOnPage(t, a, q, p, "page.refresh", `{}`); r.Status != "completed" || len(p.search.Matches()) != len(source.search.Matches()) || p.searchWaiting() {
						t.Fatal("refresh did not restore the results", r.Status, r.Error, len(p.search.Matches()))
					}
					return
				}
				if r := runOnPage(t, a, q, p, "history.search", `{"kind":"code","query":"((","regexp":true}`); r.Status != "failed" || !p.searchWaiting() || len(p.search.Matches()) != 0 {
					t.Fatal("failed search replaced the saved one", r.Status, r.Error)
				}
				if r := runOnPage(t, a, q, p, "history.search", `{"kind":"code","query":"e","regexp":false}`); r.Status != "completed" || len(p.search.Matches()) == 0 || p.searchWaiting() {
					t.Fatal("new search did not replace the saved one", r.Status, r.Error)
				}
			})
		}
	}
}

func TestSearchReadEndsWithItsTarget(t *testing.T) {
	a, source, _ := resultSearchFixture(t)
	q := fileSelectionQueue(a)
	p := waitingCopy(t, a, capturePage(source))
	reachRestoreStage(t, a, q, p, "list")
	read := p.primaryJob.Seq
	next, _ := p.search.Waiting()
	plan := a.newSearchRead(a.current(), p, &cmdexec.Execution{}, next)
	plan.resources = a.snapshotReadResources(p.repo.Location())
	a.beginSearchRead(plan, nil)
	if plan.generation != 0 || !p.search.Owns(read) {
		t.Fatal("refused search took over", plan.generation)
	}
	p.search = p.search.Awaiting(next)
	finishRead(t, q, &p.primaryJob)
	if len(p.search.Matches()) != 0 || !p.searchWaiting() {
		t.Fatal("search published for a target it no longer owns", len(p.search.Matches()))
	}
}

func comparisonSnapshot(t *testing.T, a *App, p *page, q chan func()) savedPage {
	t.Helper()
	comparison := p.Comparison()
	if comparison.Old == "" {
		t.Fatal("fixture commit has no parent")
	}
	c := newPage(p.repo, "compare", "compare")
	c.installPageState(c.WithComparison(comparison))
	a.current().pages.Append(c)
	a.current().pages.Select(c)
	runOnPage(t, a, q, c, "page.refresh", `{}`)
	if r := runOnPage(t, a, q, c, "file.select", `{"path":"other.txt"}`); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	return capturePage(c)
}

// The place to return to waits only while its file can still be read.
func TestSavedPlaceEndsWithTheRead(t *testing.T) {
	a, home, _, req, _ := cliUIFixture(t)
	q := fileSelectionQueue(a)
	saved := comparisonSnapshot(t, a, home, q)
	readiness := func() string { return cliUIViewFor(t, a, req).Readiness }
	t.Run("nothing changed", func(t *testing.T) {
		saved := saved
		saved.Comparison.Old = saved.Comparison.New
		p := waitingCopy(t, a, saved)
		a.maintainPageRestores()
		if readiness() != "loading" {
			t.Fatal("restore is not reported", readiness())
		}
		settlePage(t, q, p)
		if p.info.Notice() == "" || p.detail.Next().Reading != nil || readingPending(p) || readiness() != "ready" {
			t.Fatal("page still waits for a file it does not have", p.info.Notice(), readiness())
		}
	})
	t.Run("read failed", func(t *testing.T) {
		saved := saved
		saved.Comparison.New = strings.Repeat("1", 40)
		p := waitingCopy(t, a, saved)
		a.maintainPageRestores()
		settlePage(t, q, p)
		if p.detailJob.Err == "" || p.detail.Next().Reading == nil || readiness() != "failed" {
			t.Fatal("failed read is not reported or lost its place", p.detailJob.Err, readiness())
		}
	})
	t.Run("mode changed", func(t *testing.T) {
		p := waitingCopy(t, a, saved)
		a.maintainPageRestores()
		settlePage(t, q, p)
		p.detail.PendingDetail = p.detail.KeepReading(&saved)
		r := a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`))
		if r.Status != "accepted" || p.detail.Next().Reading != nil {
			t.Fatal("another mode returns to the old place", r.Status, r.Error)
		}
		finishHistorySelection(t, a, q, r)
		settlePage(t, q, p)
	})
	t.Run("canceled", func(t *testing.T) {
		p := waitingCopy(t, a, saved)
		reachRestoreStage(t, a, q, p, "detail")
		cancelPageRead(p)
		if readiness() == "ready" {
			t.Fatal("canceled restore is reported as ready")
		}
		if r := runOnPage(t, a, q, p, "page.refresh", `{}`); r.Status != "completed" || p.CurrentPath() != "other.txt" || p.detail.Next().Reading != nil {
			t.Fatal("refresh did not return to the saved file", r.Status, r.Error, p.CurrentPath())
		}
	})
}

func TestCanceledWorktreeFileRestoreCanBeRefreshed(t *testing.T) {
	a, home, q := listedHistory(t)
	saved := comparisonSnapshot(t, a, home, q)
	saved.Mode, saved.CurrentPath, saved.Comparison = 1, "README.md", gitread.Comparison{New: "WORKTREE"}
	p := waitingCopy(t, a, saved)
	a.maintainPageRestores()
	finishRead(t, q, &p.primaryJob)
	if !p.fileJob.Busy {
		t.Fatal("file is not being read", p.primaryJob.Err)
	}
	cancelPageRead(p)
	if r := runOnPage(t, a, q, p, "page.refresh", `{}`); r.Status != "completed" || p.CurrentPath() != "README.md" || !p.hasSource() {
		t.Fatal("refresh did not read the file", r.Status, r.Error, p.fileJob.Err)
	}
}

// A file too large to load only shows a notice. Its place waits for the file
// to be loaded, without the page reporting a read.
func TestLargeFileKeepsItsSavedPlaceUntilLoaded(t *testing.T) {
	for _, kind := range []string{"compare", "working", "history", "history clear"} {
		t.Run(kind, func(t *testing.T) {
			a, home, q := listedHistory(t)
			saved := comparisonSnapshot(t, a, home, q)
			line := strings.Repeat("x", 99) + "\n"
			if err := os.WriteFile(filepath.Join(home.repo.Path, "README.md"), []byte(strings.Repeat(line, gitread.MaxBlob/len(line)+10)), 0600); err != nil {
				t.Fatal(err)
			}
			saved.Kind, saved.Mode, saved.CurrentPath, saved.Comparison = pagekind.Kind(kind), 1, "README.md", gitread.Comparison{New: "WORKTREE"}
			if strings.HasPrefix(kind, "history") {
				cmd := exec.Command("git", "-C", home.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-am", "large")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatal(err, string(out))
				}
				oid, err := exec.Command("git", "-C", home.repo.Path, "rev-parse", "HEAD").Output()
				if err != nil {
					t.Fatal(err)
				}
				a.current().pages.Select(home)
				runOnPage(t, a, q, home, "page.refresh", `{}`)
				runOnPage(t, a, q, home, "history.select", `{"mode":"replace","commits":["`+strings.TrimSpace(string(oid))+`"]}`)
				runOnPage(t, a, q, home, "detail.mode", `{"mode":"tree"}`)
				runOnPage(t, a, q, home, "file.select", `{"path":"README.md"}`)
				saved = capturePage(home)
			}
			if kind == "working" {
				saved.Mode, saved.Scope, saved.Comparison.Scope = 0, "unstaged", "unstaged"
			}
			p := waitingCopy(t, a, saved)
			a.maintainPageRestores()
			settlePage(t, q, p)
			if !p.fileBody.Large() || p.detail.Next().Reading == nil || readingPending(p) {
				t.Fatal("large file still waits or lost its place", p.info.Notice(), p.fileJob.Err, p.detail)
			}
			if strings.HasPrefix(kind, "history") {
				args := `{"mode":"replace","commits":["` + p.CommitID() + `"]}`
				if kind == "history clear" {
					args = `{"mode":"clear"}`
				}
				// Neither reads a detail again, so nothing starts to wait.
				if r := runOnPage(t, a, q, p, "history.select", args); r.Status != "completed" || p.detail.Next().Reading == nil || readingPending(p) || !contextPageReady(p) {
					t.Fatal("selecting without a read starts to wait", r.Status, r.Error)
				}
				if kind == "history clear" {
					return
				}
			}
			if r := runOnPage(t, a, q, p, "file.load", `{}`); r.Status != "completed" || p.fileBody.Large() || p.detail.Next().Reading != nil {
				t.Fatal("loaded file did not use the saved place", r.Status, r.Error)
			}
		})
	}
}

func TestSettledFileEndsOnlyItsOwnWait(t *testing.T) {
	saved, mode := &savedPage{CurrentPath: "a.txt"}, 1
	for name, c := range map[string]struct {
		next    detailTarget
		stopped bool
		reading bool
		settles bool
	}{
		"parked file":     {next: detailTarget{Path: "a.txt", Reading: saved}, settles: true},
		"stopped file":    {next: detailTarget{Path: "a.txt", Reading: saved}, stopped: true, settles: true},
		"running detail":  {next: detailTarget{Path: "a.txt", Reading: saved}, reading: true},
		"selected commit": {next: detailTarget{Selected: true, Reading: saved}, stopped: true},
		"requested mode":  {next: detailTarget{Mode: &mode, Reading: saved}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPage(&gitread.Repo{}, "", "compare")
			p.detail.PendingDetail = p.detail.Park(c.next)
			if c.stopped || c.reading {
				p.detail.PendingDetail = p.detail.Begin(c.next, 1)
			}
			if c.stopped {
				p.detail.PendingDetail = p.detail.Stop(1)
			}
			p.detail.PendingDetail = p.detail.SettleFile()
			want := c.next
			if c.settles {
				want = detailTarget{Reading: saved}
			}
			if p.detail.Next() != want || (p.detail.Phase() == readwait.Idle) != c.settles || p.detail.PlacePending() == c.settles || contextPageReady(p) && !c.settles {
				t.Fatal("unexpected wait", p.detail.Phase(), p.detail.Next())
			}
		})
	}
}

func TestOnlyANewSelectionMakesAShownDetailWait(t *testing.T) {
	p := newPage(&gitread.Repo{}, "", "history")
	p.detail.PendingDetail = p.detail.Retarget(false)
	if p.detail.Pending() {
		t.Fatal("a shown detail started to wait")
	}
	p.detail.PendingDetail = p.detail.Retarget(true)
	if !p.detail.Pending() || !p.detail.Next().Selected {
		t.Fatal("a new selection does not wait", p.detail.Next())
	}
}
