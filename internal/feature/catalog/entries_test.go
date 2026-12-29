package catalog

import (
	"slices"
	"testing"
	"xggit/internal/repocatalog"
)

func TestOpenChoicesDisambiguateVisibleSources(t *testing.T) {
	var c Engine
	c.OpenChoices(func(string, string) { t.Fatal("no catalog") })
	h := newHost(t)
	h.change(t, func(c *repocatalog.Catalog) {
		for _, id := range []string{"alpha", "beta", "old"} {
			e := c.Entries[id]
			e.Name = "same"
			c.Entries[id] = e
		}
	})
	var got []string
	h.engine.OpenChoices(func(source, label string) { got = append(got, source+"="+label) })
	if !slices.Equal(got, []string{"b-main=same · /beta", "c-main=文件", "a-main=same · /alpha"}) {
		t.Fatal(got)
	}
}
