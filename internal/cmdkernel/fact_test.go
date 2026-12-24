package cmdkernel

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type shape struct {
	Name string `json:"name"`
	Size int    `json:"size,omitempty"`
}

var (
	lateFact  = NewFact[shape](1020, "late")
	earlyFact = NewFactWith(1010, "early", slices.Clone[[]string], slices.Equal[[]string])
)

func TestTargetWritesFactsInTheirPlaceBeforeCommonFields(t *testing.T) {
	target := Target{Facts: Facts{lateFact.Of(&shape{Name: "a<b"}), earlyFact.Of(&[]string{"x"}), lateFact.Of(nil)}, Owner: Owner{PageID: "p"}, ObjectIDs: []string{"c"}}
	got, err := json.Marshal(&target)
	if err != nil || string(got) != `{"early":["x"],"late":{"name":"a\u003cb"},"selectionCount":0,"owner":{"pageId":"p"},"commits":["c"]}` {
		t.Fatal(string(got), err)
	}
	// The caller's encoder decides how text is escaped.
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(target); err != nil || !strings.Contains(b.String(), `"a<b"`) {
		t.Fatal(b.String(), err)
	}
	if got, _ := json.Marshal(Target{}); string(got) != `{"selectionCount":0,"owner":{}}` {
		t.Fatal(string(got))
	}
}

func TestTargetFactsAreIndependentAfterCloneAndSet(t *testing.T) {
	first := Target{Facts: Facts{lateFact.Of(&shape{Name: "a"}), earlyFact.Of(&[]string{"x"})}}
	copied, cloned := first, first.Clone()
	lateFact.Set(&copied, &shape{Name: "b"})
	earlyFact.Set(&copied, nil)
	(*earlyFact.In(cloned))[0] = "y"
	if lateFact.In(first).Name != "a" || (*earlyFact.In(first))[0] != "x" || lateFact.In(copied).Name != "b" || earlyFact.In(copied) != nil {
		t.Fatal(first, copied)
	}
	if first.Equal(cloned) || first.Equal(copied) || !first.Equal(first.Clone()) || first.Equal(Target{}) || !(Target{Facts: Facts{lateFact.Of(nil)}}).Equal(Target{}) {
		t.Fatal("facts do not take part in equality")
	}
}

func TestFactRejectsLiveValuesAndSharedPlaces(t *testing.T) {
	refused := func(name string, define func()) {
		defer func() {
			if recover() == nil {
				t.Error(name, "was accepted")
			}
		}()
		define()
	}
	refused("function", func() {
		NewFactWith(1030, "f", func(v struct{ F func() }) struct{ F func() } { return v }, func(a, b struct{ F func() }) bool { return true })
	})
	refused("channel", func() { NewFact[struct{ C chan int }](1030, "c") })
	refused("interface", func() { NewFact[struct{ V any }](1030, "v") })
	refused("pointer without a copy", func() { NewFact[struct{ P *shape }](1030, "p") })
	refused("same place", func() { NewFact[shape](1020, "other") })
	refused("same name", func() { NewFact[shape](1030, "late") })
	refused("common field", func() { NewFact[shape](1030, "owner") })
}
