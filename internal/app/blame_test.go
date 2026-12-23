package app

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"xggit/internal/gitread"
)

func TestExplicitBlameLocationSupersedesSavedHistorySelection(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.query = gitread.Query{Tips: []string{"root"}, Text: "keep"}
	saved := &savedPage{Commit: "old", CurrentPath: "old.go"}
	p.restore, p.restoreIdentity, p.restoreDetail = saved, saved, saved
	p.restoreFile = "old.go"
	canceled := false
	p.historyJob.cancel = func() { canceled = true }
	clearRestoreForLocatedCommit(p)
	if !canceled || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreFile != "" {
		t.Fatal("saved selection can override explicit location")
	}
	if p.query.Text != "keep" || p.query.Tips[0] != "root" {
		t.Fatal("location cleared history filters")
	}
}

func TestBlameSnapshotRestorationKeepsAppliedViewportAwayFromSelection(t *testing.T) {
	for _, hasReading := range []bool{true, false} {
		t.Run(map[bool]string{true: "saved-reading", false: "default-reading"}[hasReading], func(t *testing.T) {
			a, source, wait := readingFixture(t)
			readRun(t, a, wait, "file.blame", uiCommandArgs{Path: "README.md", Revision: source.comparison.New})
			p := a.current().current()
			lines := make([]gitread.BlameLine, 400)
			for i := range lines {
				lines[i].Line = i + 1
			}
			position := stdwidgets.ListPosition{Row: 261, Offset: 9.5}
			p.restoreBlamePosition(position)
			saved := savedPage{BlameLine: 20}
			if hasReading {
				saved.Reading = &pageReading{Blame: position}
			}
			saved.Path, saved.SourceRev, saved.CurrentPath = p.repo.Location(), p.sourceRev, p.currentPath
			p.awaitRestore(&saved)
			showWaitingBlame(p, lines)
			tt := ui.NewTester(func(c *ui.Context) {
				a.blameView(c, a.current(), p)
			}, 500, 400)
			tt.Frame()
			got := p.blameViewport()
			if p.blameRow() != 19 {
				t.Fatal("saved semantic line was lost", p.blameRow())
			}
			if hasReading && got != position {
				t.Fatal("restoring selection scrolled away from saved viewport", got, position)
			}
			if !hasReading && got.Row > p.blameRow() {
				t.Fatal("missing reading did not use default selected-line viewport", got)
			}
		})
	}
}
