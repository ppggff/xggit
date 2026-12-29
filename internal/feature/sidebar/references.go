package sidebar

import (
	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

// ReferenceCache is one complete, versioned view of a repository's refs and
// worktrees. Only derived data lives here. New source data invalidates the
// common sort order and remote group list together with the badge index.
type ReferenceCache struct {
	*refname.Index
	token        string
	remoteGroups []string
	order        RefOrder
}

func (v *ReferenceCache) Refresh(refs []gitread.Ref, trees []gitread.Worktree) {
	if v.Matches(refs, trees) {
		return
	}
	next := ReferenceCache{Index: refname.NewIndex(refs, trees), token: cmdkernel.Key([]any{refs, trees})}
	groups := map[string]bool{}
	for _, r := range refs {
		if r.Kind == "remote" {
			groups[GroupID(refname.Group(r))] = true
		}
	}
	for id := range groups {
		next.remoteGroups = append(next.remoteGroups, id)
	}
	*v = next
}

func (v *ReferenceCache) Token() string { return v.token }

func (v *ReferenceCache) Order(state State, live []gitread.Ref, favorites []bookmark.Bookmark, cached RefOrder) RefOrder {
	order, replace := ReferenceOrder(state, live, v.Index, favorites, cached, v.order)
	if replace {
		v.order = order
	}
	return order
}
func (v *ReferenceCache) Describe(rows Projection, state State) Display {
	return rows.Describe(state, v.remoteGroups)
}
func (v *ReferenceCache) Page(rows Projection, state State, token string) *PageReport {
	return rows.Page(state, v.remoteGroups, token)
}
func (v *ReferenceCache) SuggestGroups(state State, add func(string)) {
	SuggestGroups(state, v.remoteGroups, add)
}
