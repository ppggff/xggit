package app

// Cross-feature coordination. Check that the selected repository and page still match the
// invocation.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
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

// Resolve the original subject, not a newly opened page with the same saved
// key. Commit and path bindings may cross pages of one repository. A general
// text consumer (e.g. a search) only reads the detached value.
func (a *App) checkStepSources(r *commandSequenceRun, d commandDefinition, values map[string]json.RawMessage, origins map[string]sequence.Origin, owner *session, p *page) error {
	spec := commandschema.Spec{Refine: d.bindingRule}
	for _, param := range d.Parameters {
		source, ok := origins[param.Name]
		if !ok {
			continue
		}
		allowed := spec.Sources(param, values)
		if allowed&source.Field == 0 {
			return fmt.Errorf("步骤结果与参数 %s 的当前用途不兼容", param.Name)
		}
		if allowed == commandschema.AllOutputs || source.Field&(commandschema.Location|commandschema.Commit|commandschema.Path) == 0 {
			continue
		}
		address := source.Owner
		if source.Field == commandschema.Repository {
			matches := 0
			for s, captured := range r.sources {
				if a.sessions.Contains(s) && captured.epoch == s.commandEpoch && !s.unavailable.Present() && a.catalogSessionMatches(s, address.RepoIdentity) && (owner == nil || owner == s) {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf("步骤结果的仓库已变化或不唯一")
			}
			continue
		}
		s, q := a.navigationEffectPage(address)
		captured := r.sources[s]
		if captured == nil || q == nil || captured.epoch != s.commandEpoch || source.Instance == 0 || source.Instance != q.commandInstance || r.pages[q] != source.Instance ||
			owner != nil && owner != s || source.Field == commandschema.Page && p != nil && p != q {
			return fmt.Errorf("步骤结果的仓库或页面已变化")
		}
	}
	return nil
}
