package app

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historyview"
)

func TestHistoryFilterInterruptedSingleRetry(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.filterRunning = true
	p.failedQuery = &QueryFailure{Kind: "history", Status: "interrupted", Error: "context canceled", Query: p.query}
	p.historyJob.err = "context canceled"
	var v historyview.Values
	tt := ui.NewTester(func(c *ui.Context) { v = a.projectHistory(c, a.current(), p).model.Values() }, 1100, 400)
	tt.Frame()
	if v.JobError != "" || len(v.JobControls) != 0 || v.Progress != "已取消" || v.ProgressAction.Key == "" || strings.Contains(v.ProgressAction.Tooltip, "context canceled") {
		t.Fatalf("duplicate cancellation: %q %+v %q %+v", v.JobError, v.JobControls, v.Progress, v.ProgressAction)
	}
	p.failedQuery.Status = "failed"
	p.failedQuery.Error = "real failure"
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
	readRun(t, a, wait, "repo.open", uiCommandArgs{Path: repo})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	s.enrichmentPaused = true
	if len(p.commits) != 2100 || !p.commits[2000].SummaryOnly {
		t.Fatal("need compact history")
	}
	original := p.commit.OID
	q := make(chan func(), 50)
	a.uiPost = func(fn func()) { q <- fn }
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c); frame = a.projectHistory(c, s, p) }, 1000, 500)
	settle := func() {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			tt.Frame()
			if cliLocateStatus(p) != "running" {
				break
			}
			if !p.scan.due.IsZero() && !p.scan.task.busy && !p.scan.ready {
				p.scan.due = time.Time{}
				continue
			}
			select {
			case fn := <-q:
				fn()
			case <-deadline:
				t.Fatal("locate timeout", p.scan.pending)
			}
		}
		if cliLocateStatus(p) != "complete" {
			t.Fatal("scan failure", p.scan.failure)
		}
	}
	run := func(args uiCommandArgs) { t.Helper(); readRun(t, a, wait, "history.find", args); settle() }
	t.Run("excluded", func(t *testing.T) {
		run(uiCommandArgs{Mode: "expression", Query: uiText("(/message Summary OR /author Example) AND NOT (/hash " + p.commits[1].OID + ")")})
		keep, skip := frame.model.Row(0), frame.model.Row(1)
		if len(p.scan.hits) != 2099 || len(keep.SubjectMatches) == 0 || len(skip.SubjectMatches)+len(skip.AuthorMatches)+len(skip.HashMatches) > 0 || skip.FindPreview != "" {
			t.Fatalf("incorrect hit decorations: hits %d keep %v excluded %v %v", len(p.scan.hits), keep.SubjectMatches, skip.SubjectMatches, skip.AuthorMatches)
		}
		run(uiCommandArgs{Mode: "expression", Query: uiText("/message Summary AND /author nobody")})
		if len(frame.model.Row(0).SubjectMatches) != 0 {
			t.Fatal("highlighted empty intersection")
		}
	})
	t.Run("rapid movement", func(t *testing.T) {
		run(uiCommandArgs{Mode: "expression", Query: uiText("/message only-in-body-0100 OR /message only-in-body-0101 OR /message only-in-body-2099")})
		if !frame.model.Row(1).BodyMatch {
			t.Fatal("initial viewport lost body preview")
		}
		readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "previous"})
		tt.Frame()
		if !p.scan.task.busy || p.scan.pending != p.commits[2000].OID {
			t.Fatal("expected a pending preview", p.scan.pending)
		}
		select {
		case late := <-q:
			readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "previous"})
			late()
		case <-time.After(4 * time.Second):
			t.Fatal("preview timeout")
		}
		settle()
		if p.historyFind.Current != p.commits[1999].OID || !frame.model.Row(1999).BodyMatch || frame.model.Row(2000).BodyMatch {
			t.Fatal("stale preview published")
		}
	})

	t.Run("body", func(t *testing.T) {
		run(uiCommandArgs{Mode: "expression", Query: uiText("/message only-in-body-0100")})
		run(uiCommandArgs{Direction: "next"})
		row := frame.model.Row(2000)
		if p.historyFind.Current != row.OID || p.historyRevealIndex != 2000 || !row.BodyMatch || !strings.Contains(row.FindPreview, "only-in-body-0100") || !s.enrichmentPaused || p.enrich.done != 0 || p.commit.OID != original || !p.commits[2000].SummaryOnly {
			t.Fatal("missing targeted preview", row.FindPreview, row.BodyMatch, p.scan.pending, p.enrich.done)
		}
		run(uiCommandArgs{Mode: "clear"})
		if frame.model.Row(2000).FindPreview != "" {
			t.Fatal("leaked preview")
		}
	})
}
