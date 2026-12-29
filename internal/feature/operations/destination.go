package operations

import (
	"encoding/json"
	"iter"

	"xggit/internal/cmdkernel"
)

// PublicationOwner first checks the original execution binding. If it no
// longer denotes the published worktree, only a matching open source can
// stand in for it. Never substitute the currently visible tab.
func PublicationOwner[S any](target cmdkernel.Owner, original *S, open iter.Seq2[int, *S], keys func(*S) (string, string, bool), source func(*S, string) bool) *S {
	if target.RepoIdentity == "" {
		return original
	}
	matches := func(owner *S) bool {
		id, path, present := keys(owner)
		return present && id == target.RepoIdentity && (target.Worktree == "" || target.Worktree == path)
	}
	if original != nil && matches(original) {
		return original
	}
	for _, candidate := range open {
		if matches(candidate) && (target.SourceID == "" || source(candidate, target.SourceID)) {
			return candidate
		}
	}
	return nil
}

// PublicationPage uses a visible tab, a worktree page, or the page being
// installed by an opening command, in that order.
func PublicationPage[P any](id string, tabs iter.Seq2[int, *P], working map[string]*P, pending *P, key func(*P) string) *P {
	for _, page := range tabs {
		if key(page) == id {
			return page
		}
	}
	for _, page := range working {
		if page != nil && key(page) == id {
			return page
		}
	}
	if pending != nil && key(pending) == id {
		return pending
	}
	return nil
}

func MissingSnapshot(target cmdkernel.Owner) []byte {
	value, _ := json.Marshal(Snapshot[struct{}]{Version: 1, Repository: target.RepoIdentity, Worktree: target.Worktree, PageID: target.PageID, Complete: false})
	return value
}
