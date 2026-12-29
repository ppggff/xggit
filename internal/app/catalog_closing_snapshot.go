package app

// Cross-feature coordination. Prepare and persist the session checkpoint before retiring a
// catalog source.

import (
	"fmt"
	"xggit/internal/feature/catalog"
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
	closed, sources, err := a.catalogSessions().Closing(targets, func(s *session) string { return s.repo.Location() })
	if err != nil {
		return nil, err
	}
	p := &catalogClosingSnapshot{closed: closed}
	data, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	if err = p.state.UnmarshalJSON(data); err != nil {
		return nil, err
	}
	p.tabs = a.workspaceTabs(nil).closeRepositories(p.closed)
	p.state.Sessions, p.state.SourceReadings = catalog.CloseReadings(sources, a.catalog.Store(), p.state.Sessions, p.state.SourceReadings)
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
	candidate := a.prefs.WithoutLegacySessions()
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
	a.sourceReadings.Install(p.state.SourceReadings)
	a.installOpenReadings(p.state.Sessions, p.state.ActiveRepo)
	a.clearFileCache()
}
func releaseCatalogClosedSessions(p *catalogClosingSnapshot) {
	for _, s := range p.closed {
		s.stop()
	}
}
