package app

import (
	"fmt"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func (a *App) history(s *session, p *page, more bool) {
	a.historyMode(s, p, more, a.prefs.HistoryBatch == 0)
}

func (a *App) historyMode(s *session, p *page, more, all bool, applied ...gitread.Query) {
	execution := a.commands.active
	if execution == nil || execution.Kernel == nil || lifecycleOf(execution) == nil && undoOf(execution) == nil || !a.taskOwnerAllowed(execution, a.commands.activeTask) {
		a.error = "历史读取缺少正式执行合同"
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
	plan.resources = a.repositoryTaskResources(execution, &p.primaryJob, p.repo)
	a.beginHistoryRead(plan, a.commands.activeTask)
}

func (a *App) continueCommandHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if !plan.installed || plan.snapshot || plan.execution == nil || a.commands.active != plan.execution {
		return
	}
	s, p := plan.owner, plan.page
	if plan.record && !plan.more {
		a.rememberSearch(plan.repo, plan.recordValue)
	}
	if plan.recordPage {
		a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: plan.repo.Identity(), Worktree: plan.repo.Path, Title: p.title})
	}
	if plan.advance {
		if err := a.stepHistory(plan.execution, s, p, 1); err != nil {
			plan.execution.Fail("history_navigation_failed", err.Error())
		}
		return
	}
	if follow.chosenRecent != nil {
		a.recent(s, bookmark.Bookmark{Kind: "commit", Target: follow.chosenRecent.OID, Label: follow.chosenRecent.Subject()})
	}
	if follow.needsFiles {
		a.readCommandDetail(plan.execution, p)
	}
}

func (a *App) continueSnapshotHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if plan.installed && plan.snapshot && plan.execution == nil && follow.needsFiles {
		a.readSnapshotHistoryDetail(plan)
	}
}

func (a *App) retryQuery(s *session, p *page) error {
	if reason := retryQueryDisabled(p); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	f := failedQuery(p)
	if a.current() == s && s.current() == p {
		s.locateJob.Stop()
	}
	if f.Kind == "code" {
		a.searchText(p, f.Query.Text, f.Query.Regexp, true)
	} else {
		p.retryHistory = cloneQueryFailure(f)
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
	if v == nil || v.inputs == nil || !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) || v.origin.draft != v.inputs.draft || cmdkernel.Key(v.origin.query) != v.inputs.applied {
		return fmt.Errorf("历史输入已变化，请重新执行")
	}
	p := v.origin
	next := v.inputs.after
	b := cmdkernel.Target{Facts: cmdkernel.Facts{historyInputsFact.Of(historyInputFact(v.inputs.before))}}
	z := cmdkernel.Target{Facts: cmdkernel.Facts{historyInputsFact.Of(historyInputFact(next))}}
	if *historyInputsFact.In(b) != *historyInputsFact.In(z) {
		if !a.publishReadModel(e, "history.inputs.applied", b, z, func() {
			p.draft = v.inputs.next
			p.termSelection = termSelection{}
			if v.args.Mode == "convert" {
				p.historyFind.Enabled = false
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
	if v.route == "code.search" {
		return a.applyPageCreation(v)
	}
	if v.id == "history.search" && next.Kind == "版本代码" {
		a.search(p)
		return nil
	}
	p.recordSearch = v.id == "history.search"
	a.readHistoryQuery(v.owner, p, v.inputs.request)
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
		source.locationJob.Stop()
	}
	if destination != nil {
		for _, j := range []*cmdexec.Slot{&destination.detailJob, &destination.fileJob, &destination.treeJob} {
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
	if id == p.commit.OID {
		return p.commit
	}
	for _, co := range p.commits {
		if co.OID == id {
			return p.fullHistoryRow(co)
		}
	}
	return gitread.Commit{}
}
