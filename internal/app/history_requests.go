package app

// Cross-feature coordination. Join the original command or restore with Git tasks, saved
// searches and navigation.

import (
	"fmt"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"

	"xggit/internal/gitread"
)

func (a *App) history(s *session, p *page, more bool) {
	a.historyMode(s, p, more, a.prefs.HistoryBatch == 0)
}

func (a *App) historyMode(s *session, p *page, more, all bool, applied ...gitread.Query) {
	execution := a.commands.active
	if execution == nil || execution.Kernel == nil || !history.CommandRead(lifecycleOf(execution) != nil, undoOf(execution) != nil) || !a.taskOwnerAllowed(execution, a.commands.activeTask) {
		a.reportError("历史读取缺少正式执行合同")
		if execution != nil && execution.Kernel != nil {
			execution.Fail("missing_history_contract", a.error)
		}
		return
	}
	plan, err := a.prepareHistoryRead(s, p, execution, more, all, applied...)
	if err != nil {
		execution.Fail("missing_history_contract", err.Error())
		return
	}
	plan.resources = a.repositoryTaskResources(execution, p.primaryReadSlot(), p.repo)
	a.beginHistoryRead(plan, a.commands.activeTask)
}

func (a *App) continueCommandHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if !plan.installed || plan.snapshot || plan.execution == nil || a.commands.active != plan.execution {
		return
	}
	s, p := plan.owner, plan.page
	actions := plan.window.Followup(follow.chosenRecent != nil, follow.needsFiles)
	if actions.Search {
		a.rememberSearch(plan.repo, plan.recordValue)
	}
	if actions.Page {
		a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: plan.repo.Identity(), Worktree: plan.repo.Path, Title: p.Title()})
	}
	if actions.Advance {
		if err := a.stepHistory(plan.execution, s, p, 1); err != nil {
			plan.execution.Fail("history_navigation_failed", err.Error())
		}
		return
	}
	if actions.Recent {
		a.recent(s, bookmark.Bookmark{Kind: "commit", Target: follow.chosenRecent.OID, Label: follow.chosenRecent.Subject()})
	}
	if actions.Detail {
		a.readCommandDetail(plan.execution, p)
	}
}

func (a *App) continueSnapshotHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if plan.installed && plan.snapshot && plan.execution == nil && follow.needsFiles {
		a.readSnapshotHistoryDetail(plan)
	}
}

func (a *App) retryQuery(s *session, p *page) error {
	f, err := p.queries.Retry(p.queryRetryContext())
	if err != nil {
		return err
	}
	if a.current() == s && s.current() == p {
		s.locateJob.Stop()
	}
	if f.CodeSearch() {
		a.searchText(p, f.Query.Text, f.Query.Regexp, true)
	} else {
		p.retryHistory = f
		p.recordSearch = true
		a.historyMode(s, p, false, f.All)
	}
	return nil
}

func (a *App) applyHistoryInputs(e *cmdexec.Execution) error {
	if e == nil || a.commands.active != e {
		return fmt.Errorf("缺少原正式历史输入执行")
	}
	v := lifecycleOf(e)
	if v == nil || v.inputs == nil || !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) || !v.inputs.Matches(v.origin.timeline) {
		return fmt.Errorf("历史输入已变化，请重新执行")
	}
	p := v.origin
	route := v.inputs.Route(v.id, v.historyPlan.Mode, v.route)
	b, z, changed := v.inputs.Targets()
	if changed {
		if !a.publishReadModel(e, "history.inputs.applied", b, z, func() {
			convert := route.Convert
			p.timeline = p.timeline.EditedInputs(v.inputs, convert)
			if convert {
				p.historyFindRevision++
			}
		}) {
			return fmt.Errorf("历史输入发布已失效")
		}
		if err := a.checkpoint(true); err != nil {
			e.Fail("history_inputs_save_failed", err.Error())
			return err
		}
	}
	if route.OpenCode {
		return v.pageAction.Apply(pageDestination{a, e, v})
	}
	if route.Search {
		a.search(p)
		return nil
	}
	p.recordSearch = route.Record
	a.readHistoryQuery(v.owner, p, v.inputs.Request())
	return nil
}

func (a *App) cancelLocationExecution(e *cmdexec.Execution, code, message string) {
	source := locateOf(e).source
	var destination *page
	if selectionOf(e) != nil {
		destination = selectionOf(e).page
	}
	e.Kernel.Cancel(code, message)
	if source.locationJob.Command != nil && source.locationJob.Command.Execution == e {
		source.stopLocationRead()
	}
	if destination != nil {
		for _, j := range []*cmdexec.Slot{destination.detailReadSlot(), destination.fileReadSlot(), destination.treeReadSlot()} {
			if j.Command != nil && j.Command.Execution == e {
				j.Stop()
			}
		}
	}
}

// selectsHistory reports whether e carries out a selection in the history list.
func selectsHistory(e *cmdexec.Execution) bool { return selectionOf(e) != nil }

// selectedPage is the page whose history list e selects in.
func selectedPage(e *cmdexec.Execution) *page {
	if v := selectionOf(e); v != nil {
		return v.page
	}
	return nil
}

// selectionTargets are what the list has selected and what e selects.
func (a *App) selectionTargets(e *cmdexec.Execution) (before, after cmdkernel.Target) {
	v := selectionOf(e)
	return a.historyTarget(v.owner, v.page), v.target.Clone()
}

func historyRowForMetadata(p *page, id string) gitread.Commit {
	if id == p.CommitID() {
		return p.Commit()
	}
	return p.timeline.MetadataRow(id, p.historyIndex, p.enrich.state)
}

func (p *page) requestSearchRecord() { p.recordSearch = true }
