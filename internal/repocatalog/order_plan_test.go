package repocatalog

import "testing"

func TestVisibleMovePlanPreservesHiddenEntriesAndOwner(t *testing.T) {
	c := New()
	c.Sort = "custom"
	for i, id := range []string{"first", "hidden", "last", "other"} {
		group := "one"
		if id == "other" {
			group = "two"
		}
		source := id + "-source"
		c.Entries[id] = Entry{ID: id, Name: id, Group: group, Order: i, DefaultSourceID: source, Sources: map[string]Source{source: {ID: source}}}
	}
	before := c.Clone()
	visible := []string{"first", "last", "other"}
	next, err := PlanVisibleMove(c, "first-source", "down", visible)
	if err != nil {
		t.Fatal(err)
	}
	if next.Entries["first"].Order != 2 || next.Entries["hidden"].Order != 1 || next.Entries["last"].Order != 0 || next.Entries["other"].Order != 3 {
		t.Fatal("hidden position or unrelated group changed")
	}
	if c.Entries["first"].Order != before.Entries["first"].Order || visible[0] != "first" {
		t.Fatal("plan wrote its inputs")
	}
	e := next.Entries["first"]
	s := e.Sources["first-source"]
	s.CanonicalIdentity = "external"
	e.Sources[s.ID] = s
	if c.Entries["first"].Sources[s.ID].CanonicalIdentity != "" {
		t.Fatal("candidate leaked source map")
	}
	for _, test := range []struct {
		key, direction string
		visible        []string
	}{{"first", "up", visible}, {"last", "down", visible}, {"first", "sideways", visible}, {"first", "down", []string{"first", "missing"}}, {"first", "down", []string{"first", "first", "last"}}} {
		if _, err := PlanVisibleMove(c, test.key, test.direction, test.visible); err == nil {
			t.Fatal("invalid move accepted", test.key, test.direction)
		}
	}
	c.Sort = "name"
	if _, err := PlanVisibleMove(c, "first", "down", visible); err == nil {
		t.Fatal("move accepted outside custom ordering")
	}
}
