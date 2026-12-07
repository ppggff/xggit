package sidebarstate

import (
	"reflect"
	"testing"
)

func TestCursorAndContainerPlanUsesStableRowsAndOwnedMap(t *testing.T) {
	s := Snapshot{Rows: []Row{{Key: "group", Target: "branches", Container: true}, {Key: "main"}, {Key: "topic"}}, Cursor: "topic", Closed: map[string]bool{"unrelated": true}}
	next, err := Prepare(s, Request{Direction: "next", Target: "group"})
	if err != nil || next.Cursor != "main" || next.Index != 1 || !next.CursorChanged || next.ExpansionChanged {
		t.Fatal(next, err)
	}
	closed, err := Prepare(s, Request{Direction: "close", Target: "group"})
	if err != nil || closed.Cursor != "group" || !closed.Closed["branches"] || !closed.Closed["unrelated"] || !closed.ExpansionChanged {
		t.Fatal(closed, err)
	}
	closed.Closed["unrelated"] = false
	if !s.Closed["unrelated"] || s.Closed["branches"] {
		t.Fatal("prepared expansion aliases input map")
	}
	opened, err := Prepare(s, Request{Direction: "open", Target: "main"})
	if err != nil || opened.ExpansionChanged || !reflect.DeepEqual(opened.Closed, s.Closed) {
		t.Fatal("opening a leaf changed expansion", opened, err)
	}
}

func TestBulkIncludesProjectedHiddenContainersAndRetainsOtherPreferences(t *testing.T) {
	s := Snapshot{Rows: []Row{{Key: "group", Target: "branches", Container: true}}, Containers: []Row{{Key: "group", Target: "branches", Container: true}, {Key: "hidden-dir", Target: "branches/team", Container: true}}, Cursor: "group", Closed: map[string]bool{"future-unprojected": true}}
	p, err := Prepare(s, Request{All: true, Expanded: false})
	if err != nil || !p.Closed["branches"] || !p.Closed["branches/team"] || !p.Closed["future-unprojected"] || p.CursorChanged {
		t.Fatal(p, err)
	}
	s.Closed = p.Closed
	p, err = Prepare(s, Request{All: true, Expanded: true})
	if err != nil || p.Closed["branches"] || p.Closed["branches/team"] || !p.Closed["future-unprojected"] {
		t.Fatal("bulk expansion changed unprojected preference", p, err)
	}
}

func TestUnknownOrAmbiguousPlanCannotBecomeNavigationFallback(t *testing.T) {
	s := Snapshot{Rows: []Row{{Key: "main"}}, Cursor: "main", Closed: map[string]bool{"retained": true}}
	for _, r := range []Request{{Direction: "activate"}, {Direction: "missing"}, {Direction: "next", Target: "invisible"}, {All: true, Target: "main"}, {Direction: "expand", Target: "main"}} {
		before := map[string]bool{"retained": true}
		if _, err := Prepare(s, r); err == nil {
			t.Fatal("missing semantic contract accepted", r)
		}
		if !reflect.DeepEqual(before, s.Closed) || s.Cursor != "main" {
			t.Fatal("failed plan wrote source state")
		}
	}
	s.Rows = append(s.Rows, Row{Key: "main"})
	if _, err := Prepare(s, Request{Direction: "next"}); err == nil {
		t.Fatal("ambiguous stable row key accepted")
	}
}

func TestCursorRemapAndEmptyProjectionDoNotInventActivation(t *testing.T) {
	s := Snapshot{Rows: []Row{{Key: "a"}, {Key: "b"}}, Cursor: "hidden"}
	p, err := Prepare(s, Request{Direction: "previous"})
	if err != nil || p.Cursor != "a" || p.Index != 0 || p.ExpansionChanged {
		t.Fatal(p, err)
	}
	p, err = Prepare(Snapshot{Cursor: "closed"}, Request{Direction: "next"})
	if err != nil || p.Cursor != "" || p.Index != -1 || !p.CursorChanged {
		t.Fatal(p, err)
	}
}

func TestEmptyCursorStartsAtFirstRowAndMissingCursorRemapsByIdentity(t *testing.T) {
	rows := []Row{{Key: "a"}, {Key: "b"}, {Key: "c"}}
	for _, direction := range []string{"next", "previous"} {
		p, err := Prepare(Snapshot{Rows: rows}, Request{Direction: direction})
		if err != nil || p.Cursor != "a" {
			t.Fatal("empty cursor skipped first row", p, err)
		}
	}
	p, err := Prepare(Snapshot{Rows: rows, Cursor: "removed"}, Request{Direction: "next"})
	if err != nil || p.Cursor != "b" {
		t.Fatal("missing key reused an unrelated numeric index", p, err)
	}
}
