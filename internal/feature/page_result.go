package feature

import "xggit/internal/cmdkernel"

// WorkspaceSummary describes both the active tabs after a change and the
// survival of the command's original subjects. These can be different pages.
type WorkspaceSummary struct {
	ActiveRepository string `json:"activeRepository"`
	ActiveSourceID   string `json:"activeSourceId,omitempty"`
	ActivePage       string `json:"activePage"`
	RepositoryOpen   bool   `json:"repositoryOpen"`
	PageOpen         bool   `json:"pageOpen"`
}

var WorkspaceFact = cmdkernel.NewFact[WorkspaceSummary](360, "workspace")

func (w WorkspaceSummary) Active() cmdkernel.Owner {
	return cmdkernel.Owner{RepoIdentity: w.ActiveRepository, SourceID: w.ActiveSourceID, PageID: w.ActivePage}
}

// PageResult is derived exclusively from a committed effect. The reported
// address can be read by observers even when the next step must keep its
// original context. An empty workspace is an explicit result too.
type PageResult struct {
	Address   cmdkernel.Owner
	Handoff   bool
	Workspace bool
}

func PublishedPage(e cmdkernel.Effect) PageResult {
	t := e.After
	if w := WorkspaceFact.In(t); w != nil {
		// Closing a background tab must not adopt unrelated foreground input.
		// Closing a repository never authorizes work on its neighbour.
		before := WorkspaceFact.In(e.Before)
		activated := e.Kind == "page.activated" || e.Kind == "repository.activated"
		moved := before == nil || before.Active() != w.Active()
		return PageResult{Address: w.Active(), Workspace: true, Handoff: w.RepositoryOpen && w.ActivePage != "" && (activated || moved)}
	}
	address := t.Owner
	if t.DestinationPageID != "" {
		address.PageID = t.DestinationPageID
	}
	if l := LifecycleFact.In(t); l != nil {
		address = cmdkernel.Owner{RepoIdentity: l.Repository, SourceID: l.SourceID, Worktree: l.Worktree, PageID: l.PageID}
	}
	// Activation, including a revisit, is a destination even when an existing
	// tab required no read. A content publication may reuse the exact same
	// target (e.g. tag.loaded), but only describes its subject.
	result := PageResult{Address: address}
	switch e.Kind {
	case "page.created", "page.rebuilt", "page.activated", "navigation.applied",
		"tag.page.created", "tag.page.activated", "tag.page.reused", "history.location.applied",
		"repository.activated", "repository.installed", "repository.worktree.applied":
		result.Handoff = true
	}
	return result
}
