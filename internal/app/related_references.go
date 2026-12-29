package app

// Cross-feature coordination. Open a destination tab using the references supplied by the
// current session.

import (
	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

// The query is independent of the source's range and drafts. Only a successful
// nonempty local result creates a normal, separately editable history page.
func (a *App) openRelatedReferences(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	s, source, oid := v.owner, v.origin, v.historyPlan.Target
	repo := source.repo
	a.taskRepo(source.sourceReadSlot(), repo, "find-containing-references", func(ctx context.Context) (func(), error) {
		found, err := history.ReadRelated(ctx, repo, oid)
		if err != nil {
			return nil, err
		}
		return func() {
			if found.Empty() {
				before := a.lifecycleValue(s, source, repo, "reading")
				after := found.NoMatches(before)
				a.publishReadLifecycle(a.commands.active, "history.references.empty", before, after, func() { a.reportError(a.tr("本地已知分支和标签中没有包含此提交的引用")) })
				return
			}
			title, notice := found.Description(a.tr, a.short)
			p := newPage(repo, title, pagekind.History)
			p.relatedOrigin = oid
			p.installPageState(p.WithNotice(notice))
			p.timeline = p.timeline.WithRelated(found)
			p.useSelectedReferences()
			if !a.addPage(s, p) {
				return
			}
			saved := capturePage(p)
			saved.Commit, saved.TopCommit, saved.Comparison, saved.Selected = found.Anchor(saved.Comparison)
			saved.Query.Tips = s.tips(p)
			p.awaitList(&saved)
			a.history(s, p, false)
		}, nil
	})
	return nil
}
