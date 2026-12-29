package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func frameCatalogFixture(t testing.TB, count int) (*App, *session) {
	t.Helper()
	a := stateScaleFixture("history", 1)
	s := a.current()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	useCatalog(a, store)
	legacy := repocatalog.LegacySnapshot{Repositories: []repocatalog.LegacyRepository{
		{Location: s.repo.Path, Path: s.repo.Path},
	}}
	for i := 1; i < count; i++ {
		path := fmt.Sprintf("/project/%d", i)
		legacy.Repositories = append(legacy.Repositories, repocatalog.LegacyRepository{Location: path, Path: path})
	}
	if err := store.Update(store.Revision(), nil, func(c *repocatalog.Catalog) error {
		return c.ImportLegacy(legacy)
	}); err != nil {
		t.Fatal(err)
	}
	return a, s
}

func TestCatalogFrameResolvesSavedSourceThenIdentityThenLocation(t *testing.T) {
	a, s := frameCatalogFixture(t, 3)
	c := a.catalog.Store().Snapshot()
	check := func(key string) {
		t.Helper()
		want, found := c.Resolve(key)
		if got, ok := a.catalogRefForSession(s); !found || !ok || got != want {
			t.Fatalf("expected reference for %q, got %v, %t", key, got, ok)
		}
	}
	check(s.repo.Path)
	s.repo.Common = "/project/1"
	check(s.repo.Common)
	other, _ := c.Resolve("/project/2")
	s.unavailable = savedPlaceholder(savedSession{SourceID: other.SourceID})
	check("/project/2")
	nextUnavailable := s.unavailable.Snapshot()
	nextUnavailable.SourceID = "gone"
	s.unavailable = savedPlaceholder(nextUnavailable)
	check(s.repo.Common)
	s.repo.Common, s.repo.Path = "/unknown/common", "/unknown"
	if _, ok := a.catalogRefForSession(s); ok {
		t.Fatal("unregistered session was resolved")
	}
}

func TestFramePreferenceKeyMatchesOriginalEncoding(t *testing.T) {
	for _, value := range []any{
		nil, json.RawMessage(`{"path": "<&>"}`), map[string]any{"b": []string{}, "a": []string(nil)},
		[]any{"\xff\u2028<未提交>", []search.Record{{Query: gitread.Query{Tips: []string{"A", "B"}}}}},
		[]any{strings.Repeat("long", 64<<10), math.NaN()},
	} {
		b, _ := json.Marshal(value)
		if got := cmdkernel.Key(value); got != fmt.Sprintf("%x", sha256.Sum256(b)) {
			t.Fatalf("changed key for %T", value)
		}
	}
}

func TestFrameControlArgumentsKeepCommandAndKeyEncodings(t *testing.T) {
	for _, v := range []encodingExample{
		{}, {Page: "历史<&>", Mode: "right"}, {Query: cmdexec.Text(""), Enabled: cmdexec.Bool(false)},
		{Commits: []string{"abc", "def"}, SelectionToken: "selection", Line: "42"},
		{Present: map[string]bool{"line": true}},
	} {
		original, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		want := string(original)
		if v.Present["line"] {
			want = `{"line":""}`
		}
		data, key := cmdexec.EncodeControlArgs(v)
		if string(data) != want || key != fmt.Sprintf("%x", sha256.Sum256(original)) {
			t.Fatalf("unexpected arguments %s or control key %s", data, key)
		}
	}
}

func TestCatalogFrameUsesCurrentMappingForLinkedPage(t *testing.T) {
	a, s := frameCatalogFixture(t, 2)
	store := a.catalog.Store()
	const path = "/linked-tree"
	s.pages.Append(newPage(&gitread.Repo{Path: path}, "linked", "history"))
	s.repo.Common = "/scale"
	parent, _ := store.Snapshot().Resolve(s.repo.Common)
	if got, ok := a.catalogLookup(path); !ok || got != parent {
		t.Fatal("linked page did not resolve to its owner")
	}
	if err := store.Update(store.Revision(), nil, func(c *repocatalog.Catalog) error {
		return c.ImportLegacy(repocatalog.LegacySnapshot{Repositories: []repocatalog.LegacyRepository{{Location: path, Path: path}}})
	}); err != nil {
		t.Fatal(err)
	}
	direct, ok := store.Snapshot().Resolve(path)
	if !ok || direct == parent {
		t.Fatal("fixture did not establish an independent source")
	}
	if got, ok := a.catalogLookup(path); !ok || got != direct {
		t.Fatal("older page mapping took priority over a direct reference")
	}
}

func BenchmarkFrameCatalogReference(b *testing.B) {
	for _, size := range []int{2, 100} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			a, s := frameCatalogFixture(b, size)
			want, ok := a.catalogRefForSession(s)
			if !ok {
				b.Fatal("fixture")
			}
			b.ReportAllocs()
			for b.Loop() {
				if got, ok := a.catalogRefForSession(s); !ok || got != want {
					b.Fatal("changed catalog reference")
				}
			}
		})
	}
}

func BenchmarkFrameHistoryToken(b *testing.B) {
	a := stateScaleFixture("history", 1)
	s := a.current()
	p := s.current()
	tips := make([]string, 1563)
	for i := range tips {
		tips[i] = fmt.Sprintf("%040x", i)
	}
	a.prefs.Searches = map[string][]search.Record{p.repo.Identity(): {
		{Query: gitread.Query{Tips: tips, Text: "fix"}},
		{Query: gitread.Query{Tips: tips, Text: "merge"}},
	}}
	want := a.historyFrameTokenForMenu(s, p, "menu")
	b.ReportAllocs()
	for b.Loop() {
		if got := a.historyFrameTokenForMenu(s, p, "menu"); got != want {
			b.Fatal("unstable history frame token")
		}
	}
}
