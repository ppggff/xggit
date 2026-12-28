package panels

import (
	"fmt"
	"xggit/internal/collaboration"
)

// ManagementEvent excludes native controls and reports belonging to the
// embedded settings and catalog windows.
type ManagementEvent struct {
	Section, Draft, Discard, CreateGrant                     string
	Repository, Client, ClientAction, Mode, Scope, CLIAccess string
	Close, Escape, SelectRepository                          bool
}

type ManagementAction struct {
	ClearRestore    bool
	CloseSource     string
	Command, Target string
	Request         *collaboration.Request
	Restore         *collaboration.Draft
}

// Decide uses the rendered revisions. Selecting a section or closing the
// window takes precedence over a stale action from its previous contents.
func (r ManagementEvent) Decide(section, current string, state collaboration.State, visibleClient func(collaboration.State) string) (ManagementAction, error) {
	if r.Close || r.Escape || current == "" {
		source := "button"
		if r.Escape {
			source = "internal"
		}
		return ManagementAction{ClearRestore: true, CloseSource: source}, nil
	}
	if r.Section != "" {
		if r.Section == "catalog" {
			return ManagementAction{ClearRestore: true, Command: "catalog.open"}, nil
		}
		return ManagementAction{ClearRestore: true, Command: "settings.open", Target: r.Section}, nil
	}
	if section != current {
		return ManagementAction{}, nil
	}
	switch section {
	case "drafts":
		if r.SelectRepository {
			return ManagementAction{ClearRestore: true, Command: "collaboration.management", Request: &collaboration.Request{Kind: "drafts", Target: r.Repository}}, nil
		}
		id := r.Draft
		if r.Discard != "" {
			id = r.Discard
		}
		if id == "" {
			return ManagementAction{}, nil
		}
		draft, ok := state.Drafts[id]
		if !ok {
			return ManagementAction{}, fmt.Errorf("草稿不存在")
		}
		if r.Discard != "" {
			return ManagementAction{Command: "collaboration.draft.discard", Request: &collaboration.Request{Kind: "management", Repository: draft.Space, DraftID: draft.ID, ExpectedRevision: uint64(draft.Updated)}}, nil
		}
		return ManagementAction{Restore: &draft}, nil
	case "grants":
		if r.Client != "" {
			return ManagementAction{Command: "collaboration.management", Request: &collaboration.Request{Kind: "grants", Target: r.Client}}, nil
		}
		if r.CreateGrant != "" {
			return ManagementAction{Command: "collaboration.client", Request: &collaboration.Request{Kind: "create", Title: r.CreateGrant}}, nil
		}
		if r.ClientAction != "" {
			client := visibleClient(state)
			g, ok := state.Grants[client]
			if !ok || g.Revoked {
				return ManagementAction{}, fmt.Errorf("客户端已变化")
			}
			return ManagementAction{Command: "collaboration.client", Request: &collaboration.Request{Kind: r.ClientAction, Target: client, Status: r.Mode, Body: r.Scope, Source: r.CLIAccess, ExpectedRevision: g.Revision}}, nil
		}
	}
	return ManagementAction{}, nil
}
