package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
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
		p = newPage(source.repo, kind+" · "+name, pagekind.Revision)
		scope := source.appliedHistoryRange()
		p.query = cloneSearchQuery(scope.query)
		p.referenceMode = scope.mode
		p.included, p.hidden = cloneFlags(scope.included), cloneFlags(scope.hidden)
		if !hasHistory(source) {
			p.query.Tips = []string{codeSearchRevision(s, source)}
		} else if len(p.query.Tips) == 0 {
			p.query.Tips = scope.resolve(s, source.repo).Tips
		}
		if source.kind == pagekind.File {
			p.pageState = p.withKind(pagekind.File).withPath(source.query.Path).withRevision(source.sourceRev)
		}
		p.follow = p.query.Follow
	}
	showIdentitySearch(p, kind, identityQuery(name, email))
	return p
}

// showIdentitySearch fills the search field and returns the query to read.
func showIdentitySearch(p *page, kind, text string) gitread.Query {
	q := p.conditionBase()
	q.Text, q.Kind, q.Regexp = text, kind, false
	p.draft = p.draft.Show(q)
	p.recordSearch = true
	return q
}
func (a *App) applyIdentitySearch(s *session, source *page, args cmdexec.Args) {
	kind := "作者"
	if args.Kind == "committer" {
		kind = "提交者"
	}
	co := gitread.Commit{Author: args.Name}.WithIdentity(gitread.CommitIdentity{Committer: args.Name})
	var p *page
	var q gitread.Query
	if args.Mode != "current" {
		p = prepareIdentitySearch(s, source, co, kind, true)
		q = showIdentitySearch(p, kind, *args.Query)
		p.recordHistoryVisit = p.kind == pagekind.Revision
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
