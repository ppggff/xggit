package stdreader

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestFindSummaryLookupRequiresAllSearchInputs(t *testing.T) {
	sel := editor.Selection{Head: 3}
	r := ReadingState{FindOpen: true, Find: "one", Selections: []editor.Selection{sel}, FindScope: []editor.Selection{{Head: 11}}}
	var cache FindSummaryCache
	if _, _, _, ok := cache.Lookup(r, sel); ok {
		t.Fatal("empty cache matched")
	}
	state := &State{State: editor.State{Buffer: editor.NewBuffer("one One one"), ReadOnly: true}}
	state.RestoreReading(r)
	if count, current, message := cache.Summary(state.ReadingControl()); count != 3 || current != 0 || message != "" {
		t.Fatal(count, current, message)
	}
	for _, change := range []func(*ReadingState){
		func(p *ReadingState) { p.Find = "other" },
		func(p *ReadingState) { p.WholeWord = true },
		func(p *ReadingState) { p.Regex = true },
		func(p *ReadingState) { p.InSelection = true },
		func(p *ReadingState) { p.CaseSensitive = true },
		func(p *ReadingState) { p.FindScope = nil },
	} {
		altered := r
		change(&altered)
		if _, _, _, ok := cache.Lookup(altered, sel); ok {
			t.Fatalf("matched changed search %#v", altered)
		}
	}
	if _, _, _, ok := cache.Lookup(r, editor.Selection{Anchor: 3}); ok {
		t.Fatal("changed primary selection matched")
	}
	r.FindScope[0].Head = 4
	if _, _, _, ok := cache.Lookup(r, sel); ok {
		t.Fatal("cache retained mutable scope")
	}
	r.FindScope[0].Head = 11
	r.Y = 250
	if count, current, message, ok := cache.Lookup(r, sel); !ok || count != 3 || current != 0 || message != "" {
		t.Fatal("a miss or scrolling invalidated a cached result", count, current, message, ok)
	}
}
