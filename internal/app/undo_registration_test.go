package app

import (
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/undo"
	"xggit/internal/gitread"
)

func TestUndoCoordinatorBindsOnlyTheExpectedTaskOwner(t *testing.T) {
	for _, kind := range []string{"favorite", "filter", "scope", "close-page"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _, wait, _ := makeLinkedUndo(t, kind)
			for _, redo := range []bool{false, true} {
				id := "history.undo"
				if redo {
					id = "history.redo"
				}
				v, err := a.resolveUndoReplay(redo, undo.Request{ProjectionToken: a.undoState(s).Token})
				if err != nil {
					t.Fatal(err)
				}
				wantRead := kind == "filter" || kind == "scope" || kind == "close-page" && !redo
				if v.action.Kind() != kind || v.owner != s || v.repositoryOnly != (kind == "favorite") || v.watchFocus != (kind == "close-page") || v.creating != (kind == "close-page" && !redo) || readsInBackground(cmdexec.New(cmdexec.Result{CommandID: id}, nil, v)) != wantRead {
					t.Fatal("wrong inverse target or task authority", kind, redo)
				}
				if redo {
					continue
				}
				r := wait(a.ExecuteUICommand(a.pageCommandRequest(id, "{}")))
				if r.Status != "completed" || s.undoRun.current != nil || s.undoRun.progress.Busy() || s.undoRun.cancel != nil || s.undo.Len(true) != 1 {
					t.Fatal("ownership outlived command", r.Status, r.Error)
				}
			}
		})
	}
}

func TestUndoSnapshotAndReaderCannotChangeEitherEndpoint(t *testing.T) {
	page := &savedPage{PageID: "page", liveViewport: true, Included: map[string]bool{"branch": true}, Reading: &pageReading{}, Query: gitread.Query{Tips: []string{"tip"}, Exact: []string{}}}
	page.Reading.Columns.Widths = map[string]float32{"id": 33}
	page.Reading.Columns.Order = []string{"id"}
	c := undoCommand{Stored: savedUndo{Kind: "close-page", PageID: "page", Index: 1, Closed: page, Origin: &UndoReceiptReference{Sequence: 9}, Before: filterState{Context: []string{"history", "path"}, Hidden: map[string]bool{"ref": false}}}}
	savedKey := undo.Key(c)
	s := undo.FromStacks[undoCommand]([]undoCommand{c}, []undoCommand{c})
	edit := func(v undoCommand) {
		v.Closed.Query.Tips[0] = "changed"
		v.Closed.Included["branch"] = false
		v.Closed.Reading.Columns.Widths["id"] = 40
		v.Closed.Reading.Columns.Order[0] = "other"
		v.Before.Context[0] = "changed"
		v.Before.Hidden["ref"] = true
		v.Origin.Sequence++
	}
	edit(c)
	edit(s.At(false, 0))
	values := s.Save()
	edit(values.Redo[0])
	for _, redo := range []bool{false, true} {
		got := s.At(redo, 0)
		if got.Origin.Sequence != 9 || !got.Closed.liveViewport || got.Closed.Query.Exact == nil || undo.Key(got) != savedKey || !reflect.DeepEqual(got.Before.Hidden, map[string]bool{"ref": false}) {
			t.Fatal("snapshot alias or value changed", redo, got)
		}
	}
}
