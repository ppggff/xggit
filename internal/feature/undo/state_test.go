package undo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdkernel"
)

// A small mutable payload exercises the same copy boundaries as a real saved
// document, without a session, window, storage service or command dispatcher.
type example struct {
	Meta Metadata
	Data []string
}

func (v example) Metadata() Metadata { return v.Meta }
func (v example) WithMetadata(m Metadata) example {
	v.Meta = m
	v.Meta.Group = CloneGroup(m.Group)
	v.Meta.Origin = CloneReference(m.Origin)
	v.Meta.Latest = CloneReference(m.Latest)
	return v
}
func (v example) Detached() example {
	v.Data = slices.Clone(v.Data)
	return v.WithMetadata(v.Meta)
}
func (v example) InversePayload() any { return v.Data }
func (v example) SavedEntry() any     { return v }
func record(id string) example {
	v := example{Meta: Metadata{ID: id, Kind: "edit"}, Data: []string{id, "unchanged"}}
	v.Meta.Origin = &Reference{Version: 1, OperationID: "op", CommandID: "edit.apply", ExecutionID: "execution", Sequence: 3, Effect: "edit.applied", Token: cmdkernel.StateToken{Run: "run", Revision: 41}, PayloadKey: Key(v)}
	return v
}
func cohort(count int) Group {
	return Group{Root: "root", Definition: "user.split", Revision: 1, Name: "changes", Count: count}
}
func stack(values ...example) State[example] { return Restore(Saved[example]{Undo: values}) }

func TestStackDetachedAtEveryBoundary(t *testing.T) {
	first, second := record("a"), record("b")
	initial := Saved[example]{Undo: []example{first}, Redo: []example{second}}
	s := Restore(initial)
	if !reflect.DeepEqual(s.Save(), initial) {
		t.Fatal("restore lost an endpoint")
	}
	initial.Undo[0].Data[0] = "bad"
	initial.Redo[0].Meta.Origin.Sequence = 77
	initial.Undo[0], initial.Redo[0] = example{}, example{}
	check := func() {
		t.Helper()
		if !reflect.DeepEqual(s.Save(), Saved[example]{Undo: []example{record("a")}, Redo: []example{record("b")}}) {
			t.Fatal("retained a caller's data", s.Save())
		}
	}
	check()
	for _, redo := range []bool{false, true} {
		top, ok := s.Top(redo)
		if !ok || s.Len(redo) != 1 || !s.Matches(redo, top) {
			t.Fatal(redo, top)
		}
		top.Data[1] = "outside"
		if s.Matches(redo, top) {
			t.Fatal("key check ignored")
		}
		entry := s.At(redo, 0)
		entry.Meta.Origin.Sequence++
		values := s.Entries(redo)
		values[0].Data[0] = "x"
		values[0] = example{}
		saved := s.Save()
		saved.Redo[0].Data[0] = "x"
		saved.Undo[0].Meta.Origin = nil
		check()
	}
	extra := record("c")
	pushed, ok := s.Push(extra)
	if !ok || pushed.Len(true) != 0 || !reflect.DeepEqual(pushed.Save().Undo, []example{record("a"), record("c")}) {
		t.Fatal(pushed.Save())
	}
	extra.Meta.Origin.Token.Run = "bad"
	extra.Data[0] = "bad"
	if !reflect.DeepEqual(pushed.At(false, 1), record("c")) {
		t.Fatal("push borrowed payload")
	}
	check()
	empty := State[example]{}
	if top, ok := empty.Top(true); ok || !reflect.DeepEqual(top, example{}) || empty.Matches(false, first) || empty.GroupRemaining(true) != 0 || empty.GroupEntries(false) != nil || Describe([]example{}) != nil {
		t.Fatal("empty stack has an inverse")
	}
}

func TestMoveReceiptAndProjection(t *testing.T) {
	c1, c2 := record("a"), record("b")
	s := stack(c1, c2)
	for _, redo := range []bool{false, true} {
		top, ok := s.Top(redo)
		if !ok || top.Meta.ID != "b" {
			t.Fatal("wrong cursor", top)
		}
		next := s.Move(redo, top)
		before := Target("repo", top)
		UndoFact.In(before).StateKey = "old"
		after := before.Clone()
		UndoFact.In(after).StateKey = "new"
		effect := s.Effect(next, redo, top, before, after)
		a, b := UndoFact.In(effect.Before), UndoFact.In(effect.After)
		from, to, kind := "past", "future", "undo.applied"
		p, f := 2, 0
		if redo {
			from, to, kind = "future", "past", "redo.applied"
			p, f = 1, 1
		}
		want := Transition{EntryID: "b", Kind: "edit", Repository: "repo", PayloadKey: Key(c2), Origin: c2.Meta.Origin, StateKey: "old", Position: from, Past: p, Future: f}
		if effect.Kind != kind || !reflect.DeepEqual(*a, want) || UndoFact.In(before).EntryID != "" {
			t.Fatalf("before %#v", a)
		}
		want.Past, want.Future, want.Position, want.StateKey = 3-p, 1-f, to, "new"
		if !reflect.DeepEqual(*b, want) || !b.equal(want) || a.equal(want) {
			t.Fatalf("after %#v", b)
		}
		if a.Origin == b.Origin || a.Origin == top.Meta.Origin || b.Origin == top.Meta.Origin {
			t.Fatal("mutable shared association")
		}
		clone := effect.After.Clone()
		UndoFact.In(clone).Origin.Sequence = 100
		if b.Origin.Sequence != 3 {
			t.Fatal("fact leaked")
		}
		top.Data[0] = "bad"
		if !next.Matches(!redo, c2) || !s.Matches(redo, c2) || next.Len(false) != want.Past || next.Len(true) != want.Future {
			t.Fatal(s.Save(), next.Save())
		}
		latest := *record("b").Meta.Origin
		latest.CommandID = "history.undo"
		latest.Effect = "undo.applied"
		if redo {
			latest.CommandID = "history.redo"
			latest.Effect = "redo.applied"
		}
		for _, bad := range []struct{ id, kind, key string }{{"x", "edit", Key(c2)}, {"b", "x", Key(c2)}, {"b", "edit", "wrong"}} {
			ref := latest
			ref.PayloadKey = bad.key
			if got := next.Linked(!redo, bad.id, bad.kind, ref); !reflect.DeepEqual(got, next) {
				t.Fatal("unrelated receipt linked")
			}
		}
		s = next.Linked(!redo, "b", "edit", latest)
		updated, _ := s.Top(!redo)
		original, _ := next.Top(!redo)
		if !reflect.DeepEqual(original.Meta.Latest, c2.Meta.Latest) || updated.Meta.Latest == nil || *updated.Meta.Latest != latest || !SamePayload(original, updated) {
			t.Fatal("bad receipt binding", updated.Meta)
		}
		if redo {
			break
		}
		c2 = updated
	}
	if zero := (State[example]{}).Linked(true, "a", "edit", Reference{}); zero.Len(true) != 0 {
		t.Fatal("invented receipt")
	}
}

func TestGroupPlanIsBoundToACompleteContiguousSuffix(t *testing.T) {
	first, second, third := record("1"), record("2"), record("3")
	s := stack(first, second, third)
	g := cohort(2)
	for _, tc := range []struct {
		ids   []string
		count int
	}{{nil, 0}, {[]string{"0", "1", "2", "3"}, 4}, {[]string{"2", "3"}, 1}, {[]string{"9", "3"}, 2}, {[]string{"2", "9"}, 2}, {make([]string, Capacity+1), Capacity + 1}} {
		if !reflect.DeepEqual(s.Seal(tc.ids, cohort(tc.count)), s) {
			t.Fatal("sealed incorrect suffix", tc)
		}
	}
	orphan := second
	orphan.Meta.Origin = nil
	if broken := stack(orphan, third).Seal([]string{"2", "3"}, g); broken.GroupRemaining(false) != 0 {
		t.Fatal("sealed without origin")
	}
	sealed := s.Seal([]string{"2", "3"}, g)
	if s.GroupEntries(false) != nil || sealed.GroupRemaining(false) != 2 || sealed.GroupEntries(true) != nil {
		t.Fatal(sealed.Save())
	}
	plan := sealed.GroupEntries(false)
	if len(plan) != 2 || plan[0].Meta.ID != "3" || plan[1].Meta.ID != "2" || *plan[0].Meta.Group != g || *plan[1].Meta.Group != g {
		t.Fatal(plan)
	}
	if !sealed.Matches(false, plan[0]) || sealed.Matches(false, third) || sealed.Matches(false, plan[1]) {
		t.Fatal("endpoint check skipped")
	}
	split := sealed.Move(false, plan[0])
	plan[0].Meta.Group.Root = "bad"
	plan[1].Data[0] = "bad"
	if sealed.Matches(false, plan[0]) || sealed.GroupRemaining(false) != 2 || split.GroupRemaining(false) != 1 || split.GroupRemaining(true) != 1 || !reflect.DeepEqual(split.Normalized(), split) {
		t.Fatal("moved group lost its endpoints")
	}
	saved := split.Save()
	saved.Redo[0].Meta.Group.Name = "damaged"
	for _, invalid := range []State[example]{Restore(saved), stack(split.At(false, 1))} {
		fixed := invalid.Normalized()
		if fixed.GroupRemaining(false) != 0 || fixed.GroupRemaining(true) != 0 || fixed.Len(false) != invalid.Len(false) || fixed.Len(true) != invalid.Len(true) || invalid.GroupRemaining(false) == 0 {
			t.Fatal("invalid group was preserved or payload lost")
		}
	}
	large := record("too-big")
	large.Data = []string{strings.Repeat("x", PayloadLimit)}
	for _, entry := range []example{record("ok"), large} {
		next, ok := split.Push(entry)
		if ok != (entry.Meta.ID == "ok") || next.Len(true) != 0 || next.At(false, 1).Meta.Group != nil || !reflect.DeepEqual(next.At(false, 1).Data, second.Data) || split.GroupRemaining(true) != 1 {
			t.Fatal("discarded redo branch left a partial group")
		}
	}
	unrelated := split.At(false, 1)
	unrelated.Meta.Group.Root = "other"
	remaining, _ := Restore(Saved[example]{Undo: []example{unrelated}, Redo: split.Entries(true)}).Push(first)
	if remaining.At(false, 0).Meta.Group == nil {
		t.Fatal("removed unrelated root")
	}
	bounded := stack(first, second).Seal([]string{"1", "2"}, g)
	for i := 2; i < Capacity; i++ {
		bounded, _ = bounded.Push(record(fmt.Sprint(i + 1)))
	}
	final, ok := bounded.Push(record("last"))
	if !ok || final.Len(false) != Capacity || final.At(false, 0).Meta.ID != "2" || final.At(false, 0).Meta.Group != nil || final.At(false, Capacity-1).Meta.ID != "last" || bounded.At(false, 0).Meta.Group == nil {
		t.Fatal("bad eviction")
	}
}

func TestSummaryIncludesBothTopEntriesAndRemainingCounts(t *testing.T) {
	g := cohort(2)
	c1, c2 := record("a"), record("b")
	s := stack(c1, c2).Seal([]string{"a", "b"}, g)
	top, _ := s.Top(false)
	split := s.Move(false, top)
	x := split.Summary(true)
	a, b := split.At(false, 0), split.At(true, 0)
	data, _ := json.Marshal([]any{a, b, 1, 1})
	want := fmt.Sprintf("%x", sha256.Sum256(data))
	if x.Digest != want || !x.Busy || x.Past != 1 || x.Future != 1 || x.NextUndo.ID != "a" || x.NextRedo.ID != "b" || x.NextUndo.GroupRemaining != 1 || x.NextRedo.GroupRemaining != 1 || !x.NextUndo.Linked || x.NextRedo.PayloadKey != Key(c2) || x.NextUndo.Kind != "edit" || x.NextUndo.Latest != nil || *x.NextRedo.Origin != *b.Meta.Origin || *x.NextRedo.Group != g {
		t.Fatal(x)
	}
	token := x.WithToken("r", "repo", 23, 7)
	if token.Token != cmdkernel.Key([]any{"r", "repo", 23, 7, want, true}) || x.Token != "" {
		t.Fatal("wrong projection token")
	}
	x.NextRedo.Group.Root = "bad"
	x.NextUndo.Origin.Version = 0
	if got := split.Summary(false); got.NextUndo.Origin.Version != 1 || got.NextRedo.Group.Root != "root" || got.Digest != want || got.Busy {
		t.Fatal("summary aliases payload")
	}
	empty := State[example]{}.Summary(false)
	if empty.NextUndo != nil || empty.NextRedo != nil || empty.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte("[0,0]"))) {
		t.Fatal(empty)
	}
}

func TestMoveKeepsTheWholeOppositeStackAndEachGroup(t *testing.T) {
	a, b, c := record("a"), record("b"), record("c")
	current := Restore(Saved[example]{Undo: []example{a}, Redo: []example{c, b}})
	redone := current.Move(true, b)
	if !reflect.DeepEqual(redone.Save(), Saved[example]{Undo: []example{a, b}, Redo: []example{c}}) || !reflect.DeepEqual(redone.Move(false, b), current) {
		t.Fatal(redone.Save())
	}
	x, y := cohort(3), cohort(2)
	y.Root = "other"
	if SameGroup(nil, &x) || SameGroup(&x, nil) || SameGroup(&x, &y) {
		t.Fatal("missing or changed group compared equal")
	}
	a.Meta.Group = &x
	b.Meta.Group = &y
	c.Meta.Group = &x
	s := Restore(Saved[example]{Undo: []example{a, b, c}, Redo: []example{b, c}})
	v, ok := s.Push(record("new"))
	if !ok || !reflect.DeepEqual(v.Entries(false), []example{record("a"), record("b"), record("c"), record("new")}) {
		t.Fatal("failed to clear both discarded roots", v.Save())
	}
	s = stack(a, b, c)
	v = s.Normalized()
	if !reflect.DeepEqual(v.Entries(false), []example{record("a"), record("b"), record("c")}) {
		t.Fatal("failed to clear invalid groups")
	}
	var tooMany []example
	var ids []string
	for i := 0; i <= Capacity; i++ {
		id := fmt.Sprint(i)
		ids = append(ids, id)
		tooMany = append(tooMany, record(id))
	}
	loaded := stack(tooMany...)
	if loaded.Seal(ids, cohort(len(ids))).GroupRemaining(false) != 0 {
		t.Fatal("sealed an oversized recovered suffix")
	}
}
