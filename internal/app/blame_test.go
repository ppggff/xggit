package app

import (
	"xggit/internal/feature/history"

	"github.com/egoist/mygo/ui"

	"testing"

	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

func TestExplicitBlameLocationSupersedesSavedHistorySelection(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{"root"}, Text: "keep"})
	saved := &savedPage{Commit: "old", CurrentPath: "old.go"}
	p.awaitRestore(saved)
	p.detail.PendingDetail = p.detail.KeepPath("old.go")
	canceled := false
	p.primaryJob.Cancel = func() { canceled = true }
	if (history.LocationInputState{Kind: p.Kind()}).StopPrimary() {
		p.stopPrimaryRead()
	}
	p.installLocatedReading()
	if !canceled || p.parkedReading() != nil || p.restoring() || p.listTarget() != nil || p.detail.Next().Path != "" {
		t.Fatal("saved selection can override explicit location")
	}
	if p.timeline.Query().Text != "keep" || p.timeline.Query().Tips[0] != "root" {
		t.Fatal("location cleared history filters")
	}
}

func TestBlameSnapshotRestorationKeepsAppliedViewportAwayFromSelection(t *testing.T) {
	for _, hasReading := range []bool{true, false} {
		t.Run(map[bool]string{true: "saved-reading", false: "default-reading"}[hasReading], func(t *testing.T) {
			a, source, wait := readingFixture(t)
			readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: source.Comparison().New})
			p := a.current().current()
			lines := make([]gitread.BlameLine, 400)
			for i := range lines {
				lines[i].Line = i + 1
			}
			position := stdwidgets.ListPosition{Row: 261, Offset: 9.5}
			p.blame = p.blame.MovedTo(position)
			saved := savedPage{BlameLine: 20}
			if hasReading {
				saved.Reading = &pageReading{Blame: position}
			}
			saved.Path, saved.SourceRev, saved.CurrentPath = p.repo.Location(), p.SourceRevision(), p.CurrentPath()
			p.awaitRestore(&saved)
			showWaitingBlame(p, lines)
			tt := ui.NewTester(func(c *ui.Context) {
				a.blameView(c, a.current(), p)
			}, 500, 400)
			tt.Frame()
			got := p.blameViewport()
			if p.blame.Row() != 19 {
				t.Fatal("saved semantic line was lost", p.blame.Row())
			}
			if hasReading && got != position {
				t.Fatal("restoring selection scrolled away from saved viewport", got, position)
			}
			if !hasReading && got.Row > p.blame.Row() {
				t.Fatal("missing reading did not use default selected-line viewport", got)
			}
		})
	}
}
