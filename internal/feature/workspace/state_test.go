package workspace

import (
	"reflect"
	"slices"
	"testing"
)

type fakeSession struct {
	path, source string
	pages        []int
}

func (f fakeSession) Source() string        { return f.source }
func (f fakeSession) Location() string      { return f.path }
func (f fakeSession) Detached() fakeSession { f.pages = slices.Clone(f.pages); return f }

func TestStartupOrderFocusAndPendingIdentity(t *testing.T) {
	var empty State[fakeSession]
	if empty.Paths() != nil || empty.Sessions() != nil || empty.Steered().Navigated() || empty.Pending("") || empty.Remaining(nil) != nil {
		t.Fatal("zero state")
	}
	if empty.WithSessions([]fakeSession{}).Sessions() == nil {
		t.Fatal("lost empty list")
	}
	records := []fakeSession{{"a", "first", []int{1}}, {"a", "second", []int{2}}, {"b", "third", []int{3}}, {"c", "", []int{4}}}
	s := Start(records, "b")
	paths := s.Paths()
	if !slices.Equal(paths, []string{"a", "a", "b", "c"}) || s.PendingCount() != 3 || !s.Pending("c") || s.Active() != "b" {
		t.Fatal("startup order", s)
	}
	paths[0] = "changed"
	records[0].path = "moved"
	records[0].pages[0] = 7
	for _, read := range [][]fakeSession{s.ForPath("a"), s.Sessions(), s.Remaining(nil)} {
		if read[0].path != "a" || read[0].pages[0] != 1 {
			t.Fatal("borrowed records", read)
		}
		read[0].path = "outside"
		read[0].pages[0] = 100
	}
	first, ok := s.First("a")
	if !ok || first.source != "first" || first.pages[0] != 1 || len(s.ForPath("a")) != 2 || s.ForPath("missing") != nil {
		t.Fatal("wrong source", first)
	}
	first.pages[0] = 200
	if v, ok := s.First("missing"); ok || v.pages != nil || s.Sessions()[0].pages[0] != 1 {
		t.Fatal("first lookup aliased a record")
	}
	remaining := s.Remaining([]fakeSession{{path: "b"}})
	if len(remaining) != 2 || remaining[0].source != "first" || remaining[1].path != "c" {
		t.Fatal("duplicate or lost pending", remaining)
	}
	next := s.Done("missing", "b", "c", "c")
	if next.PendingCount() != 1 || next.Pending("b") || next.Pending("c") || !next.Pending("a") || s.PendingCount() != 3 || len(next.Sessions()) != 4 || next.Active() != "b" {
		t.Fatal("wrong completion", next)
	}
	steered := next.Steered()
	if steered.Active() != "" || !steered.Navigated() || next.Navigated() || next.Active() != "b" || steered.ResetNavigation().Navigated() || !steered.Steered().Navigated() {
		t.Fatal("lost navigation choice")
	}
	if next.WithActive("").Steered().Navigated() || next.Done("a").Steered().Navigated() || next.WithPending().Remaining(nil) != nil {
		t.Fatal("invented startup destination")
	}
	if only := next.WithPending("b"); only.PendingCount() != 1 || !only.Pending("b") || next.Pending("b") {
		t.Fatal("pending set not replaced")
	}
}
func TestRememberMatchesSourceBeforeLocationAndKeepsOtherEntries(t *testing.T) {
	initial := []fakeSession{{"a", "x", nil}, {"a", "y", nil}, {"b", "z", nil}}
	s := Start(initial, "b")
	change := fakeSession{"b", "y", []int{4}}
	renamed := s.Remember(change)
	change.pages[0] = 5
	if !reflect.DeepEqual(s.Sessions(), initial) || !reflect.DeepEqual(renamed.Sessions(), []fakeSession{initial[0], {"b", "y", []int{4}}, initial[2]}) {
		t.Fatal("replaced by path despite identity", renamed)
	}
	legacy := s.Remember(fakeSession{"a", "", []int{6}})
	if legacy.Sessions()[0].source != "" || legacy.Sessions()[1].source != "y" || legacy.Sessions()[0].pages[0] != 6 {
		t.Fatal("wrong path fallback", legacy)
	}
	other := s.Remember(fakeSession{"a", "new", nil}).Remember(fakeSession{"c", "", nil})
	if len(other.Sessions()) != 5 || other.Sessions()[3].source != "new" || other.Sessions()[4].path != "c" || other.Active() != "b" || other.PendingCount() != 2 || !reflect.DeepEqual(s.Sessions(), initial) {
		t.Fatal("appending a reading changed the queue", other)
	}
}
func TestUnavailableKeepsItsRecordAcrossRetries(t *testing.T) {
	var missing Offline[fakeSession]
	if missing.Present() || missing.Source() != "" || missing.Reason() != "" || missing.Snapshot().pages != nil {
		t.Fatal("invented placeholder")
	}
	v := fakeSession{"a", "x", []int{1}}
	before := Unavailable(v).WithReason("first")
	after := before.WithReason("again")
	v.pages[0] = 2
	after.Snapshot().pages[0] = 3
	if !before.Present() || before.Source() != "x" || after.Snapshot().pages[0] != 1 || after.Reason() != "again" || before.Reason() != "first" || !after.SameRecord(before) || after.SameRecord(Unavailable(after.Snapshot())) || before.SameRecord(missing) {
		t.Fatal("placeholder rebound or changed")
	}
}

func TestCompletedRecordsAreExcludedAndUnrelatedOpensAreCheap(t *testing.T) {
	records := make([]fakeSession, 40)
	for i := range records {
		records[i].path = string(rune('A' + i))
	}
	s := Start(records, "A")
	completed := s.Done("A", "B")
	if out := completed.Remaining(nil); len(out) != len(records)-2 || out[0].path != "C" {
		t.Fatal("a finished reading reappeared", out)
	}
	if got := testing.AllocsPerRun(30, func() { _ = completed.Done("missing", "A") }); got != 0 {
		t.Fatalf("unrelated opens copied the full pending set: %v", got)
	}
	idle := s.WithPending()
	if got := testing.AllocsPerRun(30, func() { _ = idle.Remaining(records) }); got != 0 {
		t.Fatalf("steady-state checkpoint rebuilt startup index: %v", got)
	}
	a := idle.Remember(fakeSession{path: "A", pages: []int{1}})
	b := a.Remember(fakeSession{path: "B", pages: []int{2}})
	if first, ok := b.First("A"); !ok || first.pages[0] != 1 || len(b.Sessions()) != len(records) {
		t.Fatal("legacy entries without a source require equal paths")
	}
}
