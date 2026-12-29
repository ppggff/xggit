package app

// Cross-feature coordination. Prepare the replacement source, worktree and page identities
// before the durable write.

import (
	"fmt"
	"maps"

	"xggit/internal/feature/catalog"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

// A source may select another worktree of the same canonical repository.
// Prepare its snapshot without throwing away the old main page or rebuilding
// the source's other pages/Undo. Installation and required reading are separate.
func prepareCatalogSourceReading(saved savedSession, prepared historyread.Repository) (*session, savedSession, error) {
	r := prepared.Repo
	if r == nil {
		return nil, savedSession{}, fmt.Errorf("缺少来源仓库读取结果")
	}
	// Detach once, before any new runtime identity is allocated.
	v, err := cloneCatalogReading(saved)
	if err != nil {
		return nil, savedSession{}, err
	}
	proposed := newRepositorySession(prepared)
	next := catalog.Worktrees[savedPage]{Location: v.Path, Active: v.Active, Pages: v.Pages, Parked: v.WorkPages}
	if next.Switch(r.Location(), func() savedPage { return capturePage(newPage(r, "历史", pagekind.History)) }, func(p *savedPage) string { return p.Path }) {
		main := next.Pages[0]
		if main.Inputs != nil {
			v.Text, v.Kind, v.QueryPath, v.Since, v.Until = main.Inputs.Text, main.Inputs.Kind, main.Inputs.Path, main.Inputs.Since, main.Inputs.Until
		}
		v.Folds = main.Folds
	}
	v.Path, v.Active, v.Pages, v.WorkPages = next.Location, next.Active, next.Pages, next.Parked
	return proposed, v, nil
}

type catalogSourceInstallation struct {
	state         workspaceState
	data          []byte
	kept, retired []*session
	selected      int
	target        *session
	page          *page
	reading       savedPage
	runtime       *session // Detached proposal; only declared fields are installed.
	reused        bool
	window        catalog.Settled
}

// Prepare a complete replacement scene before either durable source write or
// model retirement. A same-source proposal keeps every existing page identity
// and live inverse payload; a different source installs its own saved reading.
func (a *App) prepareCatalogSourceInstallation(v *catalogSourceIntent, prepared historyread.Repository, ref repocatalog.Reference) (*catalogSourceInstallation, error) {
	if err := a.catalogSourceValid(v); err != nil {
		return nil, err
	}
	p := &catalogSourceInstallation{}
	if v.change.Archived() || len(v.owners) == 0 {
		return p, nil // Saving a catalog choice does not implicitly open a source.
	}
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，原来源已保留")
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	if err := p.state.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	prior := v.owners.Prior(ref)
	var saved savedSession
	var hasSaved bool
	if prior != nil {
		a.captureSidebarComponentReading(prior.Session())
		saved, hasSaved = captureSessionReading(prior.Session()), true
	} else {
		saved, hasSaved = a.catalogReading(ref)
	}
	var proposed *session
	if hasSaved {
		proposed, saved, err = prepareCatalogSourceReading(saved, prepared)
		if err != nil {
			return nil, err
		}
		saved = saved.WithCatalogSource(ref)
		a.restoreSession(proposed, saved)
	} else {
		proposed = newRepositorySession(prepared)
		saved, err = cloneCatalogReading(captureSessionReading(proposed))
		if err != nil {
			return nil, err
		}
		saved = saved.WithCatalogSource(ref)
	}
	p.target, p.runtime = proposed, proposed
	if prior != nil && !prior.Session().unavailable.Present() {
		p.reused, p.target = true, prior.Session()
		mains := maps.Clone(proposed.workPages)
		pages := proposed.pages.Snapshot()
		if err := prior.Reuse(pages, mains, func(p *page) string { return p.ID() }); err != nil {
			return nil, err
		}
		proposed.installSourcePages(pages, proposed.pages.Index(), mains)
	}
	p.page = proposed.current()
	p.reading, err = cloneCatalogPageReading(saved.Pages[proposed.pages.Index()])
	if err != nil {
		return nil, err
	}
	order, err := v.owners.Replace(a.sessions.All(), p.target, a.current())
	if err != nil {
		return nil, err
	}
	p.kept, p.retired, p.selected = order.Kept, order.Retired, order.Selected
	p.state.Sessions, p.state.SourceReadings = catalog.ReplaceReadings(v.change, ref, p.reused, order.At, saved, p.state.Sessions, p.state.SourceReadings)
	p.state.ActiveRepo = p.kept[p.selected].repo.Location()
	if p.kept[p.selected] == p.target {
		p.state.ActiveRepo = prepared.Repo.Location()
	}
	p.data, err = p.state.marshalSnapshot(len(raw))
	return p, err
}
