package app

import (
	"errors"
	"reflect"
	"testing"
	"xggit/internal/gitread"
)

func TestSlotWaitFollowsOnlyItsOwnRead(t *testing.T) {
	var w slotWait[string]
	if w.owns(0) || w.reading(0) {
		t.Fatal("an empty slot owns a read that never started")
	}
	w.begin("a", 1)
	w.stop(1)
	if next, waiting := w.waiting(); next != "a" || !waiting || w.reading(1) || !w.owns(1) {
		t.Fatal("a stopped read lost its target or its late receipt", w)
	}
	w.begin("b", 2)
	w.stop(1)
	w.drop(1)
	if !w.reading(2) || w.owns(1) || w.next != "b" {
		t.Fatal("an old read ended the current one", w)
	}
	w.drop(2)
	if next, waiting := w.waiting(); next != "" || waiting || !w.owns(2) {
		t.Fatal("a dropped read kept its target or lost its late receipt", w)
	}
	w.begin("c", 3)
	w.park("d")
	if w.owns(3) || w.phase != slotParked || w.next != "d" {
		t.Fatal("a replaced target still accepts its read", w)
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
	if len(p.commits) != 2 {
		t.Fatal("fixture list is incomplete", len(p.commits))
	}
	return a, p, q
}

func runOnPage(t *testing.T, a *App, q chan func(), p *page, id, args string) UICommandResult {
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
	saved.PageID = dest.id
	dest.awaitRestore(&saved)
	s := a.current()
	s.pages.Append(dest)
	s.pages.Select(dest)
	return dest
}

func settlePage(t *testing.T, q chan func(), p *page) {
	t.Helper()
	for p.historyJob.busy || p.detailJob.busy || p.fileJob.busy || p.statsJob.busy {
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
		case p.detailJob.busy:
			at = "detail"
		case p.listTarget() != nil && p.historyJob.busy:
			at = "list"
		case p.restoring() && p.historyJob.busy:
			at = "identity"
		}
		if at == stage {
			return
		}
		if at == "" {
			t.Fatal("restore ended before", stage, p.historyJob.err, p.detailJob.err)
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
			want := *p.primary.next.saved
			reachRestoreStage(t, a, q, p, stage)
			if r := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`)); r.Status != "completed" {
				t.Fatal(r.Status, r.Error)
			}
			if p.historyJob.busy || p.detailJob.busy || p.primary.phase == slotReading || p.detail.phase == slotReading {
				t.Fatal("canceled read still runs", p.primary.phase, p.detail.phase)
			}
			history, detail := p.historyJob.seq, p.detailJob.seq
			a.maintainPageRestores()
			if p.historyJob.seq != history || p.detailJob.seq != detail || p.restoreParked() {
				t.Fatal("canceled restore started again")
			}
			if stage != "detail" {
				if got := p.primary.next.saved; got == nil || got.Commit != want.Commit || got.CurrentPath != want.CurrentPath || p.primary.phase != slotStopped || primaryPageReady(p) {
					t.Fatal("saved target lost", got)
				}
			} else if p.detail.next.path != want.CurrentPath {
				t.Fatal("file to reopen lost", p.detail.next.path)
			}
			// Canceling a detail asks for a new selection, so only then is the
			// commit no longer part of the saved page.
			if got := pageSnapshot(p); stage != "detail" && (got.Commit != want.Commit || got.CurrentPath != want.CurrentPath) || got.Inputs == nil || got.Inputs.Text != "draft" {
				t.Fatal("page is not saved as it was", got.Commit, got.CurrentPath, got.Inputs)
			}
			r := runOnPage(t, a, q, p, "page.refresh", `{}`)
			if r.Status != "completed" || p.commit.OID != want.Commit || p.currentPath != "other.txt" || !primaryPageReady(p) || p.queryText != "draft" {
				t.Fatal("retry did not restore the page", r.Status, r.Error, p.commit.OID, p.currentPath, p.queryText)
			}
			if p.primary.phase != slotIdle || p.detail.phase != slotIdle {
				t.Fatal("a shown page still waits", p.primary.phase, p.detail.phase)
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
		"read stopped":  {func(p *page) { p.detail.stop(p.detail.read) }, true},
		"target parked": {func(p *page) { p.retargetDetail(p.detail.next.selected) }, false},
		"newer read":    {func(p *page) { p.detail.begin(p.detail.next, p.detail.read+1) }, false},
		"list replaced": {stopHistoryDetailReads, false},
		"page awaited":  {func(p *page) { saved := capturePage(p); p.awaitRestore(&saved) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			plan, result := snapshotDetailCandidateForTest(t, a, p)
			tc.change(p)
			plan.job.seq = plan.generation // Leave the slot as the only thing that knows.
			body := p.body
			if installed := a.installSnapshotDetailResult(plan, result); installed != tc.keep || (p.body != body) != tc.keep {
				t.Fatal("wrong detail result shown", installed)
			}
		})
	}
}

// Selecting while the list and the detail are read leaves one consistent
// target, whichever result arrives last.
func TestHistoryLateDetailNeverReplacesANewSelection(t *testing.T) {
	a, p, q := listedHistory(t)
	newest, older := p.commits[0].OID, p.commits[1].OID
	choose := func(id string) UICommandResult {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.select", `{"mode":"replace","commits":["`+id+`"]}`))
		if r.Status != "accepted" {
			t.Fatal(r.Status, r.Error)
		}
		return r
	}
	choose(older)
	first := p.detail.read
	late := <-q // The first result is ready but not delivered.
	last := choose(newest)
	if p.detail.owns(first) || !p.detail.reading(p.detailJob.seq) || !p.detail.next.selected {
		t.Fatal("new selection does not own the detail read")
	}
	late()
	if p.commit.OID != newest || !p.detail.reading(p.detailJob.seq) {
		t.Fatal("late detail replaced the new selection", p.commit.OID)
	}
	if r := finishHistorySelection(t, a, q, last); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	settlePage(t, q, p)
	if p.commit.OID != newest || !detailMatchesSnapshot(p) || p.detail.phase != slotIdle {
		t.Fatal("selection not shown", p.commit.OID, p.detail.phase)
	}
}

// Both slots leave the reading phase when a read fails, with or without a
// result to publish.
func TestFailedReadsEndTheirSlots(t *testing.T) {
	a, p, q := listedHistory(t)
	commits, detail := p.commits, p.detail.shown
	r := runOnPage(t, a, q, p, "history.search", `{"query":"((","kind":"message","regexp":true}`)
	if r.Status != "failed" || p.primary.phase != slotIdle || !reflect.DeepEqual(p.commits, commits) || p.detail.shown != detail {
		t.Fatal("failed search left its read or changed the list", r.Status, p.primary.phase)
	}
	p.reopenFile("other.txt")
	plan, err := a.prepareDetailRead(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan.snapshot, plan.resources = true, taskResources{err: errors.New("no binding")}
	a.beginDetailRead(plan, nil)
	settlePage(t, q, p)
	if p.detail.phase != slotStopped || p.detail.next.path != "other.txt" || p.detail.shown != detail {
		t.Fatal("detail that could not start still reads", p.detail.phase, p.detail.next.path)
	}
}

// A list that could not be rebuilt keeps its saved target. Changes in the
// repository must neither read over it nor try again on every frame.
func TestExternalChangeLeavesAnUnfinishedListAlone(t *testing.T) {
	a, source, q := listedHistory(t)
	p := waitingHistoryCopy(t, a, source, q)
	reachRestoreStage(t, a, q, p, "list")
	p.historyJob.stop()
	saved := p.listTarget()
	if saved == nil || p.primary.phase != slotStopped {
		t.Fatal("list target lost", p.primary.phase)
	}
	p.externalDirty = true
	seq := p.historyJob.seq
	a.maintainExternalReads()
	if p.historyJob.seq != seq || p.listTarget() != saved {
		t.Fatal("external change read over a saved list")
	}
	r := runOnPage(t, a, q, p, "page.refresh", `{}`)
	if r.Status != "completed" || p.commit.OID != saved.Commit || p.currentPath != saved.CurrentPath {
		t.Fatal("retry did not restore the list", r.Status, r.Error, p.commit.OID, p.currentPath)
	}
}

func TestPrimaryReadThatDidNotStartKeepsWaiting(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	saved := &savedPage{Kind: "history", Path: "/repo", CurrentPath: "file.go"}
	p.awaitRestore(saved)
	p.historyJob.seq++
	p.beginPrimary(p.primary.next, nil) // The job ended before it could run.
	if p.primary.phase != slotStopped || p.restoreSnapshot() != saved || p.restoreLocation() != "/repo" {
		t.Fatal("saved page lost", p.primary.phase)
	}
	p.primary.clear()
	p.historyJob.seq++
	p.beginPrimary(primaryTarget{}, nil)
	if p.primary.phase != slotIdle || p.restoreUnfinished() {
		t.Fatal("an ordinary read left a target behind", p.primary.phase)
	}
}

// finishRead delivers posted results until the job has ended.
func finishRead(t *testing.T, q chan func(), j *job) {
	t.Helper()
	for seq := j.seq; j.busy && j.seq == seq; {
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
			next := p.primary.next
			p.primary.park(next)
			finishRead(t, q, &p.historyJob)
			if p.primary.next != next || p.primary.phase != slotParked || p.primaryReady || len(p.commits) != 0 {
				t.Fatal("read published for a target it no longer owns", p.primary.phase, len(p.commits))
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
				if p.detail.phase != slotStopped || p.detail.next.path != "other.txt" {
					t.Fatal("refused detail still reads", p.detail.phase, p.detail.next.path)
				}
				return
			}
			finishRead(t, q, &p.historyJob)
			if p.primary.phase != slotStopped || p.primary.next.saved == nil {
				t.Fatal("refused restore still reads", p.primary.phase)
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
	if err := a.beginPageRestore(&uiCommandExecution{}, nil, s, p, a.snapshotReadResources(p.repo.Location())); err != nil || p.primary != identity {
		t.Fatal("refused restore took over", err, p.primary.phase)
	}
	reachRestoreStage(t, a, q, p, "list")
	saved, read := p.listTarget(), p.primary.read
	list := &historyReadPlan{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: &uiCommandExecution{}, resources: a.snapshotReadResources(p.repo.Location())}
	a.beginHistoryRead(list, nil)
	if list.generation != 0 || p.listTarget() != saved || !p.primary.reading(read) {
		t.Fatal("refused list read took over", list.generation, p.primary.phase)
	}
	reachRestoreStage(t, a, q, p, "detail")
	detail, err := a.prepareDetailRead(source, nil)
	if err != nil {
		t.Fatal(err)
	}
	detail.page, detail.job, detail.execution, detail.resources = p, &p.detailJob, &uiCommandExecution{}, list.resources
	read = p.detail.read
	a.beginDetailRead(detail, nil)
	if detail.generation != 0 || !p.detail.reading(read) {
		t.Fatal("refused detail read took over", detail.generation, p.detail.phase)
	}
	settlePage(t, q, p)
	if p.commit.OID != saved.Commit || p.currentPath != saved.CurrentPath {
		t.Fatal("running restore did not finish", p.commit.OID, p.currentPath)
	}
}

func TestVersionSideReadLeavesTheDetailTarget(t *testing.T) {
	a, p, q := listedHistory(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
	if r.Status != "accepted" || !p.fileJob.busy {
		t.Fatal(r.Status, r.Error)
	}
	p.detail.begin(detailTarget{path: "other.txt"}, 99)
	if r = finishHistorySelection(t, a, q, r); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	if !p.detail.reading(99) || p.detail.next.path != "other.txt" {
		t.Fatal("version side ended the detail read", p.detail.phase, p.detail.next)
	}
}

func TestShallowBoundaryKeepsTheFileToReopen(t *testing.T) {
	a, p, _ := listedHistory(t)
	p.commit.Shallow, p.comparison.Old = true, ""
	p.reopenFile("other.txt")
	plan, err := a.prepareDetailRead(p, nil)
	if err != nil || plan.kind != detailShallow {
		t.Fatal(err, plan)
	}
	plan.snapshot, plan.resources = true, a.snapshotReadResources(p.repo.Location())
	a.taskBinding = plan.resources.binding
	defer func() { a.taskBinding = nil }()
	a.beginDetailRead(plan, nil)
	if !plan.installed || p.detail.phase != slotIdle || p.detail.next.path != "other.txt" || p.currentPath != "" {
		t.Fatal("boundary lost the file to reopen", plan.installed, p.detail.phase, p.detail.next.path)
	}
}

func TestSelectingAPairWithdrawsARequestedMode(t *testing.T) {
	a, p, q := listedHistory(t)
	if r := a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)); r.Status != "accepted" || p.detail.next.mode == nil {
		t.Fatal(r.Status, r.Error)
	}
	r := runOnPage(t, a, q, p, "history.select", `{"mode":"replace","commits":["`+p.commits[0].OID+`","`+p.commits[1].OID+`"]}`)
	if r.Status != "completed" || p.mode != 0 || p.detail.next.mode != nil || p.comparison.Old != p.commits[1].OID {
		t.Fatal("mode asked for the old selection was applied", r.Status, r.Error, p.mode)
	}
}

// A worktree whose restore was canceled or failed is read again when the user
// returns to it. A background return leaves it alone.
func TestReturningToAWorktreeRetriesItsStoppedRestore(t *testing.T) {
	a, home, q := listedHistory(t)
	s := a.current()
	path := linkedNavigationTree(t, s)
	activate := func(to string) UICommandResult {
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
	saved.PageID = cold.id
	cold.awaitRestore(&saved)
	cold.historyJob.seq++
	cold.beginPrimary(cold.primary.next, nil) // Ends at once, as a failed read does.
	s.workPages[path] = cold
	if cold.restoreParked() || !cold.restorePending() {
		t.Fatal("restore is not stopped", cold.primary.phase)
	}
	if r := activate(path); r.Status != "completed" || s.current() != cold || !primaryPageReady(cold) || cold.commit.OID != saved.Commit {
		t.Fatal("return did not restore the worktree", r.Status, r.Error, cold.primary.phase)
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
	p.historyJob.stop()
	if _, reason := a.undoReady(a.current(), false); reason == "" {
		t.Fatal("undo would read over the saved page")
	}
	if r := runOnPage(t, a, q, p, "history.undo", `{}`); r.Status == "completed" || p.primary.next.saved == nil {
		t.Fatal("undo replaced the saved page", r.Status)
	}
}
