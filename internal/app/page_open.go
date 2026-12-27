package app

// Cross-feature coordination. Bind a prepared destination to page membership and active
// selection.

import (
	"fmt"
	"xggit/internal/gitread"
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
	if s == nil || dest == nil || !a.sessions.Contains(s) || origin != nil && !s.pages.Contains(origin) {
		return pageOpenPlan{}, fmt.Errorf("建页来源已变化")
	}
	if plan.mainRepo != nil {
		if s.workPages[plan.mainRepo.Path] != dest || s.pages.Len() == 0 || s.pages.IndexOf(dest) > 0 || plan.create || !plan.activate {
			return pageOpenPlan{}, fmt.Errorf("回访的工作树主页已变化")
		}
	} else if plan.create {
		for _, p := range s.pages.All() {
			if p == dest || p.id == dest.id {
				return pageOpenPlan{}, fmt.Errorf("新页面身份已被占用")
			}
		}
	} else if !s.pages.Contains(dest) {
		return pageOpenPlan{}, fmt.Errorf("要复用的页面已关闭")
	}
	if plan.activate && dest != s.current() && !a.allowCommentPublication(s, s.current()) {
		return pageOpenPlan{}, fmt.Errorf("评论输入尚未交接")
	}

	plan.owner = s
	if plan.create && dest.readingOptions == nil {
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
