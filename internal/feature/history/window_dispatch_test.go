package history

import (
	"errors"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestExpansionContinuesWithoutAnotherRecord(t *testing.T) {
	w := PreparedWindow{Advance: true, Record: true, RecordPage: true, RecordUndo: true, SelectedID: "selected", Requested: Filter{ReferenceMode: "all"}, ObservedTips: []string{"a"}}
	w.Request.Query = gitread.Query{Tips: []string{"a"}}
	x := w.Passive()
	if x.Record || x.RecordPage || x.RecordUndo || x.Advance || !w.Record {
		t.Fatal("restore repeated an operation")
	}
	n := w.Expanded(&historyread.PendingWindow{}, false, true, "later", 5)
	if !n.Advance || !n.More || !n.Continuing || !n.ReplaceWindow || n.Record || n.RecordPage || n.RecordUndo || n.SelectedID != "later" || n.ExpansionSelection != 5 || w.Expansion != nil || w.More {
		t.Fatal("expansion changed traversal or repeated a record")
	}
	if src := n.SourceCheck(); !src.Expanding || !src.More || src.ObservedTips[0] != "a" || src.Requested.ReferenceMode != "all" || src.Request.Query.Tips[0] != "a" {
		t.Fatal(src)
	}
	if update := n.Update(false, false); !update.Expansion || !update.Continuing || !update.Replace || !update.Advance || update.Record {
		t.Fatal(update)
	}
	if start := n.Dispatch(false, true, true, false, false); !start.Snapshot || !start.Replacing || !start.Ready || !start.More {
		t.Fatal(start)
	}
	if n.Followup(true, true) != AfterRead(false, true, false, true, true, true) {
		t.Fatal("followup changed")
	}
}

func TestContinueWindowRequiresVisibleInstallation(t *testing.T) {
	next := &historyread.PendingWindow{}
	if !ContinueWindow(next, true, true, nil) || ContinueWindow(nil, true, true, nil) || ContinueWindow(next, false, true, nil) || ContinueWindow(next, true, false, nil) || ContinueWindow(next, true, true, errors.New("failed")) {
		t.Fatal("invalid continuation")
	}
}
