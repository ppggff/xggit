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

type PageChange uint8

const (
	NoPageChange PageChange = iota
	TabArrival
	RepositoryArrival
	WorktreeArrival
	VisitReturn
	LocationArrival
)

// PageDelivery distinguishes a tab's saved identity from a content
// read. Restoring a Blame snapshot can also supply the body in one step.
type PageDelivery uint8

const (
	NoDelivery PageDelivery = iota
	BodyDelivery
	ObjectDelivery
	SnapshotDelivery
)

// PageResult is derived exclusively from a committed effect. The reported
// address can be read by observers even when the next step must keep its
// original context. An empty workspace is an explicit result too.
type PageResult struct {
	Subject, Address   cmdkernel.Owner
	Change             PageChange
	Delivery           PageDelivery
	BodyKind           string
	reading            bool
	Handoff, Workspace bool
	// Ready records a completed content delivery. A handoff alone can
	// still be loading, or can refer to an already-loaded page.
	Ready, Failed, Steers bool
}

// ReadingFor requires the page identified by the actual read. A request
// that merely names the same page does not confirm its content.
func (r PageResult) ReadingFor(id string) bool {
	return id != "" && r.reading && r.Delivery != NoDelivery && r.Address.PageID == id
}

func PublishedPage(e cmdkernel.Effect) PageResult {
	t := e.After
	if w := WorkspaceFact.In(t); w != nil {
		// Closing a background tab must not adopt unrelated foreground input.
		// Closing a repository never authorizes work on its neighbour.
		before := WorkspaceFact.In(e.Before)
		activated := e.Kind == "page.activated" || e.Kind == "repository.activated"
		moved := before == nil || before.Active() != w.Active()
		r := PageResult{Subject: t.Owner, Address: w.Active(), Workspace: true, Steers: moved, Handoff: w.RepositoryOpen && w.ActivePage != "" && (activated || moved)}
		if activated {
			r.Change = TabArrival
			if e.Kind == "repository.activated" {
				r.Change = RepositoryArrival
			}
		}
		return r
	}
	address := t.Owner
	if t.DestinationPageID != "" {
		address.PageID = t.DestinationPageID
	}
	l := LifecycleFact.In(t)
	if l != nil {
		address = cmdkernel.Owner{RepoIdentity: l.Repository, SourceID: l.SourceID, Worktree: l.Worktree, PageID: l.PageID}
	}
	// Activation, including a revisit, is a destination even when an existing
	// tab required no read. A content publication may reuse the exact same
	// target (e.g. tag.loaded), but only describes its subject.
	r := PageResult{Subject: t.Owner, Address: address, reading: l != nil}
	switch e.Kind {
	case "page.created", "page.activated", "page.rebuilt", "tag.page.created", "tag.page.activated", "tag.page.reused":
		r.Change = TabArrival
	case "repository.activated", "repository.installed":
		r.Change = RepositoryArrival
	case "repository.worktree.applied":
		r.Change = WorktreeArrival
	case "navigation.applied":
		r.Change = VisitReturn
	case "history.location.applied":
		r.Change = LocationArrival
	case "history.selection.applied":
		r.Steers = true
	case "page.body.ready", "page.restored":
		r.Delivery = SnapshotDelivery
		if e.Kind == "page.body.ready" {
			r.Delivery, r.Steers = BodyDelivery, true
		}
		if body := BodyFact.In(t); body != nil {
			r.BodyKind, r.Ready = body.Kind, body.Status == "ready"
		}
	case "tag.loaded":
		r.Delivery, r.Ready = ObjectDelivery, true
	case "page.body.failed", "page.body.content-failed":
		r.Failed = true
	}
	r.Handoff = r.Change != NoPageChange
	r.Steers = r.Steers || r.Handoff
	return r
}
