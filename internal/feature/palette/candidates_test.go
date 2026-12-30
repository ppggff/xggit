package palette

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
)

func TestOffersKeepEmptyOverridesAndBoundTheVisibleHistory(t *testing.T) {
	var offer Offer[int]
	offer = offer.For("target", 1).For("revision", 2)
	resolve := func(id int) Candidates {
		if id == 2 {
			return Candidates{}
		}
		if id != 1 {
			t.Fatal(id)
		}
		return Candidates{IDs: Ranked("z", func(out *Suggestions) { out.Add("a", "z") })}
	}
	if got := offer.Candidates("revision", resolve, nil, Sources{}).IDs; got != nil {
		t.Fatal(got)
	}
	if got := offer.Candidates("target", resolve, nil, Sources{}).IDs; !slices.Equal(got, []string{"a", "z"}) {
		t.Fatal(got)
	}
	if SuggestionLabel("raw", false, nil) != "raw" || SuggestionLabel("raw", true, func(string) string { return "label" }) != "label" {
		t.Fatal("label")
	}
	override := offer.For("target", 2)
	if got := override.Candidates("target", resolve, nil, Sources{}).IDs; got != nil {
		t.Fatal("last provider lost", got)
	}
	if id, ok := offer("target"); !ok || id != 1 {
		t.Fatal("earlier registration mutated", id, ok)
	}
	calls := 0
	site := Sources{
		Repositories: 1, Repository: func(int) string { return "r" }, Pages: func(int) int { return 1 }, Page: func(int, int) string { return "page1" },
		Paths: func(add func(string)) { add("path") }, Requests: func() []string { return []string{"req"} },
		Target: func() TargetChoices {
			return TargetChoices{Refs: []gitread.Ref{{Name: "branch", OID: "oid"}}, HasPage: true, Selected: "a", Old: "b", New: "c", Count: 200, Commit: func(i int) string { calls++; return fmt.Sprint(i) }}
		},
	}
	for name, count := range map[string]int{"target": 101, "revision": 4, "repository": 1, "page": 1, "path": 1, "adapter": 3, "requestId": 1, "other": 0} {
		got := (Offer[int])(nil).Candidates(name, nil, func(string) string { return "" }, site).IDs
		if len(got) != count {
			t.Fatal(name, len(got))
		}
	}
	if calls != 100 {
		t.Fatal(calls)
	}
	if got := offer.Candidates("path", nil, func(string) string { return "" }, site).IDs; !slices.Equal(got, []string{"path"}) {
		t.Fatal(got)
	}
}

func TestSpecializedCandidatesRespectKindAndAvailability(t *testing.T) {
	refs := []gitread.Ref{{Kind: "tag", Name: "t", ObjectOID: "object"}, {Kind: "branch", Name: "wrong"}}
	c := TargetChoices{Refs: refs, Count: 1, Commit: func(int) string { return "commit" }}
	stars := []bookmark.Bookmark{{Kind: "tag", Target: "fav", Path: "file"}, {Kind: "branch", Target: "other", Path: "otherfile"}}
	out := NewSuggestions("")
	c.Favorites(out, stars, "tag", false)
	if !slices.Equal(out.Values(), []string{"fav"}) {
		t.Fatal("move included unstarred targets")
	}
	out = NewSuggestions("")
	c.Favorites(out, stars, "tag", true)
	c.Favorites(out, stars, "commit", true)
	out.FavoritePaths(stars, "tag", "fav")
	out.Stashes([]gitread.Ref{{Name: "stash", OID: "id"}})
	out.Tags(refs, false)
	out.Tags(refs, true)
	out.Worktrees([]gitread.Worktree{{Path: "dir"}})
	out.Folders("sidebar", func(add func(string)) { add("s") }, nil)
	out.Folders("files", nil, func(add func(string)) { add("f") })
	want := []string{"commit", "dir", "f", "fav", "file", "id", "object", "s", "stash", "t"}
	if got := out.Values(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if got := CandidateIDs(2, func(i int) string { return fmt.Sprint(2 - i) }); !slices.Equal(got, []string{"2", "1"}) {
		t.Fatal(got)
	}
	if got := BusyJobNames(4, func(i int) (string, bool) { return []string{"z", "a", "z", "x"}[i], i != 3 }); !slices.Equal(got, []string{"a", "z"}) {
		t.Fatal(got)
	}
	if got := EnabledTargets(2, func(i int) (string, string) { return fmt.Sprint(i), []string{"disabled", ""}[i] }); !slices.Equal(got, []string{"1"}) {
		t.Fatal(got)
	}
}
