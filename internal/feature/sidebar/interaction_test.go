package sidebar

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

func TestMembershipRetainsOnlyItsOwnGeneration(t *testing.T) {
	old := map[string]bool{"previous": true}
	m := StartMembership("query", 7).WithVisible(old)
	old["injected"] = true
	if !m.Reading("query", 7) || m.Reading("wrong", 7) || m.Reading("query", 6) || m.Key() != "query" || m.Allows("injected") {
		t.Fatal(m)
	}
	input := map[string]bool{"accepted": true}
	stale := m.Delivered(6, input, nil)
	if !stale.Reading("query", 7) || !stale.Allows("previous") || stale.Allows("accepted") {
		t.Fatal("stale result settled a live read")
	}
	failed := m.Delivered(7, input, errors.New("offline"))
	if failed.Reading("query", 7) || !failed.Allows("previous") || failed.Allows("accepted") || failed.Key() != "query" {
		t.Fatal(failed)
	}
	accepted := m.Delivered(7, input, nil)
	input["offered"] = true
	accepted.Visible()["leaked"] = true
	if accepted.Reading("query", 7) || accepted.Allows("offered") || accepted.Allows("leaked") || !accepted.Allows("accepted") || accepted.Allows("previous") || !m.Reading("query", 7) {
		t.Fatal("result aliased another value")
	}
	invalid := m.Invalidated()
	if invalid.Reading("query", 7) || invalid.Key() != "" || !invalid.Allows("previous") || invalid.Delivered(7, nil, nil).Allows("other") {
		t.Fatal("late completion installed into an invalidated read")
	}
	if !(Membership{}).Allows("anything") || m.Delivered(7, map[string]bool{}, nil).Allows("anything") {
		t.Fatal("missing and empty reads conflated")
	}
	refs := []gitread.Ref{{Name: "branch", OID: "commit"}}
	q := gitread.Query{Text: "kept", Limit: 3, Skip: 2, Tips: []string{"first"}, Exact: []string{"exact"}, Filters: []gitread.HistoryFilter{{Path: "file"}}}
	read := ReadReferences(q, refs)
	refs[0].Name = "changed"
	q.Tips[0], q.Exact[0], q.Filters[0].Path = "wrong", "wrong", "wrong"
	if read.query.Tips[0] != "first" || read.query.Exact[0] != "exact" || read.query.Filters[0].Path != "file" {
		t.Fatal("background read borrowed query collections")
	}
	if read.refs[0].Name != "branch" || read.query.Skip != 0 || read.query.Limit != 0 || read.query.Text != "kept" || q.Skip != 2 {
		t.Fatal("read retained mutable source", read)
	}
}

func TestSidebarCheckpointRestoresReadingWithoutRepeatingReveal(t *testing.T) {
	pos := stdwidgets.ListPosition{Row: 3, Offset: 1.5}
	base := State{}.WithFilter("abc").WithCursor("cursor").WithFilterCollapsed(map[string]bool{"filtered": true})
	reading := Reading{}.At(pos).Showing(2).Revealing(1)
	saved := base.Checkpoint(reading)
	actual, restored := saved.Install(Reading{}.Showing(8))
	if !SameIntent(saved, actual.Checkpoint(restored)) || restored.Version() != 1 || restored.Serial() != 0 || restored.Cursor() != 8 || restored.Position() != pos || restored.Index() != 0 || reading.Serial() != 1 || reading.Index() != 1 {
		t.Fatal(actual, restored)
	}
	saved.FilterCollapsed["filtered"] = false
	if !actual.Closed("filtered") || !base.Closed("filtered") || SameIntent(saved, base.Checkpoint(reading)) || SameIntent(saved, nil) || !SameIntent(nil, nil) {
		t.Fatal("snapshot shares map")
	}
}

func TestInteractionReprojectsBeforePublishingAndPreservesOtherValues(t *testing.T) {
	header := Row{Header: true, Target: Branches}
	leaf := Row{Kind: "branch", Target: "refs/heads/path:with:colons", Path: "a:b", Group: Branches}
	rows := []Row{header, leaf}
	key := RowKey(leaf)
	if !KeyMatches(leaf, key) || KeyMatches(leaf, "changed") || KeyMatches(leaf, "x"+key[1:]) || KeyMatches(leaf, strings.Replace(key, ":", "/", 1)) || CursorIndex(rows, key) != 1 || CursorIndex(rows, "stale") != 0 || CursorIndex(rows, "") != -1 || EffectiveCursor(nil, key) != "" {
		t.Fatal("cursor identity")
	}
	for _, filter := range []string{"", "query"} {
		s := State{}.WithCursor(key).WithFilter(filter).WithCollapsed(map[string]bool{"normal": true}).WithFilterCollapsed(map[string]bool{"filtered": true})
		projected := []Row{header}
		active, other := "normal", "filtered"
		if filter != "" {
			active, other = other, active
		}
		v, err := s.Prepare("", "", cmdexec.Bool(false), rows, rows, func(candidate State) []Row {
			if !candidate.Closed(Branches) || !candidate.Closed(active) || candidate.Closed(other) || candidate.Cursor() != key {
				t.Fatal(candidate)
			}
			return projected
		})
		if err != nil {
			t.Fatal(err)
		}
		projected[0].Target = "changed"
		before, after := v.Targets(cmdkernel.Owner{PageID: "p"}, "ref")
		b, a := InteractionFact.In(before), InteractionFact.In(after)
		if before.Owner.PageID != "p" || before.Reference != "ref" || b.Cursor != key || b.VisibleRows != 2 || b.ClosedCount != 1 || a.Cursor != RowKey(header) || a.VisibleRows != 1 || a.ClosedCount != 2 || a.Filtered != (filter != "") || a.ExpansionKey == b.ExpansionKey {
			t.Fatal(b, a)
		}
		facts := v.Effects(before, after)
		if len(facts) != 2 || facts[0].Kind != "sidebar.cursor.applied" || facts[1].Kind != "sidebar.expansion.applied" || !facts[0].Before.Equal(before) || !facts[1].After.Equal(after) {
			t.Fatal(facts)
		}
		candidate, reading, installed := v.Install(s.WithSort("recent"), Reading{}.Showing(1))
		if candidate.Cursor() != RowKey(header) || candidate.Sort() != "recent" || !candidate.Closed(Branches) || !candidate.Closed(active) || s.Closed(Branches) || s.Cursor() != key || reading.Index() != 0 || reading.Serial() != 1 || reading.Cursor() != 0 || !slices.Equal(installed.rows, []Row{header}) {
			t.Fatal(candidate, reading, installed)
		}
		if filter == "" && candidate.FilterCollapsed()[Branches] || filter != "" && candidate.Collapsed()[Branches] {
			t.Fatal("overwrote the other expansion map")
		}
		installed.rows[0].Target = "bad"
		a.Cursor = "bad"
		_, again := v.Targets(cmdkernel.Owner{}, "")
		_, _, copy := v.Install(s, Reading{})
		if copy.At(0) != header || InteractionFact.In(again).Cursor != RowKey(header) {
			t.Fatal("interaction lent display or receipt state")
		}
	}
}
func TestInteractionNoOpFailureAndInvisibleCursor(t *testing.T) {
	owner := cmdkernel.Owner{PageID: "p"}
	was := State{}.WithCursor("before")
	moved, effect := was.SelectCursor(owner, "next")
	if moved.Cursor() != "next" || was.Cursor() != "before" || effect.Kind != "sidebar.cursor.applied" ||
		!effect.Before.Equal(cmdkernel.Target{Owner: owner, Reference: was.Cursor()}) || !effect.After.Equal(cmdkernel.Target{Owner: owner, Reference: moved.Cursor()}) {
		t.Error(moved, effect)
	}

	row := Row{Kind: "branch", Target: "visible"}
	rows := []Row{row}
	key := RowKey(row)
	s := State{}.WithCursor(key)
	project := func(State) []Row { return rows }
	if _, err := s.Prepare("activate", key, nil, rows, nil, project); err == nil {
		t.Fatal("leaf activation lacks a reader")
	}
	if _, err := s.Prepare("close", "missing", nil, rows, nil, project); err == nil {
		t.Fatal("missing row")
	}
	v, err := s.Prepare("next", "", nil, rows, nil, project)
	if err != nil || len(v.Effects(cmdkernel.Target{}, cmdkernel.Target{})) != 0 {
		t.Fatal(v, err)
	}
	if _, r, _ := v.Install(s, Reading{}); r.Serial() != 0 {
		t.Fatal("no-op moved the list")
	}
	v, err = s.Prepare("open", "", nil, rows, nil, func(State) []Row { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if state, r, _ := v.Install(s, Reading{}); state.Cursor() != "" || r.Serial() != 0 || r.Cursor() != -1 {
		t.Fatal(state, r)
	}
	if err := (Navigate{Direction: "activate"}).Validate(rows, key, false); err == nil || !strings.Contains(err.Error(), "窗口") {
		t.Fatal(err)
	}
	if err := (Navigate{Direction: "activate"}).Validate(rows, key, true); err != nil {
		t.Fatal(err)
	}
	if err := (Navigate{Target: "missing", Direction: "previous"}).Validate(rows, key, true); err == nil {
		t.Fatal("target not visible")
	}
	if err := (Navigate{Direction: "previous"}).Validate(nil, "", false); err != nil {
		t.Fatal(err)
	}
	if err := (Navigate{Direction: "activate"}).Validate([]Row{{Header: true}}, "requested", false); err != nil {
		t.Fatal(err)
	}
	open := s.OpeningAll([]Row{{Header: true, Target: "groups"}, row}, map[string]bool{"existing": true})
	if open.Closed("groups") || open.Closed("existing") || !open.Recorded("groups") || !open.Recorded("existing") || open.Recorded("visible") || open.FilterCollapsed() != nil {
		t.Fatal(open)
	}
}

func TestInteractionAdmissionAndSharedTreeSchema(t *testing.T) {
	h := new(fakeHost)
	f := Feature()
	if len(f.Rules) != 1 || f.Rules[0].Unavailable(h, feature.Question{}) != "" {
		t.Fatal(f.Rules)
	}
	h.covered = true
	if f.Rules[0].Unavailable(h, feature.Question{}) != "请先关闭当前面板" {
		t.Fatal("covered sidebar admitted")
	}
	h.covered = false
	checked := 0
	for _, c := range f.Commands {
		switch c.Definition().ID {
		case "sidebar.navigate":
			_, err := c.Prepare(h, []byte(`{"page":"p","repository":"repo","direction":"open","target":"branch","projectionToken":"v"}`))
			if err == nil || err.Error() != "navigate" || h.move != (Navigate{Page: "p", Repository: "repo", Direction: "open", Target: "branch", ProjectionToken: "v"}) {
				t.Fatal(err, h.move)
			}
			checked++
		case "tree.expand":
			_, err := c.Prepare(h, []byte(`{"page":"p","repository":"repo","tree":"files","treeChanges":[{"target":"folder","expanded":true,"recursive":true}],"projectionToken":"v"}`))
			if err == nil || err.Error() != "expand" || !reflect.DeepEqual(h.expand, Expand{Page: "p", Repository: "repo", Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "folder", Expanded: true, Recursive: true}}, ProjectionToken: "v"}) {
				t.Fatal(err, h.expand)
			}
			if _, err := c.Prepare(h, []byte(`{"tree":"unknown"}`)); err == nil || err.Error() == "expand" {
				t.Fatal("unknown tree admitted")
			}
			checked++
		}
	}
	if checked != 2 {
		t.Fatal(checked)
	}
	yes, no := cmdexec.Bool(true), cmdexec.Bool(false)
	for _, v := range []Expand{{}, {Expanded: yes, Recursive: yes}, {Expanded: yes, TreeChanges: []cmdexec.DirectoryChange{{}}}, {Expanded: yes, Mode: "loaded"}, {Expanded: yes, Mode: "all", Target: "folder"}} {
		if v.CheckScope() == nil {
			t.Fatal("admitted invalid scope", v)
		}
	}
	for _, v := range []Expand{{Expanded: no, Mode: "all"}, {Expanded: yes, Target: "folder", Recursive: no}} {
		if err := v.CheckScope(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInteractionTargetsAFolderAndRemapsAStaleKey(t *testing.T) {
	row := Row{Folder: true, Target: "dir:BRANCHES:topic", Path: "topic", Group: Branches, Kind: "directory"}
	other := Row{Target: "refs/heads/main", Group: Branches, Kind: "branch"}
	rows := []Row{other, row}
	key := RowKey(row)
	if !strings.HasSuffix(key, ":topic") || KeyMatches(row, key[:len(key)-1]+"x") {
		t.Fatal("accepted a different path")
	}
	if err := (Navigate{Direction: "activate", Target: key}).Validate(rows, "", false); err != nil {
		t.Fatal(err)
	}
	if err := (Navigate{Direction: "close", Target: RowKey(other)}).Validate(rows, "", false); err != nil {
		t.Fatal(err)
	}
	if err := (Navigate{Direction: "next"}).Validate(nil, "", false); err != nil {
		t.Fatal(err)
	}
	project := func(State) []Row { return rows }
	state := State{}.WithCursor("retired").WithCollapsed(map[string]bool{"left": true, "right": false})
	// The native list and the command plan must agree on the starting row.
	// A missing key falls back to the first row. No selection starts before it.
	for _, cursor := range []string{"", "retired", RowKey(other), key} {
		from := state.WithCursor(cursor)
		plan, err := from.Prepare("next", "", nil, rows, nil, project)
		if err != nil {
			t.Fatal(err)
		}
		picked, reading, _ := plan.Install(from, Reading{})
		want := min(len(rows)-1, CursorIndex(rows, cursor)+1)
		if reading.Cursor() != want || picked.Cursor() != RowKey(rows[want]) {
			t.Error(cursor, want, reading, picked.Cursor())
		}
	}
	v, err := state.Prepare("", key, cmdexec.Bool(false), rows, nil, project)
	if err != nil {
		t.Fatal(err)
	}
	next, r, _ := v.Install(state, Reading{})
	if !next.Closed(row.Target) || next.Cursor() != key || r.Index() != 1 || r.Cursor() != 1 || r.Serial() != 1 || state.Closed(row.Target) {
		t.Fatal(next, r)
	}
	before, after := v.Targets(cmdkernel.Owner{}, "")
	if InteractionFact.In(before).ClosedCount != 1 || InteractionFact.In(after).ClosedCount != 2 {
		t.Fatal("counted recorded open folders")
	}
	again, err := next.Prepare("", key, cmdexec.Bool(true), rows, nil, project)
	if err != nil {
		t.Fatal(err)
	}
	changed := next.WithClosed("another", true)
	opened, reading, _ := again.Install(changed, r)
	if opened.Closed(row.Target) || reading.Serial() != r.Serial() {
		t.Fatal(opened, reading)
	}
	if effects := again.Effects(before, after); len(effects) != 1 || effects[0].Kind != "sidebar.expansion.applied" {
		t.Fatal(effects)
	}
	movement, err := state.Prepare("next", "", nil, rows, nil, project)
	if err != nil {
		t.Fatal(err)
	}
	moved, _, _ := movement.Install(changed, Reading{})
	if moved.Cursor() != key || !moved.Closed("another") {
		t.Fatal("cursor retained an unrelated numeric position or overwrote a newer expansion", moved)
	}
	empty, err := State{}.Prepare("next", "", nil, nil, nil, project)
	if err != nil {
		t.Fatal(err)
	}
	if out, r, _ := empty.Install(State{}, Reading{}); out.Cursor() != "" || r.Cursor() != -1 {
		t.Fatal(out, r)
	}
	var h fakeHost
	for _, c := range Feature().Commands {
		if c.Definition().ID == "tree.expand" {
			_, err := c.Prepare(&h, []byte(`{"tree":"sidebar","expanded":true}`))
			if err == nil || err.Error() != "expand" || h.expand.Tree != "sidebar" {
				t.Fatal(err, h.expand)
			}
		}
	}
	if SameIntent(nil, state.Checkpoint(r)) || StartMembership("", 1).Reading("", 1) {
		t.Fatal("absent ownership accepted")
	}
	if q := FullScope(gitread.Query{Skip: 1, Limit: 2, Text: "word"}); q.Skip != 0 || q.Limit != 0 || q.Text != "word" {
		t.Fatal(q)
	}
}

func TestKeyMatchesRejectsTruncatedFields(t *testing.T) {
	row := Row{Group: Branches, Kind: "directory", Target: "dir:topic", Path: "topic"}
	key := RowKey(row)
	for i := 0; i < len(key); i++ {
		if KeyMatches(row, key[:i]) {
			t.Fatal("truncated key resolved to directory", i)
		}
	}
	if !KeyMatches(row, key) {
		t.Fatal("full directory key did not resolve")
	}
}
