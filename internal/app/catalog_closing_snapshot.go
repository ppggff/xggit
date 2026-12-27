package app

// Cross-feature coordination. Prepare and persist the session checkpoint before retiring a
// catalog source.

import (
	"fmt"

	"xggit/internal/repocatalog"
)

// configurationWriteError is a file that could not be saved, with the code that
// callers see.
type configurationWriteError struct {
	code  string
	cause error
}

func (e *configurationWriteError) Error() string { return e.cause.Error() }

// A prepared close owns its detached durable reading snapshot and exact runtime
// sessions. Persistence precedes model publication; task release follows it.
type catalogClosingSnapshot struct {
	state  workspaceState
	data   []byte
	closed []*session
	tabs   workspaceTabs
}

func (a *App) prepareCatalogClosingSnapshot(targets []*session) (*catalogClosingSnapshot, error) {
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，当前窗口已保留")
	}
	targetsSet := map[*session]bool{}
	for _, s := range targets {
		targetsSet[s] = true
	}
	p := &catalogClosingSnapshot{}
	closedSet := map[*session]bool{}
	paths := map[string]bool{}
	sources := map[string]repocatalog.Reference{}
	for _, s := range a.sessions.All() {
		if !targetsSet[s] {
			continue
		}
		p.closed = append(p.closed, s)
		closedSet[s] = true
		paths[s.repo.Location()] = true
		ref, ok := a.catalogRefForSession(s)
		if !ok {
			return nil, fmt.Errorf("仓库来源未登记，请重新查询")
		}
		sources[ref.SourceID] = ref
		delete(targetsSet, s)
	}
	if len(targetsSet) != 0 {
		return nil, fmt.Errorf("仓库会话已变化，请重新查询")
	}

	for _, s := range a.sessions.All() {
		if closedSet[s] {
			continue
		}
		if ref, ok := a.catalogRefForSession(s); ok {
			if _, closingSource := sources[ref.SourceID]; closingSource {
				return nil, fmt.Errorf("关闭来源的会话集合不完整，请重新查询")
			}
		}
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	if err = p.state.UnmarshalJSON(data); err != nil {
		return nil, err
	}
	p.tabs = a.workspaceTabs(nil).closeRepositories(p.closed)
	if p.state.SourceReadings == nil {
		p.state.SourceReadings = map[string]savedSession{}
	}
	kept := make([]savedSession, 0, len(p.state.Sessions))
	for _, saved := range p.state.Sessions {
		ref, sourceClosed := sources[saved.SourceID]
		if !sourceClosed && (saved.SourceID != "" || !paths[saved.Path]) {
			kept = append(kept, saved)
			continue
		}
		if !sourceClosed && a.catalog.Store() != nil {
			if candidate, ok := a.catalog.Store().Snapshot().Resolve(saved.Path); ok {
				ref = candidate
			}
		}
		if ref.SourceID != "" {
			saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
			p.state.SourceReadings[catalogSessionKey(ref)] = saved
		}
	}
	p.state.Sessions = kept
	p.state.ActiveRepo = ""
	if current := p.tabs.repositories.Current(); current != nil {
		p.state.ActiveRepo = current.repo.Location()
	}
	p.data, err = p.state.marshalSnapshot(len(data))
	return p, err
}
func (a *App) persistCatalogClosingSnapshot(p *catalogClosingSnapshot) error {
	if p == nil {
		return fmt.Errorf("缺少关闭快照合同")
	}
	if len(p.closed) == 0 {
		return nil
	}
	// Preserve the current open reading before clearing its obsolete settings
	// mirror. A later failed filtered save still has a complete last-good scene.
	if err := a.checkpoint(true); err != nil {
		return &configurationWriteError{code: "workspace_save_failed", cause: err}
	}
	candidate := a.prefs
	candidate.OpenSessions = nil
	candidate.ActiveRepo = ""
	if err := a.persistPrefs(candidate); err != nil {
		return &configurationWriteError{code: "settings_save_failed", cause: err}
	}
	if err := a.resume.store.Save(p.data); err != nil {
		return &configurationWriteError{code: "workspace_save_failed", cause: err}
	}
	a.resume.confirmWorkspaceSave()
	return nil
}
func (a *App) installCatalogClosingSnapshot(p *catalogClosingSnapshot) {
	p.tabs.install(a)
	a.sourceReadings = p.state.SourceReadings
	a.installOpenReadings(p.state.Sessions, p.state.ActiveRepo)
	a.clearFileCache()
}
func releaseCatalogClosedSessions(p *catalogClosingSnapshot) {
	for _, s := range p.closed {
		s.stop()
	}
}
