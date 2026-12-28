package app

// Cross-feature coordination. Choose the source or a new page and start an identity query
// over the proper range.

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

func prepareIdentitySearch(s *session, source *page, co gitread.Commit, kind string, newTab bool) *page {
	name, text := history.Identity(co, kind)
	p := source
	if newTab {
		p = newPage(source.repo, kind+" · "+name, pagekind.Revision)
		scope := source.appliedHistoryRange()
		tips := scope.Query().Tips
		if !hasHistory(source) {
			tips = []string{codeSearchRevision(s, source)}
		} else if len(tips) == 0 {
			tips = scope.resolve(s, source.repo).Tips
		}
		p.timeline = p.timeline.ForIdentity(scope.Range, tips)
		if source.Kind() == pagekind.File {
			p.installPageState(p.WithKind(pagekind.File).WithPath(source.timeline.Criteria().Path).WithRevision(source.SourceRevision()))
		}
	}
	showIdentitySearch(p, kind, text)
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
			id := co.Identity()
			name, email := co.Author, id.Email
			if args.Kind == "committer" {
				name, email = id.Committer, id.CommitterEmail
			}
			if strings.TrimSpace(name+email) == "" {
				return fmt.Errorf("请输入搜索内容")
			}
			args.Name, args.Query = name, cmdexec.Text(searchterm.Identity(name, email))
			a.applyIdentitySearch(s, p, args)
			return nil
		})
	}
	a.applyIdentitySearch(s, p, args)

	return nil
}
