package discussion

import (
	"slices"
	"strings"
	"xggit/internal/collaboration"
)

func OrderedDrafts(drafts map[string]collaboration.Draft, filter string) []collaboration.Draft {
	items := make([]collaboration.Draft, 0, len(drafts))
	for _, d := range drafts {
		if filter == "" || d.Space == filter {
			items = append(items, d)
		}
	}
	slices.SortFunc(items, compareDrafts)
	return items
}

func compareDrafts(a, b collaboration.Draft) int {
	if a.Updated > b.Updated {
		return -1
	}
	if a.Updated < b.Updated {
		return 1
	}
	return strings.Compare(a.ID, b.ID)
}

// GrantSummary excludes stored verifiers. Older grants still use Space to
// express a single selected repository. No migration happens during display.
type GrantSummary struct {
	ID, Name, Mode, Permission, Repositories string
	Revision                                 uint64
	Disabled                                 bool
}

func VisibleGrants(state collaboration.State) []GrantSummary {
	var out []GrantSummary
	for _, grant := range state.Grants {
		if grant.Revoked {
			continue
		}
		access := grant.CLIAccess
		if !collaboration.ValidCLIAccess(access) {
			access = "none"
		}
		mode, repos := grant.ScopeMode, grant.Scope
		if mode == "" {
			mode, repos = "selected", grant.Space
		}
		out = append(out, GrantSummary{ID: grant.ID, Name: grant.Name, Mode: mode, Permission: access, Repositories: repos, Revision: grant.Revision, Disabled: grant.Disabled})
	}
	slices.SortFunc(out, func(a, b GrantSummary) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s Local) DisplayedSecret(selected string) string {
	if s.client == selected {
		return s.secret
	}
	return ""
}
func (v Opening) LiveDraft(state collaboration.State, local Local) (collaboration.Draft, bool) {
	d, ok := state.Drafts[v.Draft.ID]
	if pending, exists := local.Pending(v.Draft.ID); exists {
		d, ok = pending, true
	}
	return d, ok && v.Draft == d
}
