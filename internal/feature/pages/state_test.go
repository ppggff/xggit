package pages

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestStateSnapshotsIsolateInputsAndReturnedReadings(t *testing.T) {
	raw := gitread.Commit{OID: "revision", Parents: []string{"left", "right"}, Message: "subject\nmessage"}
	stats := &gitread.LineStats{Added: 4}
	file := gitread.File{Path: "file", Stats: stats}
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "left", New: "revision", Scope: "all"}, Scope: "saved", Side: 1, SinglePath: "only"}
	s := NewState("page", "history", pagekind.History).WithTarget(target).WithCommit(raw).WithFile(file).
		WithPath("file").WithSource("revision", "source").WithNotice("notice").WithMode(2).WithPreview(1)
	raw.Parents[0] = "edited"
	stats.Added++
	exposed := s.Commit()
	exposed.Parents[1] = "new"
	s.File().Stats.Added++
	detached := s.Detached()
	detached.commit.Parents[0] = "changed"
	detached.file.Stats.Added = 77
	if s.ID() != "page" || s.Title() != "history" || s.Kind() != pagekind.History || !s.OnlyFile() || s.Notice() != "notice" || s.ReadingTarget() != target || s.SinglePath() != "only" || s.Side() != 1 || s.Mode() != 2 || s.Preview() != 1 {
		t.Fatal(s)
	}
	if s.CommitID() != "revision" || s.CommitSubject() != "subject message" || s.ParentCount() != 2 || s.ParentAt(0) != "left" || !s.SameParents([]string{"left", "right"}) || s.CommitShallow() || s.SummaryOnly() {
		t.Fatal(s.Commit())
	}
	if s.SourceRevision() != "revision" || s.SourcePath() != "source" || s.CurrentPath() != "file" || s.File().Stats.Added != 4 {
		t.Fatal(s.File())
	}
	next := s.WithID("other").WithKind(pagekind.Working).WithOnlyFile(false).WithTitle("working").WithWorkingScope("staged").WithSinglePath("next").WithRevision("head")
	if next.Scope() != "staged" || next.Comparison().Scope != "staged" || next.SourceRevision() != "head" || next.SinglePath() != "next" || s.Comparison().Scope != "all" || s.Scope() != "saved" {
		t.Fatal(s, next)
	}
	change := next.WithComparison(gitread.Comparison{New: "other"}).WithScope("index").WithSide(0).WithFile(gitread.File{})
	if change.Comparison().Scope != "" || change.Scope() != "index" || change.Side() != 0 || change.File().Stats != nil || next.Side() != 1 {
		t.Fatal(change)
	}
}
