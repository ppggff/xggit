package history

import (
	"errors"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"
)

func TestBoundSelectionSeparatesComparisonReuseAndRead(t *testing.T) {
	s := linear()
	resolve := SelectRequest{Mode: "replace", Commits: []string{tip}}
	fail := errors.New("no owner")
	if _, err := resolve.Resolve(func(SelectRequest) (Projection, map[string]bool, error) { return Projection{}, nil, fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	c, err := resolve.Resolve(func(a SelectRequest) (Projection, map[string]bool, error) { return projection(s), nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	if d := c.Detail(false, false, true); !d.StopPrevious || !d.Read || !d.Reveal || d.Action != SelectCommit || !c.NeedsHandoff(false, false) {
		t.Fatal(d)
	}
	if d := c.Detail(false, true, false); d.StopPrevious || !d.Reuse || d.Action != RevealDetail {
		t.Fatal(d)
	}
	if d := c.Detail(true, false, true); d.StopPrevious || d.Read || d.Action != RevealDetail {
		t.Fatal(d)
	}
	if d := (&Choice{}).Detail(false, false, false); !d.StopPrevious || d.Read || d.Action != ClearDetail {
		t.Fatal(d)
	}
	if d := (&Choice{chosen: s.Commits()[:2]}).Detail(false, false, false); d.Action != CompareCommits || !d.Read {
		t.Fatal(d)
	}
	ends, pair := ComparisonPair(s.Commit(0), s.Commit(1))
	if ends.Old != mid || ends.New != tip || ends.New != pair[1].OID || ends.Old != pair[0].OID {
		t.Fatal(ends)
	}
	if !DetailReady(true, false, "", "") || DetailReady(true, false, "", "input_blocked") || DetailReady(true, true, "", "") {
		t.Fatal("readiness")
	}
}
func TestReadingReportPreservesShownTargetWhileWaiting(t *testing.T) {
	s := linear().WithRow(1).Adding(mid)
	v := s.SelectionState("rows", "sel")
	if v.Cursor != mid || !v.CursorVisible || v.Count != 1 || v.ProjectionToken != "rows" || v.SelectionToken != "sel" {
		t.Fatal(v)
	}
	d := DetailStatus{File: true, FileError: "file"}
	target := ReadingTarget{Commit: mid, File: "path"}
	if d.Selected(target, nil).File != "" || d.ErrorText() != "" || target.Displayed(true, false, true, false) != nil || target.Displayed(true, true, false, false).File != "path" {
		t.Fatal("pending details")
	}
	d.File = false
	if d.Selected(target, func() bool { return true }).File != "path" || d.ErrorText() != "file" || d.Selected(ReadingTarget{}, nil) != nil {
		t.Fatal("ready details")
	}
	d.DetailError = "detail"
	if d.ErrorText() != "detail" {
		t.Fatal("wrong error precedence")
	}
}
func TestFileControlsRefreshOnlyForFollowAndRecheckBusy(t *testing.T) {
	s := linear().WithQuery(gitread.Query{Path: "src"})
	controls := FileControls{Kind: pagekind.File, Selected: true}
	yes := true
	for _, plan := range []Plan{{OnlyFile: &yes}, {Follow: &yes}} {
		c, err := plan.FileChange(controls)
		if err != nil || !c.Different() {
			t.Fatal(c, err)
		}
		before, after := c.Targets()
		if *feature.PresentationFact.In(before) != c.Before || *feature.PresentationFact.In(after) != c.After {
			t.Fatal("incorrect target")
		}
		q, read := c.Refresh(s)
		if read != (plan.Follow != nil) || read && (!q.Follow || q.Path != "src" || s.Query().Follow) {
			t.Fatal(q, read)
		}
		controls.Detail = true
		if _, err := plan.FileChange(controls); err == nil {
			t.Fatal("accepted busy page")
		}
		controls.Detail = false
	}
}
func TestHistoryColumnsKeepPageKindAndRestoration(t *testing.T) {
	v := Plan{Columns: &feature.ColumnsRequest{Reset: true}}
	for _, kind := range []pagekind.Kind{pagekind.History, pagekind.Compare, pagekind.File, pagekind.Revision} {
		if ColumnState(kind, tablecolumns.Columns{}) == nil {
			t.Fatal(kind)
		}
		if _, err := v.ColumnChange(kind, tablecolumns.Columns{}, false); err != nil {
			t.Fatal(kind, err)
		}
	}
	if ColumnState(pagekind.Todo, tablecolumns.Columns{}) != nil {
		t.Fatal("unsupported table")
	}
	if _, err := v.ColumnChange(pagekind.Todo, tablecolumns.Columns{}, false); err == nil {
		t.Fatal("unsupported page")
	}
	if _, err := v.ColumnChange(pagekind.History, tablecolumns.Columns{}, true); err == nil {
		t.Fatal("restoring")
	}
	v.Columns.Reset = false
	if _, err := v.ColumnChange(pagekind.History, tablecolumns.Columns{}, false); err == nil {
		t.Fatal("empty edit")
	}
}
