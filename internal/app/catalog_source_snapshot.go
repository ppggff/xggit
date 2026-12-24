package app

import (
	"fmt"
	"maps"
	"slices"

	"xggit/internal/catalogstate"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

// A source may select another worktree of the same canonical repository.
// Prepare its snapshot without throwing away the old main page or rebuilding
// the source's other pages/Undo. Installation and required reading are separate.
func prepareCatalogSourceReading(saved savedSession, r *gitread.Repo) (savedSession, error) {
	if r == nil {
		return savedSession{}, fmt.Errorf("缺少来源仓库读取结果")
	}
	v, err := cloneCatalogReading(saved)
	if err != nil {
		return savedSession{}, err
	}
	if len(v.Pages) == 0 {
		v.Pages = []savedPage{capturePage(newPage(r, "历史", pagekind.History))}
		v.Path, v.Active = r.Location(), 0
		return v, nil
	}
	if v.Path == r.Location() {
		return v, nil
	}
	oldMain := v.Pages[0]
	main := capturePage(newPage(r, "历史", pagekind.History))
	var workPages []savedPage
	oldCaptured := false
	for _, page := range v.WorkPages {
		if page.Path == r.Location() {
			main = page
			continue
		}
		if page.Path == oldMain.Path {
			if !oldCaptured {
				workPages = append(workPages, oldMain)
				oldCaptured = true
			}
			continue
		}
		workPages = append(workPages, page)
	}
	if !oldCaptured {
		workPages = append(workPages, oldMain)
	}
	v.Pages[0], v.WorkPages = main, workPages
	v.Path, v.Active = r.Location(), 0
	if main.Inputs != nil {
		v.Text, v.Kind, v.QueryPath, v.Since, v.Until = main.Inputs.Text, main.Inputs.Kind, main.Inputs.Path, main.Inputs.Since, main.Inputs.Until
	}
	v.Folds = main.Folds
	return v, nil
}

type catalogSourceInstallation struct {
	state                   workspaceState
	data                    []byte
	kept, retired           []*session
	selected                int
	target                  *session
	page                    *page
	reading                 savedPage
	runtime                 *session // Detached proposal; only declared fields are installed.
	reused                  bool
	panelBefore, panelAfter feature.PanelSummary
	panelState              catalogstate.State
	drafts                  map[string]*catalogDraft
	renames                 []catalogInputRename
}

// Prepare a complete replacement scene before either durable source write or
// model retirement. A same-source proposal keeps every existing page identity
// and live inverse payload; a different source installs its own saved reading.
func (a *App) prepareCatalogSourceInstallation(v *catalogSourceIntent, prepared historyread.Repository, next repocatalog.Catalog, ref repocatalog.Reference) (*catalogSourceInstallation, error) {
	if err := a.catalogSourceValid(v); err != nil {
		return nil, err
	}
	if !v.result.Validated || prepared.Repo == nil || prepared.Repo.Identity() != v.validatedIdentity || ref.EntryID != v.base.EntryID || catalogSourceChoiceKey(next, ref) == "" {
		return nil, fmt.Errorf("缺少实际来源验证及选择合同")
	}
	p := &catalogSourceInstallation{}
	if v.archived || len(v.owners) == 0 {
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
	var prior *catalogSourceOwner
	for _, owner := range v.owners {
		if owner.ref == ref {
			prior = owner
			break
		}
	}
	var saved savedSession
	hasSaved := false
	if prior != nil {
		a.captureSidebarComponentReading(prior.owner)
		saved, err = cloneCatalogReading(captureSessionReading(prior.owner))
		hasSaved = err == nil
	} else if reading, ok := a.catalogReading(ref); ok {
		saved, err = cloneCatalogReading(reading)
		hasSaved = err == nil
	}
	if err != nil {
		return nil, err
	}
	proposed := newRepositorySession(prepared)
	if hasSaved {
		saved, err = prepareCatalogSourceReading(saved, prepared.Repo)
		if err != nil {
			return nil, err
		}
		saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
		a.restoreSession(proposed, saved)
	} else {
		saved, err = cloneCatalogReading(captureSessionReading(proposed))
		if err != nil {
			return nil, err
		}
		saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
	}
	p.target, p.runtime = proposed, proposed
	if prior != nil && prior.owner.unavailable == nil {
		p.reused, p.target = true, prior.owner
		oldPages := map[string]*page{}
		for page := range prior.fences {
			if old := oldPages[page.id]; old != nil && old != page {
				return nil, fmt.Errorf("来源页面身份不唯一，原现场已保留")
			}
			oldPages[page.id] = page
		}
		mains := maps.Clone(proposed.workPages)
		pages := proposed.pages.Snapshot()
		for i, page := range pages {
			if original := oldPages[page.id]; original != nil {
				pages[i] = original
			}
		}
		for location, page := range mains {
			if original := oldPages[page.id]; original != nil {
				mains[location] = original
			}
		}
		proposed.installSourcePages(pages, proposed.pages.Index(), mains)
	}
	p.page = proposed.current()
	p.reading, err = cloneCatalogPageReading(saved.Pages[proposed.pages.Index()])
	if err != nil {
		return nil, err
	}
	retiring := map[*session]repocatalog.Reference{}
	for _, owner := range v.owners {
		if owner.owner != p.target {
			retiring[owner.owner] = owner.ref
			p.retired = append(p.retired, owner.owner)
		}
	}
	insertAt := -1
	previous := a.current()
	for _, owner := range a.sessions.All() {
		if owner == p.target {
			if insertAt < 0 {
				insertAt = len(p.kept)
			}
			continue
		}
		if _, retired := retiring[owner]; retired {
			if insertAt < 0 {
				insertAt = len(p.kept)
			}
			continue
		}
		p.kept = append(p.kept, owner)
	}
	if insertAt < 0 {
		return nil, fmt.Errorf("原来源运行集合已变化")
	}
	p.kept = slices.Insert(p.kept, insertAt, p.target)
	p.selected = slices.Index(p.kept, previous)
	if p.selected < 0 {
		p.selected = insertAt
	}
	if p.state.SourceReadings == nil {
		p.state.SourceReadings = map[string]savedSession{}
	}
	var kept []savedSession
	for _, reading := range p.state.Sessions {
		current, found := v.before.Resolve(reading.SourceID)
		if !found {
			current, found = v.before.Resolve(reading.Path)
		}
		if !found || current.EntryID != v.base.EntryID {
			kept = append(kept, reading)
			continue
		}
		if current != ref || !p.reused {
			reading.EntryID, reading.SourceID = current.EntryID, current.SourceID
			p.state.SourceReadings[catalogSessionKey(current)] = reading
		}
	}
	delete(p.state.SourceReadings, catalogSessionKey(ref))
	p.state.Sessions = slices.Insert(kept, min(insertAt, len(kept)), saved)
	p.state.ActiveRepo = p.kept[p.selected].repo.Location()
	if p.kept[p.selected] == p.target {
		p.state.ActiveRepo = prepared.Repo.Location()
	}
	p.data, err = p.state.marshalSnapshot(len(raw))
	return p, err
}
