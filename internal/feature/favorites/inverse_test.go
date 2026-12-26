package favorites

import (
	"slices"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
)

func TestInverseUsesMembershipAndPreservesOtherOrder(t *testing.T) {
	f := Feature()
	if len(f.Inverses) != 1 || len(f.Policies) != 1 || f.Policies[0].ID != f.Commands[0].Definition().Undo || !slices.Equal(f.Policies[0].Kinds, []string{"favorite"}) {
		t.Fatal("unregistered inverse")
	}
	r := f.Inverses[0].(Inverse)
	a, b, c := bookmark.Bookmark{Target: "a"}, bookmark.Bookmark{Target: "b"}, bookmark.Bookmark{Target: "c"}
	old := []bookmark.Bookmark{a, c}
	present := []bookmark.Bookmark{a, b, c}
	var before, after cmdkernel.Target
	FavoriteFact.Set(&before, Describe(old, b))
	FavoriteFact.Set(&after, Describe(present, b))
	if r.Kind() != "favorite" || r.Origin() != "favorite.applied" || !r.Matches(cmdkernel.Effect{Kind: r.Origin(), Before: before, After: after}) {
		t.Fatal("failed to link real publication")
	}
	for _, e := range []cmdkernel.Effect{{Kind: "other", Before: before, After: after}, {Kind: r.Origin(), Before: before}, {Kind: r.Origin(), After: after}} {
		if r.Matches(e) {
			t.Fatal("linked unrelated publication")
		}
	}
	for _, was := range []bool{false, true} {
		for _, redo := range []bool{false, true} {
			from, want := old, present
			if was == redo {
				from, want = present, old
			}
			if r.Blocked(from, b, was, redo) != "" || r.Blocked(want, b, was, redo) == "" {
				t.Fatal(was, redo)
			}
			if _, ok := r.Restore(want, b, was, redo, 0); ok {
				t.Fatal("duplicate or stale change")
			}
			next, ok := r.Restore(from, b, was, redo, 1)
			if !ok || !slices.Equal(next, want) {
				t.Fatal("wrong direction", was, redo, next)
			}
			next[0].Target = "bad"
			if from[0] != a {
				t.Fatal("edited current preferences in place")
			}
		}
	}
	if _, ok := r.Restore(old, b, true, false, -1); ok {
		t.Fatal("negative index")
	}
	if got, ok := r.Restore(old, b, true, false, 8); !ok || !slices.Equal(got, []bookmark.Bookmark{a, c, b}) {
		t.Fatal("lost shortened order", got)
	}
}
