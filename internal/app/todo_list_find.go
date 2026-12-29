package app

// Native mount. Bind projected search hits to the native list.

import (
	"xggit/internal/collaborationview"

	"github.com/egoist/mygo/ui"
)

func (a *App) projectTodoFind(c *ui.Context, s *session, p *page, m *collaborationview.Model) {
	v := p.todoListValue()
	projection := s.collaborationProjection
	indexKey := v.FindIndex(func() string { return a.collaborationIndexKeyForProjection(s, p, projection) })
	p.todoFindCache.Results(projection, m.Entries, v, p.collaborationIndex, indexKey).ProjectFind(m, v)
	m.MatchBackground, m.MatchText = a.colors.Match(c.Theme().Dark)
}

func (a *App) todoFindProjection(s *session, p *page, v todoPageState) (*collaborationProjection, string) {
	_, projection := a.collaborationViewState(s)
	projection.IndexKey()
	return projection, v.FindIndex(func() string { return a.collaborationIndexKeyForProjection(s, p, projection) })
}
