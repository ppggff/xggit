package app

// Cross-feature coordination. Bind a prepared destination to page membership and active
// selection.

import (
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

// Commands choose the exact destination and whether it is new. Prepare the
// target on the UI thread and change its membership only in the original receipt.
type pageOpenPlan struct {
	owner            *session
	create, activate bool
	mainRepo         *gitread.Repo
	destination      *page
	options          *pageReadingOptions
}

func (a *App) preparePageOpen(s *session, origin *page, plan pageOpenPlan) (pageOpenPlan, error) {
	dest := plan.destination
	facts := workspace.TabOpening{Create: plan.create, Activate: plan.activate, Revisit: plan.mainRepo != nil,
		MatchesMain: plan.mainRepo != nil && s != nil && s.workPages[plan.mainRepo.Path] == dest}
	inherit, err := workspace.PrepareTab(facts, a.sessions, s, origin, dest, func(r *session) workspacenav.Tabs[*page] { return r.pages },
		func(p *page) string { return p.ID() }, func(p *page) bool { return a.allowCommentPublication(s, p) }, func(p *page) bool { return p.readingOptions != nil })
	if err != nil {
		return pageOpenPlan{}, err
	}
	plan.owner = s
	if inherit {
		options := a.effectiveReadingOptions(origin)
		plan.options = &options
	}
	return plan, nil
}

func (plan pageOpenPlan) install() {
	if plan.options != nil {
		plan.destination.installOpeningOptions(plan.options)
	}
	if plan.mainRepo != nil {
		plan.owner.installWorktreeMain(plan.mainRepo, plan.destination, true)
		return
	} else if plan.create {
		plan.owner.pages.Append(plan.destination)
	}
	if plan.activate {
		plan.owner.pages.Select(plan.destination)
	}
}
