package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
)

func TestRemovingLastBranchRestoresAllHistoryOnItsOwnPage(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	other := newPage(p.repo, "independent", "history")
	s.pages.Append(other)
	p.draft = p.draft.WithText("keep main draft")
	other.draft = other.draft.WithText("keep other draft")
	before := captureInputs(p)
	readRun(t, a, wait, "history.scope", cmdexec.Args{Page: other.id, Mode: "only", Target: topic})
	if !other.included[topic] || len(p.included) != 0 || s.current() != p || !reflect.DeepEqual(before, captureInputs(p)) {
		t.Fatal("background range command affected foreground")
	}
	readRun(t, a, wait, "history.scope", cmdexec.Args{Page: other.id, Mode: "include", Target: topic, Enabled: cmdexec.Bool(false)})
	if other.referenceMode != "all" || len(s.tips(other)) == 0 || len(other.commits) == 0 {
		t.Fatal("last branch removal failed to restore history")
	}
	saved := decodeAppSavedPage(encodeAppSavedPage(capturePage(other)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if restored.referenceMode != "all" || !reflect.DeepEqual(s.tips(restored), s.tips(p)) {
		t.Fatal("unrestricted history did not survive restore")
	}
	readRun(t, a, wait, "history.scope", cmdexec.Args{Page: p.id, Mode: "only", Target: main})
	if len(other.included) != 0 || other.draft.Text() != "keep other draft" {
		t.Fatal("foreground command rewrote background")
	}
}

func TestPageIsolationDurableCarriersKeepCompletePage(t *testing.T) {
	var original savedPage
	populatedWorkspaceValue(reflect.ValueOf(&original).Elem())
	original.ReferenceMode = "selected"
	original.Included = map[string]bool{}
	for i := 0; i < 300; i++ {
		original.Included[string(rune(i+1000))] = true
	}
	s := savedSession{Pages: []savedPage{original}, WorkPages: []savedPage{original}, Trail: savedTrail{Visits: []savedPage{original}}, Undo: []savedUndo{{Closed: &original}}, Redo: []savedUndo{{Closed: &original}}}
	state := workspaceState{Version: workspaceVersion, Sessions: []savedSession{s}, SourceReadings: map[string]savedSession{"source": s}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restored workspaceState
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(original)
	for name, session := range map[string]savedSession{"live": restored.Sessions[0], "source": restored.SourceReadings["source"]} {
		for carrier, p := range map[string]savedPage{"page": session.Pages[0], "worktree": session.WorkPages[0], "navigation": session.Trail.Visits[0], "undo": *session.Undo[0].Closed, "redo": *session.Redo[0].Closed} {
			t.Run(name+"/"+carrier, func(t *testing.T) {
				got, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				equalJSON(t, want, got)
				if len(p.Included) != 300 {
					t.Fatal("range truncated")
				}
			})
		}
	}
	delete(restored.Sessions[0].Pages[0].Included, string(rune(1000)))
	if len(restored.Sessions[0].WorkPages[0].Included) != 300 || len(original.Included) != 300 {
		t.Fatal("restored carriers share mutable page state")
	}
}

func TestPageIsolationScopeDurableLargeDetachedValues(t *testing.T) {
	_, p, _, _, _ := referenceFixture(t)
	p.referenceMode = "selected"
	for i := 0; i < 300; i++ {
		p.included[string(rune(i+1000))] = true
	}
	saved := decodeAppSavedPage(encodeAppSavedPage(capturePage(p)))
	if len(saved.Included) != 300 {
		t.Fatal("durable range used truncated diagnostic summary")
	}
	for key := range p.included {
		delete(p.included, key)
	}
	if len(saved.Included) != 300 {
		t.Fatal("snapshot aliases mutable page range")
	}
}
