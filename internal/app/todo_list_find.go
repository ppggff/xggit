package app

// Native mount. Bind projected search hits to the native list.

import (
	"xggit/internal/feature/discussion"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"

	"github.com/egoist/mygo/ui"
)

func (a *App) projectTodoFind(c *ui.Context, s *session, p *page, m *collaborationview.Model) {
	v := p.todoListValue()
	m.LocateMode, m.LocateQuery, m.LocateReveal = v.Find.Enabled, v.Find.Query, v.FindReveal
	projection := s.collaborationProjection
	indexKey := ""
	if v.Branch != "" {
		indexKey = a.collaborationIndexKeyForProjection(s, p, projection)
	}
	result := p.todoFindResults(projection, m.Entries, v, indexKey)
	m.SearchMatches = result.Highlights()
	if v.Find.Enabled {
		m.LocateIndex, m.LocateCount = result.Count(v.Find.Current)
		if m.LocateIndex > 0 {
			m.LocateTarget = v.Find.Current
		}
	}
	m.MatchBackground, m.MatchText = a.colors.Match(c.Theme().Dark)
}

func (p *page) todoListRows(projection *collaborationProjection, v todoPageState, indexKey string) ([]collaboration.Entry, string) {
	return p.collaborationRows.Filtered(projection, v, p.collaborationIndex, indexKey)
}
func (p *page) todoFindResults(projection *collaborationProjection, rows []collaboration.Entry, v todoPageState, indexKey string) discussion.Matches {
	return p.todoFindCache.Results(projection, rows, v, p.collaborationIndex, indexKey)
}

func (a *App) todoFindProjection(s *session, p *page, v todoPageState) (*collaborationProjection, string) {
	_, projection := a.collaborationViewState(s)
	projection.IndexKey()
	if v.Branch != "" {
		return projection, a.collaborationIndexKeyForProjection(s, p, projection)
	}
	return projection, ""
}
