package app

import (
	"xggit/internal/gitread"
)

func identityQuery(name, email string) string {
	if email != "" {
		return "<" + email + ">"
	}
	return name
}
func prepareIdentitySearch(s *session, source *page, co gitread.Commit, kind string, newTab bool) *page {
	id := co.Identity()
	name, email := co.Author, id.Email
	if kind == "提交者" {
		name, email = id.Committer, id.CommitterEmail
	}
	p := source
	if newTab {
		p = newPage(source.repo, kind+" · "+name, "revision")
		p.query = cloneSearchQuery(source.query)
		p.referenceMode = source.referenceMode
		p.included, p.hidden = cloneFlags(source.included), cloneFlags(source.hidden)
		if source.appliedFilter != nil && source.dynamicReferences() {
			p.referenceMode = source.appliedFilter.ReferenceMode
			p.included, p.hidden = cloneFlags(source.appliedFilter.Included), cloneFlags(source.appliedFilter.Hidden)
		}
		if !hasHistory(source) {
			p.query.Tips = []string{codeSearchRevision(s, source)}
		} else if len(p.query.Tips) == 0 {
			p.query.Tips = s.tips(source)
		}
		if source.kind == "file" {
			p.kind = "file"
			p.currentPath = source.query.Path
			p.sourceRev = source.sourceRev
		}
		p.historyFilters = append([]gitread.HistoryFilter(nil), source.query.Filters...)
		p.queryPath, p.since, p.until, p.follow = source.query.Path, source.query.Since, source.query.Until, source.query.Follow
	}
	p.queryKind = kind
	p.queryText = identityQuery(name, email)
	p.searchRegexp = false
	p.recordSearch = true
	return p
}
func (a *App) applyIdentitySearch(s *session, source *page, args uiCommandArgs) {
	kind := "作者"
	if args.Kind == "committer" {
		kind = "提交者"
	}
	co := gitread.Commit{Author: args.Name}.WithIdentity(gitread.CommitIdentity{Committer: args.Name})
	var p *page
	if args.Mode != "current" {
		p = prepareIdentitySearch(s, source, co, kind, true)
		p.queryText = *args.Query
		p.recordHistoryVisit = p.kind == "revision"
		if !a.addPage(s, p) {
			return
		}
	} else {
		before := a.lifecycleValue(s, source, source.repo, "open")
		after := before
		after.Phase = "identity-search-requested"
		if !a.publishReadLifecycle(a.commands.active, "history.inputs.applied", before, after, func() {
			p = prepareIdentitySearch(s, source, co, kind, false)
			p.queryText = *args.Query
		}) {
			return
		}
	}
	a.history(s, p, false)
}
