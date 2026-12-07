package gitread

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHistoryFilterUnionPairsPathsAndDates(t *testing.T) {
	d, g := fixture(t)
	var ids []string
	for i, entry := range []struct{ path, date string }{
		{"a.txt", "2025-01-10T12:00:00Z"},
		{"b.txt", "2025-02-10T12:00:00Z"},
		{"a.txt", "2025-06-10T12:00:00Z"},
		{"b.txt", "2025-07-10T12:00:00Z"},
	} {
		t.Setenv("GIT_COMMITTER_DATE", entry.date)
		t.Setenv("GIT_AUTHOR_DATE", entry.date)
		write(t, d, entry.path, entry.date)
		g("add", ".")
		g("commit", "-m", entry.path+string(rune('0'+i)))
		ids = append(ids, g("rev-parse", "HEAD"))
	}
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, name := range []string{"index", "config", "HEAD"} {
		before[name], _ = os.ReadFile(filepath.Join(d, ".git", name))
	}
	q := Query{Tips: []string{r.Head}, Filters: []HistoryFilter{
		{Path: "a.txt", Since: "2025-01-01", Until: "2025-01-31"},
		{Path: "b.txt", Since: "2025-07-01", Until: "2025-07-31"},
		{Path: "b.txt", Since: "2025-07-01", Until: "2025-07-31"}, // overlap deduplicates
	}}
	ctx := context.Background()
	h, err := r.HistoryIndex(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{ids[3], ids[0]}
	if !reflect.DeepEqual(h.ids, want) {
		t.Fatalf("cross-paired or duplicate results: %v != %v", h.ids, want)
	}
	for i, id := range want {
		cs, more, e := h.Read(ctx, i, 1)
		if e != nil || len(cs) != 1 || cs[0].OID != id || more != (i == 0) {
			t.Fatal(cs, more, e)
		}
		pos, e := r.HistoryPosition(ctx, q, id)
		if e != nil || pos != i {
			t.Fatal(pos, e)
		}
	}
	cs, e := r.History(ctx, Query{Tips: q.Tips, Filters: q.Filters, Skip: 1, Limit: 1})
	if e != nil || len(cs) != 1 || cs[0].OID != ids[0] {
		t.Fatal(cs, e)
	}
	pos, e := r.HistoryPosition(ctx, q, ids[2])
	if e != nil || pos != -1 {
		t.Fatal("excluded target located", pos, e)
	}
	visible, e := r.HistoryReferences(ctx, q, []Ref{{Name: "yes", OID: ids[3]}, {Name: "no", OID: ids[2]}})
	if e != nil || !visible["yes"] || visible["no"] {
		t.Fatal(visible, e)
	}
	q.Filters[0].Path = "changed"
	if h.Matches(r, q) || h.query.Filters[0].Path != "a.txt" {
		t.Fatal("mutable query snapshot")
	}
	for name, b := range before {
		after, _ := os.ReadFile(filepath.Join(d, ".git", name))
		if !reflect.DeepEqual(b, after) {
			t.Fatal("read changed", name)
		}
	}
}

func TestHistoryFilterUnionKeepsCommonFileAndTextConstraints(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "a", "first")
	g("add", ".")
	g("commit", "-m", "keep root")
	root := g("rev-parse", "HEAD")
	write(t, d, "b", "second")
	g("add", ".")
	g("commit", "-m", "keep b")
	write(t, d, "a", "third")
	g("add", ".")
	g("commit", "-m", "exclude a")
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	q := Query{Tips: []string{r.Head}, Path: "a", Follow: true, Text: "keep", Filters: []HistoryFilter{{Since: "2000-01-01"}, {Path: "b"}}}
	h, e := r.HistoryIndex(context.Background(), q)
	if e != nil || !reflect.DeepEqual(h.ids, []string{root}) {
		t.Fatal(h, e)
	}
	q.Filters = []HistoryFilter{{Path: "../outside"}}
	if _, e = r.HistoryIndex(context.Background(), q); e == nil {
		t.Fatal("invalid condition path accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q.Filters = []HistoryFilter{{Path: "a"}, {Path: "b"}}
	if _, e = r.HistoryIndex(ctx, q); e == nil {
		t.Fatal("canceled union succeeded")
	}
}
