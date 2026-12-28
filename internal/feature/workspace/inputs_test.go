package workspace

import (
	"maps"
	"testing"
	"xggit/internal/keyboardview"
)

func TestInputReportSeparatesPendingAndCurrentWithoutCopyingIdleFrames(t *testing.T) {
	poses := map[string]InputPosition{"query": {Anchor: 1, Caret: 5}, "other": {Anchor: 4}}
	initial := RestoreInputs(poses, "query")
	delete(poses, "other")
	report := []keyboardview.InputPose{{Key: "query", Caret: 2, Anchor: 3, Focused: true}}
	live := initial.Reported([]string{"absent", "query", "query"}, report, "query", true)
	restored := live.Discard("query", "other")
	if restored.Focus() != "query" || restored.Restoring() != "" || len(restored.Pending()) != 0 || len(restored.Positions()) != 1 || restored.Positions()["query"].Caret != 2 {
		t.Fatal("accepted report overwritten", restored)
	}
	if len(live.PendingPoses()) != 1 || live.PendingPoses()[0].Key != "other" || initial.Restoring() != "query" || initial.Positions()["query"].Caret != 5 || len(initial.Pending()) != 2 {
		t.Fatal("earlier frame was modified")
	}
	delete(live.Pending(), "other")
	delete(live.Positions(), "query")
	if len(live.Pending()) != 1 || len(live.Positions()) != 2 {
		t.Fatal("public map borrowed")
	}
	if got := testing.AllocsPerRun(50, func() { live = live.Reported(nil, report, "query", true) }); got != 0 {
		t.Fatal("unchanged frame copies input map", got)
	}
	if got := initial.Discard("query"); got.Focus() != "" || got.Restoring() != "" || len(got.Positions()) != 1 {
		t.Fatal(got)
	}
	if got := initial.Accepted(false, "other"); got.Restoring() != "query" || got.Focus() != "other" {
		t.Fatal(got)
	}
	if got := initial.Accepted(true, ""); got.Restoring() != "" || got.Focus() != "query" {
		t.Fatal(got)
	}
	if got := RestoreInputs(nil, ""); got.Positions() == nil || len(got.PendingPoses()) != 0 {
		t.Fatal(got)
	}
	if got := (InputState{}).Reported(nil, []keyboardview.InputPose{{Key: "empty"}}, "", false); len(got.Positions()) != 1 {
		t.Fatal("empty pose lost")
	}
}

type renameSample struct{ from, to string }

func (r renameSample) Apply(k string) string {
	if k == r.from {
		return r.to
	}
	return k
}
func TestInputRenamesFollowDraftChangesInOrder(t *testing.T) {
	positions := map[string]InputPosition{"one": {Caret: 3}, "one/child": {Caret: 7}}
	start := NewInputs(positions, "one", positions, "one")
	changes := []renameSample{{"one", "two"}, {"two", "new"}}
	saved := Renamed(start, changes)
	if saved.Positions()["new"].Caret != 3 || saved.Pending()["new"].Caret != 3 || saved.Focus() != "new" || saved.Restoring() != "new" || saved.Pending()["one/child"].Caret != 7 || start.Focus() != "one" {
		t.Fatal(saved, start)
	}
	if got := RenameRecord(positions, "one", changes); got != "new" || !maps.Equal(positions, saved.Positions()) || start.Pending()["one"].Caret != 3 {
		t.Fatal(positions, got)
	}
	if Renamed[renameSample](start, nil).Positions()["one"].Caret != 3 || start.WithRestoring("next").Restoring() != "next" {
		t.Fatal(start)
	}
}
