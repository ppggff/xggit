package sidebar

import (
	"testing"

	"xggit/internal/gitread"
)

func TestReferenceCacheRetiresIndexAndOrderOnInPlaceEdits(t *testing.T) {
	refs := []gitread.Ref{{Name: "refs/remotes/origin/main", Kind: "remote", OID: "first"}, {Name: "refs/remotes/origin/other", Kind: "remote", OID: "second"}}
	trees := []gitread.Worktree{{Path: "/main"}}
	var v ReferenceCache
	v.Refresh(refs, trees)
	before, key := v.Index, v.Token()
	if key == "" || len(v.remoteGroups) != 1 {
		t.Fatal(key, v.remoteGroups)
	}
	order := v.Order(State{}, refs, nil, RefOrder{})
	v.Refresh(refs, trees)
	if v.Index != before || v.Token() != key || v.order != order || !order.Present() {
		t.Fatal("unchanged source rebuilt")
	}
	refs[0].OID = "updated"
	v.Refresh(refs, trees)
	if v.Token() == key || v.Index == before || v.order.Present() {
		t.Fatal("stale reference")
	}
	key = v.Token()
	trees[0].Path = "/new"
	v.Refresh(refs, trees)
	if v.Token() == key {
		t.Fatal("stale worktree")
	}
	var groups []string
	v.SuggestGroups(State{}, func(group string) { groups = append(groups, group) })
	if len(groups) != len(v.Describe(Projection{}, State{}).Preferences.Groups) {
		t.Fatal(groups)
	}
	_ = v.Page(Projection{}, State{}, "token")
	_ = v.Describe(Projection{}, State{})
}
