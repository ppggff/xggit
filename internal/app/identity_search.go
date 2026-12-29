package app

// Cross-feature coordination. Choose the source or a new page and start an identity query
// over the proper range.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func prepareIdentitySearch(s *session, source *page, co gitread.Commit, kind string, newTab bool) *page {
	if !newTab {
		_, text := history.Identity(co, kind)
		showIdentitySearch(source, kind, text)
		return source
	}
	tab := source.timeline.IdentityTab(co, kind, source.Kind(), source.repo, s.refs, s.worktrees, func() string { return codeSearchRevision(s, source) })
	p := newPage(source.repo, tab.Title, pagekind.Revision)
	p.timeline = p.timeline.ForIdentity(tab.Scope, tab.Tips)
	if tab.File {
		p.installPageState(p.WithKind(pagekind.File).WithPath(tab.Path).WithRevision(source.SourceRevision()))
	}
	showIdentitySearch(p, kind, tab.Text)
	return p
}

// showIdentitySearch fills the search field and returns the query to read.
func showIdentitySearch(p *page, kind, text string) gitread.Query {
	q := history.IdentityQuery(p.conditionBase(), kind, text)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().Show(q))
	p.recordSearch = true
	return q
}
func (a *App) applyIdentitySearch(s *session, source *page, args history.Plan) {
	kind, co, newTab := args.IdentityRequest()
	var p *page
	var q gitread.Query
	if newTab {
		p = prepareIdentitySearch(s, source, co, kind, true)
		q = showIdentitySearch(p, kind, *args.Query)
		p.recordHistoryVisit = p.Kind() == pagekind.Revision
		if !a.addPage(s, p) {
			return
		}
	} else {
		before := a.lifecycleValue(s, source, source.repo, "open")
		after := before
		after.Phase = "identity-search-requested"
		if !a.publishReadLifecycle(a.commands.active, "history.inputs.applied", before, after, func() {
			p = prepareIdentitySearch(s, source, co, kind, false)
			q = showIdentitySearch(p, kind, *args.Query)
		}) {
			return
		}
	}
	a.readHistoryQuery(s, p, q)
}

func (a *App) openIdentitySearch(v *readLifecycleIntent) error {
	s, p, args := v.owner, v.origin, v.historyPlan
	if args.Target != "" {
		row := historyRowForMetadata(p, args.Target)
		return a.readHistoryMetadata(a.commands.active, historyMetadataRequest{owner: s, page: p, row: row}, func(co gitread.Commit) error {
			resolved, err := args.WithIdentityFrom(co)
			if err != nil {
				return err
			}
			a.applyIdentitySearch(s, p, resolved)
			return nil
		})
	}
	a.applyIdentitySearch(s, p, args)

	return nil
}
