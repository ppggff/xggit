package operations

import (
	"encoding/json"
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestPublicationTargetIgnoresForegroundAndDistinguishesWorktrees(t *testing.T) {
	type repo struct{ key, path, source string }
	prior := &repo{"r", "main", "first"}
	other := &repo{"r", "b", "other"}
	correct := &repo{"r", "b", "target"}
	all := slices.All([]*repo{nil, prior, other, correct})
	keys := func(r *repo) (string, string, bool) {
		if r == nil {
			return "", "", false
		}
		return r.key, r.path, true
	}
	source := func(r *repo, s string) bool { return r.source == s }
	owner := cmdkernel.Owner{RepoIdentity: "r", Worktree: "b", SourceID: "target", PageID: "p"}
	if PublicationOwner(owner, prior, all, keys, source) != correct || PublicationOwner(owner, correct, all, keys, nil) != correct || PublicationOwner(cmdkernel.Owner{}, prior, nil, nil, nil) != prior {
		t.Fatal("wrong repository")
	}
	owner.Worktree = "missing"
	if PublicationOwner(owner, prior, all, keys, source) != nil {
		t.Fatal("substituted active repository")
	}
	var state Snapshot[struct{}]
	if err := json.Unmarshal(MissingSnapshot(owner), &state); err != nil || state.Version != 1 || state.Complete || state.Worktree != "missing" || state.PageID != "p" || state.Repository != "r" || state.Page != nil {
		t.Fatal(state, err)
	}
	first, second, pending := "p", "p", "p"
	key := func(s *string) string { return *s }
	open := slices.All([]*string{&first})
	empty := slices.All([]*string{})
	work := map[string]*string{"active": &second, "missing": nil}
	if PublicationPage("p", open, work, &pending, key) != &first || PublicationPage("p", empty, work, &pending, key) != &second || PublicationPage("p", empty, nil, &pending, key) != &pending || PublicationPage("absent", empty, work, &pending, key) != nil {
		t.Fatal("wrong page")
	}
}
