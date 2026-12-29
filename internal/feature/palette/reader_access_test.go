package palette

import (
	"slices"
	"testing"

	"xggit/internal/stdreader"
)

func TestReaderAccessRequiresTheSameInstalledDefinition(t *testing.T) {
	if DefinitionReader(true, "edit", "edit", "edit", true) != nil || OutputReader(true, true) != nil {
		t.Fatal("live text")
	}
	if DefinitionReader(false, "edit", "edit", "edit", true) == nil || DefinitionReader(true, "edit", "other", "edit", true) == nil || DefinitionReader(true, "edit", "edit", "other", true) == nil || DefinitionReader(true, "edit", "edit", "edit", false) == nil || OutputReader(true, false) == nil || OutputReader(false, true) == nil {
		t.Fatal("lost reader ownership")
	}
}

func TestReaderAccessValidatesActiveSourceAndDetachesReading(t *testing.T) {
	draft := &Draft{ID: "edit", Reading: &stdreader.ReadingState{Y: 2}}
	b := Book{editing: "edit", drafts: map[string]*Draft{"edit": draft}}
	l := Library{open: true, selected: "edit"}
	p := State{open: true, id: "current", outputReading: &stdreader.ReadingState{Y: 3}}
	for _, c := range []struct {
		scope, source string
		output        bool
	}{{"definition", "other", true}, {"command-output", "", false}, {"unknown", "", true}} {
		if _, err := ResolveReader(c.scope, c.source, p, l, b, c.output); err == nil {
			t.Fatal(c)
		}
	}
	d, err := ResolveReader("definition", "edit", p, l, b, false)
	if err != nil || d.Source != "edit" || d.Draft == nil || d.Draft == draft || d.Reading.Y != 2 {
		t.Fatal(d, err)
	}
	d.Draft.Reading.Y = 4
	if draft.Reading.Y != 2 || d.Reading.Y != 2 {
		t.Fatal("reading shared with the draft")
	}
	out, err := ResolveReader("command-output", "", p, l, b, true)
	if err != nil || out.Draft != nil || out.Source != "current" || out.Reading.Y != 3 {
		t.Fatal(out, err)
	}
}
func TestLiveBodiesRetainsOnlyLoadedEditorsAndTheSeparateOutput(t *testing.T) {
	type editor struct {
		lifetime string
		ready    bool
	}
	b := Book{drafts: map[string]*Draft{"loaded": {}, "waiting": {}, "absent": {}}}
	docs := map[string]*editor{"loaded": {"a", true}, "waiting": {"b", false}, "closed": {"c", true}, "absent": nil}
	read := func(e *editor) (string, bool) { return e.lifetime, e.ready }
	if got := LiveBodies("r", true, b, docs, docs["closed"], read); !slices.Equal(got, []string{"r:definition:a"}) {
		t.Fatal(got)
	}
	if got := LiveBodies("r", false, b, docs, docs["closed"], read); !slices.Equal(got, []string{"r:command-output:c"}) {
		t.Fatal(got)
	}
	if got := LiveBodies("r", false, b, docs, nil, read); got != nil {
		t.Fatal(got)
	}
	if got := LiveBodies("r", true, Book{}, docs, nil, read); got != nil {
		t.Fatal(got)
	}
}
