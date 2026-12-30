package app

// Cross-feature coordination. Check that the selected repository and page still match the
// invocation.

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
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

// Capture context at actual publication, before unrelated UI input can run.
func (a *App) captureSequenceContext(r *commandSequenceRun, receipt cmdkernel.Receipt, request cmdexec.Result) {
	if !r.driver.Capture(sequenceBridge{a, r}, receipt, request) {
		return
	}
	for _, effect := range receipt.Effects {
		dest := feature.PublishedPage(effect)
		if !dest.Handoff {
			continue
		}
		// An unusable destination must fail the next implicit step. Retaining
		// the origin here would silently run that step on a different page.
		r.owner, r.page = nil, nil
		owner, p := a.navigationEffectPage(dest.Address)
		source := r.sources[owner]
		if source == nil || source.epoch != owner.commandEpoch {
			continue
		}
		if prior, known := r.pages[p]; known && prior != p.commandInstance {
			continue
		}
		a.historyOwnerGuard(owner, p)
		r.pages[p] = p.commandInstance
		r.owner, r.page = owner, p
	}
}
