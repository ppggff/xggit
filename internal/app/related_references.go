package app

// Cross-feature coordination. Open a destination tab using the references supplied by the
// current session.

import (
	"context"
	"xggit/internal/pagekind"
)

// The query is independent of the source's range and drafts. Only a successful
// nonempty local result creates a normal, separately editable history page.
func (a *App) openRelatedReferences(s *session, source *page, oid string) {
	repo := source.repo
	a.taskRepo(source.sourceReadSlot(), repo, "find-containing-references", func(ctx context.Context) (func(), error) {
		names, err := repo.ContainingReferences(ctx, oid)
		if err != nil {
			return nil, err
		}
		commit, err := repo.Commit(ctx, oid)
		if err != nil {
			return nil, err
		}
		return func() {
			if len(names) == 0 {
				before := a.lifecycleValue(s, source, repo, "reading")
				after := before
				after.Phase = "no-matches"
				after.References = 0
				after.Revision = oid
				a.publishReadLifecycle(a.commands.active, "history.references.empty", before, after, func() { a.reportError(a.tr("本地已知分支和标签中没有包含此提交的引用")) })
				return
			}
			p := newPage(repo, a.tr("相关分支")+" · "+a.short(oid), pagekind.History)
			p.relatedOrigin = oid
			p.installPageState(p.withNotice(a.tr("包含此提交的本地已知分支/tag；刷新保持引用名称集合") + " · " + oid))
			p.timeline = p.timeline.WithReferenceMode("selected")
			{
				nextIncluded := p.timeline.Included()
				for _, name := range names {
					nextIncluded[name] = true
				}
				p.timeline = p.timeline.WithIncluded(nextIncluded)
			}

			p.useSelectedReferences()
			if !a.addPage(s, p) {
				return
			}
			saved := capturePage(p)
			saved.Commit, saved.TopCommit = oid, oid
			saved.Comparison.New = oid
			saved.Comparison.Old = repo.EmptyTree
			if len(commit.Parents) > 0 {
				saved.Comparison.Old = commit.Parents[0]
			}
			saved.Selected = []string{oid}
			saved.Query.Tips = s.tips(p)
			p.awaitList(&saved)
			a.history(s, p, false)
		}, nil
	})
}
