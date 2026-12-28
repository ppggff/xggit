package app

// Cross-feature coordination. Check that the selected repository and page still match the
// invocation.

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/workspace"
)

func (a *App) sequenceLeafOwner(r *commandSequenceRun, def commandDefinition, values map[string]json.RawMessage) (*session, *page, error) {
	owners := sequence.Owners[*session, *page, *sequenceSource]{
		Owner: r.owner, Page: r.page, Sources: r.sources, Pages: r.pages,
		Original:          func(s *sequenceSource) *page { return s.page },
		RepositoryMatches: a.catalogSessionMatches,
		PageMatches:       func(s *session, p *page, id string) bool { return p.ID() == id && s.pages.Contains(p) },
		Available: func(s *session, src *sequenceSource) bool {
			return src != nil && a.sessions.Contains(s) && src.epoch == s.commandEpoch && !s.unavailable.Present()
		},
		Present: func(s *session, p *page, instance uint64) bool {
			return s.pages.Contains(p) && p.commandInstance == instance
		},
		RepositoryKey: a.repositoryCommandKey, PageKey: func(p *page) string { return p.ID() },
		Current: func(s *session, p *page) (bool, bool) { return s == a.current(), s.current() == p },
	}
	return owners.Resolve(sequence.Scope{Repository: def.repository, Inverse: r.inverse != nil, Parameters: def.Parameters,
		NeedsPage: func(panel, scope, kind string) bool {
			return commandNeedsPage(def, commandInput{Panel: panel, Scope: scope, Kind: kind})
		},
	}, values)
}

func sequenceWorkspace(t cmdkernel.Target) sequence.WorkspaceChange {
	if site := workspace.WorkspaceFact.In(t); site != nil {
		return sequence.WorkspaceChange{Present: true, Repository: site.ActiveRepository, Page: site.ActivePage, Open: site.RepositoryOpen}
	}
	return sequence.WorkspaceChange{}
}

// Capture context at actual publication, before unrelated UI input can run.
func (a *App) captureSequenceContext(r *commandSequenceRun, receipt cmdkernel.Receipt, request cmdexec.Result) {
	if !r.driver.Capture(sequenceBridge{a, r}, receipt, request) {
		return
	}
	for _, effect := range receipt.Effects {
		dest := sequence.DestinationOf(effect, sequenceWorkspace(effect.After))
		if dest.Page == "" {
			continue
		}
		for owner := range r.sources {
			if dest.Repository != "" && !a.catalogSessionMatches(owner, dest.Repository) {
				continue
			}
			for _, p := range owner.pages.All() {
				if p.ID() != dest.Page {
					continue
				}
				a.historyOwnerGuard(owner, p)
				r.pages[p] = p.commandInstance
				if dest.ChangeOwner {
					r.owner, r.page = owner, p
				}
			}
		}
	}
}
