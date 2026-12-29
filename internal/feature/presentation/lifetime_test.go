package presentation

import (
	"fmt"
	"iter"
	"maps"
	"strings"
	"testing"
)

func TestEditorLifetimeUsesOwnerAndScene(t *testing.T) {
	one := func() uint64 { return 7 }
	f := FieldSources{
		Page:       func(id string) (FieldPage, bool) { return FieldPage{1, 2, 3, 4}, id == "p" },
		Repository: func(id string) (uint64, bool) { return 5, id == "root/a" },
		Theme:      func(run, key string) string { return run + key },
		Catalog:    func(run string) string { return run + "catalog" },
		Versions:   func(run string) string { return run + "files" },
		Settings:   func(run string) string { return run + "settings" },
		Form:       func() (uint64, string) { return 6, "open" },
		Library:    one, Operations: one, Diagnostic: one, Navigator: one, Connections: one,
	}
	for key, want := range map[string]string{
		"page/p/search-records": "r:1:2:3", "page/p/toc": "r:1:2:4", "page/p/source": "r:1:2:0",
		"page/q/toc": "r:unmounted-page", "repo/root/a/sidebar": "r:5", "repo/q/sidebar": "r",
		"theme/x": "rtheme/x", "catalog/x": "rcatalog", "profile/x": "rcatalog", "version-files/x": "rfiles",
		"commands/argument/x": "r:form:6:open", "command-library/query": "r:command-library:7", "operations/filter": "r:operations:7",
		"diagnostic/query": "r:diagnostic:7", "navigator": "r:navigator:7", "settings/a": "rsettings", "ssh/x": "r:7", "other": "r",
	} {
		if got := f.Lifetime("r", key); got != want {
			t.Errorf("%s got %q want %q", key, got, want)
		}
	}
}

func TestFieldOwnerPrefersCurrentOpenThenParkedBeforeOtherRepositories(t *testing.T) {
	repos := []int{0, 1, 2, 3}
	at := func(i int) int { return repos[i] }
	tabs := map[int][]int{1: {1}, 2: {0, 2}, 3: {4}}
	parked := map[int]map[string]int{2: {"x": 3, "absent": 0}}
	ids := []string{"", "shared", "shared", "parked", "parked"}
	visits, scans := 0, 0
	find := func(front int, id string) (int, int, bool) {
		return FieldOwner(front, len(repos), at, func(s int) (int, bool) {
			visits++
			return FieldTarget(id, len(tabs[s]), func(i int) int { return tabs[s][i] }, func() iter.Seq2[string, int] { scans++; return maps.All(parked[s]) }, func(p int) string {
				if p == 0 {
					t.Fatal("nil tab")
				}
				return ids[p]
			})
		})
	}
	if s, p, ok := find(2, "shared"); !ok || s != 2 || p != 2 || visits != 1 || scans != 0 {
		t.Fatal(s, p, ok, visits, scans)
	}
	if s, p, ok := find(2, "parked"); !ok || s != 2 || p != 3 || scans != 1 {
		t.Fatal(s, p, ok, scans)
	}
	if s, p, ok := find(0, "shared"); !ok || s != 1 || p != 1 {
		t.Fatal(s, p, ok)
	}
	if s, p, ok := find(3, "shared"); !ok || s != 1 || p != 1 {
		t.Fatal(s, p, ok)
	}
	visits = 0
	if s, p, ok := find(2, "absent"); ok || s != 0 || p != 0 || visits != 3 {
		t.Fatal(s, p, ok, visits)
	}
}

func TestTextLifetimesKeepFullWidthAndArbitraryRunIDs(t *testing.T) {
	for _, id := range []string{"", "r:a", strings.Repeat("文", 80)} {
		for _, page := range []FieldPage{{}, {1, 2, 3, 4}, {^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}} {
			f := FieldSources{Page: func(string) (FieldPage, bool) { return page, true }}
			got := f.Lifetime(id, "page/p/toc")
			if got != fmt.Sprintf("%s:%d:%d:%d", id, page.Repository, page.Page, page.Outline) {
				t.Fatal(got)
			}
		}
	}
}
