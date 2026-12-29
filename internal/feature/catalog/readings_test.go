package catalog

import (
	"slices"
	"testing"

	"xggit/internal/repocatalog"
)

type readingSample struct {
	entry, source, path, body string
	pages                     int
}

func (v readingSample) Source() string              { return v.source }
func (v readingSample) Location() string            { return v.path }
func (v readingSample) CatalogEntry() (string, int) { return v.entry, v.pages }
func (v readingSample) WithCatalogSource(ref repocatalog.Reference) readingSample {
	v.entry, v.source = ref.EntryID, ref.SourceID
	return v
}
func TestReadingsPreferLongestDefaultWhileRetainingOtherSources(t *testing.T) {
	main := readingSample{source: "a-main", path: "/alpha", body: "short", pages: 1}
	other := readingSample{path: "/alpha-2", body: "inactive"}
	archived := readingSample{source: "o-main", path: "/old", body: "archived"}
	missing := readingSample{path: "/gone", body: "missing"}
	best := main
	best.pages, best.body = 4, "long"
	same := best
	same.body = "same length"
	c := example()
	var r Readings[readingSample]
	open, active := r.Restore(c, []readingSample{other, main, best, same, archived, missing}, "/alpha-2", nil)
	if active != "/alpha" || !slices.Equal(open, []readingSample{best, missing}) {
		t.Fatal(open, active)
	}
	if !slices.Equal(r.Keys(), []string{"alpha/a-other", "old/o-main"}) {
		t.Fatal(r.Keys())
	}
	for key, want := range map[string]readingSample{"alpha/a-other": other, "old/o-main": archived} {
		v := r.Capture()[key]
		if v.body != want.body || v.path != want.path || v.entry == "" || v.source == "" {
			t.Fatal(v)
		}
	}
	r.Install(nil)
	open, active = r.Restore(c, []readingSample{other}, "unrelated", func(path string) readingSample { return readingSample{path: path} })
	if active != "unrelated" || len(open) != 1 || open[0].entry != "alpha" || open[0].source != "a-main" || open[0].path != "/alpha" {
		t.Fatal(open, active)
	}
	r.Install(map[string]readingSample{"legacy": best})
	open, active = r.Restore(c, []readingSample{other}, "/alpha-2", nil)
	if active != "/alpha" || !slices.Equal(open, []readingSample{best}) {
		t.Fatal(open, active)
	}
}
func TestReadingsRetireOnlyTheResolvedSource(t *testing.T) {
	var r Readings[readingSample]
	if r.Capture() != nil || r.Keys() == nil {
		t.Fatal("empty representation")
	}
	main := readingSample{entry: "alpha", source: "a-main", path: "/alpha", body: "first"}
	other := readingSample{entry: "alpha", source: "a-other", path: "/alpha-2", body: "second"}
	r.Remember([]readingSample{{path: "/alpha"}, other, main}, "/alpha")
	if got, ok := r.Find(repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}, nil); !ok || got != main {
		t.Fatal(got, ok)
	}
	r.Install(map[string]readingSample{"a": main, "duplicate": main, "b": other, "gone": {source: "retired"}})
	store := newHost(t).engine.Store()
	delete(r.Capture(), "b")
	r.Forget(nil, "/alpha")
	r.Forget(store, "/gone")
	if len(r.Keys()) != 4 {
		t.Fatal("unrelated key removed")
	}
	r.Forget(store, "/alpha")
	if !slices.Equal(r.Keys(), []string{"b", "gone"}) {
		t.Fatal(r.Keys())
	}
}
