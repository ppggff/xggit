package app

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"

	"github.com/egoist/mygo/ui"
)

func TestHistoryLocateMembershipAcrossFolds(t *testing.T) {
	scope := []string{"a", "b", "c", "d", "e"}
	var saved []historyrow.Document
	for _, ids := range []string{"", "c", "ad", "bce", "abcd", "bcde", "abcde"} {
		var hits []string
		for _, id := range scope {
			if strings.Contains(ids, id) {
				hits = append(hits, id)
			}
		}
		members, exclude, err := history.Membership(t.Context(), scope, hits)
		if err != nil || len(members) != min(len(hits), len(scope)-len(hits)) {
			t.Fatalf("%q: unexpected membership size %d: %v", ids, len(members), err)
		}
		doc := historyrow.Document{}.WithLocate(members, exclude, nil)
		saved = append(saved, doc)
		// Visible rows can be dropped, reordered and reintroduced without
		// rebuilding the scan. Membership must follow their original OIDs.
		for _, id := range []string{"e", "c", "a", "d", "c", "b"} {
			if doc.Highlight(id) != strings.Contains(ids, id) {
				t.Fatalf("%q: wrong result for %q", ids, id)
			}
		}
	}
	if saved[0].Highlight("a") || !saved[1].Highlight("c") || saved[1].Highlight("a") {
		t.Fatal("a later query changed a previously published document")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := history.Membership(ctx, scope, scope[:4]); err != context.Canceled {
		t.Fatal("canceled membership was published", err)
	}
}

func TestHistoryFilterInterruptedSingleRetry(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.filterRunning = true
	p.queries = history.RestoreQueries(&QueryFailure{Kind: "history", Status: "interrupted", Error: "context canceled", Query: p.timeline.Query()}, nil)
	p.primaryJob.Err = "context canceled"
	var v historyview.Values
	tt := ui.NewTester(func(c *ui.Context) { v = a.projectHistory(c, a.current(), p).model.Values() }, 1100, 400)
	tt.Frame()
	if v.JobError != "" || len(v.JobControls) != 0 || v.Progress != "已取消" || v.ProgressAction.Key == "" || strings.Contains(v.ProgressAction.Tooltip, "context canceled") {
		t.Fatalf("duplicate cancellation: %q %+v %q %+v", v.JobError, v.JobControls, v.Progress, v.ProgressAction)
	}
	failure := p.queries.Failed()
	failure.Status, failure.Error = "failed", "real failure"
	p.queries = history.RestoreQueries(failure, nil)
	tt.Frame()
	if v.Progress != "筛选失败" || !strings.Contains(v.ProgressAction.Tooltip, "real failure") || len(v.JobControls) > 0 {
		t.Fatalf("failure retry %q %v", v.JobError, v.ProgressAction)
	}
}

func TestHistoryLocateMembershipAndPausedPreview(t *testing.T) {
	a, _, wait := readingFixture(t)
	repo := t.TempDir()
	if b, err := exec.Command("git", "-C", repo, "init", "-qb", "summaries").CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	importSummaryHistory(t, repo, 2100)
	a.prefs.HistoryBatch = 200
	a.prefs.AutoHistoryLimit = 100000
	readRun(t, a, wait, "repo.open", sourceExample{Path: repo})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	s.suspension = history.Suspended(true)
	if p.timeline.Len() != 2100 || !p.timeline.Commits()[2000].SummaryOnly {
		t.Fatal("need compact history")
	}
	original := p.CommitID()
	q := make(chan func(), 50)
	a.uiPost = func(fn func()) { q <- fn }
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c); frame = a.projectHistory(c, s, p) }, 1000, 500)
	settle := func() {
		t.Helper()
		deadline := time.After(5 * time.Second)
		// During the scan even the large-history preview must progress solely
		// on owner callbacks. Render once afterwards to check highlighting.
		for p.historyLocate().Status == "running" {
			select {
			case fn := <-q:
				fn()
			case <-deadline:
				t.Fatal("locate timeout", p.scan.tracking.Pending())
			}
		}
		tt.Frame()
		if p.historyLocate().Status != "complete" {
			t.Fatal("scan failure", p.scan.tracking.Failure())
		}
	}
	run := func(args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, "history.find", args); settle() }
	t.Run("excluded", func(t *testing.T) {
		run(historyMenuInput{Mode: "expression", Query: cmdexec.Text("(/message Summary OR /author Example) AND NOT (/hash " + p.timeline.ID(1) + ")")})
		keep, skip := frame.model.Row(0), frame.model.Row(1)
		if p.scan.tracking.Result().Len() != 2099 || len(keep.SubjectMatches) == 0 || len(skip.SubjectMatches)+len(skip.AuthorMatches)+len(skip.HashMatches) > 0 || skip.FindPreview != "" {
			t.Fatalf("incorrect hit decorations: hits %d keep %v excluded %v %v", p.scan.tracking.Result().Len(), keep.SubjectMatches, skip.SubjectMatches, skip.AuthorMatches)
		}
		run(historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message Summary AND /author nobody")})
		if len(frame.model.Row(0).SubjectMatches) != 0 {
			t.Fatal("highlighted empty intersection")
		}
	})
	t.Run("rapid movement", func(t *testing.T) {
		run(historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message only-in-body-0100 OR /message only-in-body-0101 OR /message only-in-body-2099")})
		if !frame.model.Row(1).BodyMatch {
			t.Fatal("initial viewport lost body preview")
		}
		initial := p.scan.tracking.Result()
		readRun(t, a, wait, "history.find", historyMenuInput{Direction: "previous"})
		if !p.scan.task.Busy || p.scan.tracking.Pending() != p.timeline.ID(2000) {
			t.Fatal("expected a pending preview", p.scan.tracking.Pending())
		}
		select {
		case late := <-q:
			readRun(t, a, wait, "history.find", historyMenuInput{Direction: "previous"})
			late()
		case <-time.After(4 * time.Second):
			t.Fatal("preview timeout")
		}
		settle()
		if p.timeline.Find().Current != p.timeline.ID(1999) || !frame.model.Row(1999).BodyMatch || frame.model.Row(2000).BodyMatch {
			t.Fatal("stale preview published")
		}
		if initial.HasPreview(p.timeline.ID(1999)) || initial == p.scan.tracking.Result() || !initial.SharesIDs(p.scan.tracking.Result()) {
			t.Fatal("loading a preview changed an earlier snapshot or copied the Git order")
		}
	})

	t.Run("queued direction", func(t *testing.T) {
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message only-in-body-0101")})
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "step", Direction: "next"})
		settle()
		if p.timeline.Find().Current != p.timeline.ID(1999) || !frame.model.Row(1999).BodyMatch {
			t.Fatal("pending preview lost")
		}
	})
	t.Run("body", func(t *testing.T) {
		run(historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message only-in-body-0100")})
		run(historyMenuInput{Direction: "next"})
		row := frame.model.Row(2000)
		if p.timeline.Find().Current != row.OID || p.historyRevealIndex != 2000 || !row.BodyMatch || !strings.Contains(row.FindPreview, "only-in-body-0100") || !s.suspension.Paused() || p.enrich.state.Progress().Done != 0 || p.CommitID() != original || !p.timeline.Commits()[2000].SummaryOnly {
			t.Fatal("missing targeted preview", row.FindPreview, row.BodyMatch, p.scan.tracking.Pending(), p.enrich.state.Progress().Done)
		}
		run(historyMenuInput{Mode: "clear"})
		if frame.model.Row(2000).FindPreview != "" {
			t.Fatal("leaked preview")
		}
	})
}

func TestHistoryLocateWakeOwnership(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	other := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	q := make(chan func(), 32)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	wait = waitReadQueue(a, q, t)
	find := func(text string) {
		t.Helper()
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text(text)})
		if a.historyWake == nil {
			t.Fatal("missing debounce")
		}
	}
	queued := func() func() {
		t.Helper()
		select {
		case fn := <-q:
			return fn
		case <-time.After(4 * time.Second):
			t.Fatal("no owner callback")
			return nil
		}
	}
	find("First")
	stale := queued()
	find("Second")
	wake := a.historyWake
	stale()
	if a.historyWake != wake || p.scan.task.Busy {
		t.Fatal("stale timer consumed new query")
	}
	old := queued()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
	old()
	if a.historyWake != nil || p.scan.task.Busy {
		t.Fatal("inactive page started a scan")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	for p.historyLocate().Status == "running" {
		queued()()
	}
	if p.scan.tracking.Result().Len() != 1 || p.scan.tracking.Result().ID(0) != p.timeline.ID(0) || a.historyWake != nil {
		t.Fatal("return lost active query", p.scan.tracking.Result().IDs())
	}
	find("First")
	canceled := queued()
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "cancel"})
	canceled()
	if a.historyWake != nil || p.scan.task.Busy || p.historyLocate().Status != "canceled" {
		t.Fatal("canceled query restarted")
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "retry"})
	expired := queued()
	// Model a frame beating a queued wake. Both must share a single task.
	p.scan.tracking = p.scan.tracking.WithDeadline(time.Time{})
	a.reconcileHistoryScan()
	generation := p.scan.task.Seq
	expired()
	if !p.scan.task.Busy || generation != p.scan.task.Seq || a.historyWake != nil {
		t.Fatal("duplicate dispatch")
	}
	queued()()
	if p.historyLocate().Status != "complete" || p.scan.tracking.Result().Len() != 1 {
		t.Fatal("retry lost result")
	}
}

func TestHistoryLocateRestoreReplacesPendingWake(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	q := make(chan func(), 10)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("First")})
	readRun(t, a, wait, "history.find", historyMenuInput{Direction: "previous"})
	if p.scan.tracking.Step() != "previous" {
		t.Fatal("expected a queued jump before installation")
	}
	reveal := p.historyRevealSerial
	old := a.historyWake
	saved := captureInputs(p)
	saved.Find.Query = "Second"
	commands := a.commands.Len()
	applyInputs(p, saved)
	a.reconcileHistoryScan()
	if old == nil || a.historyWake == nil || a.historyWake == old || p.scan.tracking.Step() != "" || p.scan.tracking.Pending() != "" {
		t.Fatal("restored query inherited an obsolete timer or movement")
	}
	deadline := time.After(4 * time.Second)
	for p.historyLocate().Status == "running" {
		select {
		case f := <-q:
			f()
		case <-deadline:
			t.Fatal("restored query stalled")
		}
	}
	if a.commands.Len() != commands || p.scan.tracking.Result().Len() != 1 || p.scan.tracking.Result().ID(0) != p.timeline.ID(0) ||
		p.historyRevealSerial != reveal || p.timeline.Find().Current != "" {
		t.Fatal("restore replayed or searched stale input", p.scan.tracking.Result().IDs())
	}
}

func TestCanceledLocateSurvivesHistoryReads(t *testing.T) {
	for _, mode := range []string{"next", "refresh", "filter-failure", "filter-cancel", "filter-success"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := historyLoadFixture(t)
			q := make(chan func(), 64)
			a.uiPost = func(fn func()) { q <- fn }
			wait := waitReadQueue(a, q, t)
			t.Cleanup(a.stopHistoryWake)
			readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message More")})
			readRun(t, a, wait, "history.find", historyMenuInput{Mode: "cancel"})
			term := p.timeline.Find().Pinned
			switch mode {
			case "next":
				readRun(t, a, wait, "history.load", historyMenuInput{Mode: "next"})
			case "refresh":
				readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			case "filter-failure":
				got := wait(a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"[","kind":"message","regexp":true}`)))
				if got.Status != "failed" || p.historyFilter().Status != "failed" {
					t.Fatal(got.Status, got.Error)
				}
			case "filter-cancel":
				got := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"First","kind":"message"}`))
				if got.Status != "accepted" || !p.primaryJob.Busy {
					t.Fatal(got.Status, got.Error)
				}
				readRun(t, a, wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageHistorySlot]))
				if p.historyFilter().Status != "canceled" {
					t.Fatal(p.historyFilter().Status)
				}
			case "filter-success":
				readRun(t, a, wait, "history.search", historyMenuInput{Mode: "set", Query: cmdexec.Text("/message First")})
			}
			if p.historyLocate().Status != "canceled" || !historySearchState(a.current(), p).Stopped || p.timeline.Find().Pinned != term || a.historyWake != nil || p.scan.task.Busy || p.scan.tracking.Result() != nil || p.scan.tracking.Indexed() {
				t.Fatalf("canceled locate restarted or retained old index: status=%s wake=%t", p.historyLocate().Status, a.historyWake != nil)
			}
			want := 5
			if mode == "filter-success" {
				want = 0
			}
			if mode == "refresh" {
				readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message First")})
				want = 1
			} else {
				readRun(t, a, wait, "history.find", historyMenuInput{Mode: "retry"})
			}
			deadline := time.After(5 * time.Second)
			for p.historyLocate().Status == "running" {
				select {
				case fn := <-q:
					fn()
				case <-deadline:
					t.Fatal("retry stalled")
				}
			}
			if p.historyLocate().Status != "complete" || p.scan.tracking.Result().Len() != want {
				t.Fatal(p.historyLocate().Status, p.scan.tracking.Result().Len(), want)
			}
		})
	}
}

func TestCanceledLocateDisablesNavigation(t *testing.T) {
	a, p, wait := readingFixture(t)
	t.Cleanup(a.stopHistoryWake)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("Reading Fixture")})
	var view historyview.Values
	tt := ui.NewTester(func(c *ui.Context) { view = a.projectHistory(c, a.current(), p).model.Values() }, 1000, 500)
	check := func(canceled bool) {
		t.Helper()
		tt.Frame()
		if len(view.Navigation) == 0 || view.Navigation[0].Disabled != canceled || view.Search.Disabled != canceled {
			t.Fatalf("canceled=%t, control state: %+v %+v", canceled, view.Navigation, view.Search)
		}
		bound := 0
		for _, b := range a.shortcutFrame().entries {
			if b.Command == "history.find" {
				bound++
			}
		}
		if canceled && (bound != 0 || view.Progress != "已取消" || view.ProgressAction.Disabled || view.ProgressAction.Key == "") || !canceled && bound != 2 {
			t.Fatal("unexpected shortcut or retry state", bound, view.Progress, view.ProgressAction)
		}
	}
	check(false)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "cancel"})
	check(true)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("First")})
	check(false)
}

func TestInvalidLocateDropsQueuedJump(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	q := make(chan func(), 16)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("/author Reading")})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "step", Direction: "next"})
	if p.scan.tracking.Step() == "" {
		t.Fatal("expected queued jump")
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Query: cmdexec.Text("/author Reading AND (")})
	serial := p.historyRevealSerial
	deadline := time.After(4 * time.Second)
	for p.scan.tracking.Result() == nil {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("previous scan stalled")
		}
	}
	if p.historyLocate().Status != "invalid" || p.scan.tracking.Step() != "" || p.scan.tracking.Pending() != "" || p.timeline.Find().Current != "" || p.historyRevealSerial != serial || p.scan.tracking.Result().Len() != 2 {
		t.Fatal("invalid draft inherited queued jump", p.timeline.Find(), p.scan.tracking.Step(), p.historyRevealSerial, serial)
	}
}

func TestInvalidLocateDiscardsLateWindow(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	q := make(chan func(), 16)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("/message First")})
	deadline := time.After(5 * time.Second)
	for p.scan.tracking.Result() == nil {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("initial scan stalled")
		}
	}
	if p.scan.tracking.Result() == nil || p.scan.tracking.Result().Len() != 1 {
		t.Fatal("expected one Git match")
	}
	if _, visible := historyProjection(p).Index().Lookup(p.scan.tracking.Result().ID(0)); visible {
		t.Fatal("expected hit outside loaded window")
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Direction: "next"})
	if !p.scan.task.Busy || p.scan.tracking.Pending() == "" {
		t.Fatal("missing pending target")
	}
	var deliver func()
	select {
	case deliver = <-q:
	case <-deadline:
		t.Fatal("target read stalled")
	}
	before, serial := p.timeline.ReadingRowsToken(p.commandInstance), p.historyRevealSerial
	readRun(t, a, wait, "history.find", historyMenuInput{Query: cmdexec.Text("/message First OR")})
	deliver()
	if p.historyLocate().Status != "invalid" || p.scan.tracking.Pending() != "" || p.scan.task.Busy || p.historyRevealSerial != serial || p.timeline.ReadingRowsToken(p.commandInstance) != before {
		t.Fatal("late target replaced the window")
	}
}
