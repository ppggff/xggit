package feature

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestPublishedPageDistinguishesArrivalsFromContent(t *testing.T) {
	owner := cmdkernel.Owner{RepoIdentity: "old", PageID: "a"}
	target := cmdkernel.Target{Owner: owner, DestinationPageID: "tag"}
	if got := PublishedPage(cmdkernel.Effect{Kind: "tag.loaded", After: target}); got.Handoff || got.Address.PageID != "tag" {
		t.Fatal("completing the original read is not a new activation", got)
	}
	for _, kind := range []string{"tag.page.created", "tag.page.activated", "tag.page.reused"} {
		if got := PublishedPage(cmdkernel.Effect{Kind: kind, After: target}); !got.Handoff || got.Address.PageID != "tag" || got.Address.RepoIdentity != "old" {
			t.Fatal(kind, got)
		}
	}
	to := cmdkernel.Owner{SourceID: "source", RepoIdentity: "next", Worktree: "tree", PageID: "b"}
	LifecycleFact.Set(&target, &LifecycleSummary{SourceID: to.SourceID, Repository: to.RepoIdentity, Worktree: to.Worktree, PageID: to.PageID})
	for _, kind := range []string{"page.created", "page.rebuilt", "page.activated", "navigation.applied", "history.location.applied", "repository.activated", "repository.installed", "repository.worktree.applied"} {
		if got := PublishedPage(cmdkernel.Effect{Kind: kind, After: target}); !got.Handoff || got.Address != to {
			t.Fatal(kind, got)
		}
	}
	target.DestinationPageID = ""
	for _, kind := range []string{"page.body.ready", "page.restored", "history.selection.applied", "reading.applied", "page.body.failed"} {
		if got := PublishedPage(cmdkernel.Effect{Kind: kind, After: target}); got.Handoff || got.Address != to {
			t.Fatal(kind, got)
		}
	}
	if got := PublishedPage(cmdkernel.Effect{After: cmdkernel.Target{Owner: owner}}); got.Address != owner || got.Handoff {
		t.Fatal("ordinary observation", got)
	}
}

func TestWorkspaceResultSeparatesSurvivorAndSubject(t *testing.T) {
	current := WorkspaceSummary{ActiveRepository: "repo", ActiveSourceID: "source", ActivePage: "b", RepositoryOpen: true, PageOpen: true}
	e := cmdkernel.Effect{Kind: "page.closed"}
	e.After.DestinationPageID = "closed"
	WorkspaceFact.Set(&e.Before, &current)
	after := current
	after.PageOpen = false
	WorkspaceFact.Set(&e.After, &after)
	check := func(want bool) {
		t.Helper()
		got := PublishedPage(e)
		if got.Address != after.Active() || !got.Workspace || got.Handoff != want {
			t.Fatal(e.Kind, got, want)
		}
	}
	check(false)
	e.Kind = "page.activated"
	check(true)
	e.Kind = "page.closed"
	after.ActivePage = "successor"
	check(true)
	e.Kind = "repository.closed"
	after.ActiveRepository = "unrelated"
	after.RepositoryOpen = false
	check(false)
	after = WorkspaceSummary{}
	check(false)
}
