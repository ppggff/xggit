package catalog

import (
	"testing"

	"xggit/internal/repocatalog"
)

func TestOpeningPinsKnownIdentityButAcceptsUnregisteredLocations(t *testing.T) {
	h := newHost(t)
	store := h.engine.Store()
	lookup := func(k string) (repocatalog.Reference, bool) { return store.ResolveFirst(k) }
	absent := CaptureOpening(store, "/new", lookup)
	if _, ok := absent.ClosedReading(false); ok || absent.Check(store, lookup) != nil {
		t.Fatal("unregistered path")
	}
	archived := CaptureOpening(store, "/old", lookup)
	if _, err := archived.ExpectedIdentity(); err == nil || err.Error() != "请先恢复已归档条目" {
		t.Fatal(err)
	}
	if archived.Check(store, lookup) == nil {
		t.Fatal("accepted archived target")
	}
	first := CaptureOpening(store, "/alpha", lookup)
	h.read(t, "alpha", "a-main")
	if err := first.Check(store, lookup); err != nil {
		t.Fatal(err)
	}
	v := CaptureOpening(store, "/alpha", lookup)
	if id, err := v.ExpectedIdentity(); err != nil || id == "" || v.Check(store, lookup) != nil {
		t.Fatal(id, err)
	}
	if ref, ok := v.ClosedReading(false); !ok || ref.SourceID != "a-main" {
		t.Fatal(ref)
	}
	if _, ok := v.ClosedReading(true); ok {
		t.Fatal("startup consulted closed reading")
	}
	moved := func(k string) (repocatalog.Reference, bool) {
		if k != "/alpha" {
			t.Fatalf("wrong lookup %s", k)
		}
		return lookup("/beta")
	}
	if err := v.Check(store, moved); err == nil || err.Error() != "仓库来源已变化，请重新选择" {
		t.Fatal(err)
	}
	if err := v.Check(nil, func(string) (repocatalog.Reference, bool) { return repocatalog.Reference{}, false }); err != nil {
		t.Fatal(err)
	}
	h.change(t, func(c *repocatalog.Catalog) {
		entry := c.Entries["alpha"]
		entry.Archived = true
		c.Entries["alpha"] = entry
	})
	if v.Check(store, lookup) == nil {
		t.Fatal("archived during discovery")
	}
}
