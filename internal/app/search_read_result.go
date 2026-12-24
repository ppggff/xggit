package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
	"xggit/internal/searchview"
)

type searchReadPlan struct {
	owner             *session
	page              *page
	repo              *gitread.Repo
	guard             cmdkernel.Guard
	execution         *cmdexec.Execution
	task              *cmdexec.Task
	resources         taskResources
	generation        uint64
	query             searchread.Query
	saved             *savedPage
	record, restoring bool
	installed         bool
	recordValue       searchRecord
}
type searchReadResult struct {
	data    searchread.Result
	failure error
}

func (a *App) search(p *page, remember ...bool) {
	a.searchText(p, p.draft.Text(), p.draft.Regexp(), len(remember) == 0 || remember[0])
}

// searchText reads an explicit search. The page's field may hold other text.
func (a *App) searchText(p *page, text string, regexp, record bool) {
	e := a.commands.active
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && undoOf(e) == nil {
		a.error = "Search读取缺少正式执行合同"
		if e != nil {
			e.Fail("missing_search_contract", a.error)
		}
		return
	}
	if !record && p.searchReading.index == nil && p.listTarget() == nil {
		return
	}
	plan, err := a.prepareSearchRead(p, e)
	if err != nil {
		e.Fail("missing_search_contract", err.Error())
		return
	}
	plan.query.Text, plan.query.Regexp = text, regexp
	plan.record = record
	plan.recordValue = makeSearchRecord(&session{}, p, gitread.Query{Text: text, Regexp: regexp}, true)
	if !record {
		plan.query.Text, plan.query.Regexp = p.searchReading.text, p.searchReading.regexp
	}
	if !record || p.searchReading.index != nil && plan.query.Text == p.searchReading.text && plan.query.Regexp == p.searchReading.regexp {
		plan.saved = &savedPage{Reading: captureReading(p)}
		if target := p.listTarget(); !record && target != nil {
			plan.saved, plan.restoring = target, true
			plan.query.Text, plan.query.Regexp = savedSearchQuery(plan.saved)
		}
	}
	plan.resources = a.repositoryTaskResources(e, &p.historyJob, p.repo)
	a.beginSearchRead(plan, a.commands.activeTask)
	if record {
		trackQuery(p, QueryFailure{Kind: "code", Query: gitread.Query{Text: plan.query.Text, Kind: "版本代码", Regexp: plan.query.Regexp}, Revision: plan.query.Revision})
	}
}
func (a *App) prepareSearchRead(p *page, e *cmdexec.Execution) (*searchReadPlan, error) {
	s := a.sessionForPage(p)
	if s == nil || p.repo == nil || p.kind != "search" {
		return nil, fmt.Errorf("Search读取缺少原页面")
	}
	p.captureSearchComponentPose()
	plan := &searchReadPlan{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: e, query: searchread.Query{Revision: p.sourceRev}}
	for _, key := range p.searchSubset {
		plan.query.Subset = append(plan.query.Subset, searchread.Target{Path: key.Path, Line: key.Line})
	}
	return plan, nil
}
func (a *App) readRestoredSearch(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.error = "Search恢复缺少原快照读取合同"
		return
	}
	plan, err := a.prepareSearchRead(origin.page, origin.execution)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.saved, plan.restoring, plan.resources = origin.snapshot, true, origin.resources
	plan.query.Text, plan.query.Regexp = savedSearchQuery(origin.snapshot)
	plan.page.awaitList(origin.snapshot)
	a.beginSearchRead(plan, origin.task)
}
func (a *App) beginSearchRead(plan *searchReadPlan, parent *cmdexec.Task) {
	if plan == nil || plan.resources.binding == nil && plan.resources.err == nil || plan.execution == nil && !plan.restoring {
		a.error = "Search缺少执行或快照发布合同"
		if plan != nil && plan.execution != nil {
			plan.execution.Fail("missing_search_contract", a.error)
		}
		return
	}
	p := plan.page
	p.fileJob.Stop()
	p.searchReading.job.Stop()
	previous := p.historyJob.Seq
	a.runTask(plan.execution, parent, &p.historyJob, plan.repo.Location(), "search-code", plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		data, err := searchread.Read(ctx, plan.repo, plan.query)
		result := searchReadResult{data: data, failure: err}
		return func() {
			if plan.execution == nil {
				a.installSnapshotSearchResult(plan, result)
			} else {
				a.publishCommandSearchResult(plan, result)
			}
			p.endPrimary(plan.generation)
		}, err
	})
	if p.historyJob.Seq == previous {
		return // Not admitted: another read may still own the job.
	}
	plan.generation, plan.task = p.historyJob.Seq, p.historyJob.Command
	p.beginPrimary(p.primary.next, nil)
}
func (a *App) searchReadCurrent(plan *searchReadPlan) bool {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.resources.binding == nil || plan.generation == 0 || a.closing {
		return false
	}
	p := plan.page
	return p.primary.owns(plan.generation) && plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && sameReadRepository(p.repo, plan.repo) && p.kind == "search" && p.sourceRev == plan.query.Revision && p.historyJob.Seq == plan.generation && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func discardSearchRead(plan *searchReadPlan) {
	if plan != nil && plan.page != nil && plan.page.historyJob.Seq == plan.generation {
		plan.page.historyJob.Result, plan.page.historyJob.Completed = "canceled", false
	}
}
func installSearchResult(plan *searchReadPlan, result searchReadResult) {
	p := plan.page
	p.captureSearchComponentPose()
	previous := displayedSearchContext(p)
	p.primary.clear()
	plan.installed = true
	p.resetSearchResultState(result.data.Hits, result.data.Index, plan.query.Text, plan.query.Regexp)
	restoreResultSelection(p, plan.saved)
	if p.matchRow >= 0 && previous.id != "" && !plan.restoring {
		p.searchReading.previous = previous
	}
	p.searchDocument = searchview.Document{}
	p.searchReadingVersion++
	p.searchDelivery = searchview.Delivery{}
	if plan.restoring && plan.saved != nil {
		reading := plan.saved.Reading
		if reading != nil && reading.MatchesAnchor != nil {
			copy := *reading
			for index, hit := range p.matches {
				if hit.Path == reading.MatchesAnchor.Path && hit.Line == reading.MatchesAnchor.Line {
					copy.Matches.Row = index
					break
				}
			}
			reading = &copy
		}
		restorePageReading(p, reading)
	}
}
func (a *App) publishCommandSearchResult(plan *searchReadPlan, result searchReadResult) bool {
	if !a.searchReadCurrent(plan) || plan.execution == nil || plan.task == nil {
		discardSearchRead(plan)
		return false
	}
	status, count := "ready", len(result.data.Hits)
	if result.failure != nil {
		status, count = "failed", 0
	}
	e, p := plan.execution, plan.page
	before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	after := before
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	after.Phase, after.Revision, after.Path = "body-"+status, plan.query.Revision, ""
	body := bodySummary{Kind: "search", Status: status, Revision: plan.query.Revision, Count: count}
	fact := cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after), bodyFact.Of(&body)}}}
	err := plan.task.Kernel.Commit(plan.task.Kernel.Guard, []cmdkernel.Effect{fact}, func() cmdkernel.StateToken {
		if result.failure == nil {
			installSearchResult(plan, result)
		}
		if lifecycleOf(e) != nil {
			lifecycleOf(e).state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	if result.failure == nil {
		a.continueSearchResult(plan)
	}
	return true
}
func (a *App) installSnapshotSearchResult(plan *searchReadPlan, result searchReadResult) bool {
	if !a.searchReadCurrent(plan) || plan.execution != nil || plan.task != nil || !plan.restoring || plan.saved == nil {
		discardSearchRead(plan)
		return false
	}
	if result.failure != nil {
		return false
	}
	installSearchResult(plan, result)
	a.reconcileNavigationPage(plan.page, true)
	a.continueSearchResult(plan)
	return true
}
func (a *App) continueSearchResult(plan *searchReadPlan) {
	p := plan.page
	defer func() { plan.installed = false }()
	if plan.record && len(plan.query.Subset) == 0 {
		a.rememberSearch(plan.repo, plan.recordValue)
	}
	if len(p.matches) == 0 {
		return
	}
	x, y := p.searchContextX, p.searchContextY
	if plan.execution == nil {
		a.readSnapshotSearchContext(plan)
	} else {
		a.searchContext(p)
	}
	if plan.saved != nil && plan.saved.Reading != nil && plan.saved.Reading.MatchTarget != nil && p.matchRow >= 0 && p.matchRow < len(p.matches) && *plan.saved.Reading.MatchTarget == (searchread.Target{Path: p.matches[p.matchRow].Path, Line: p.matches[p.matchRow].Line}) {
		p.searchContextX, p.searchContextY = x, y
	}
}

func savedSearchQuery(snapshot *savedPage) (text string, regexp bool) {
	text, regexp = snapshot.AppliedSearch, snapshot.AppliedSearchRegexp
	if snapshot.Inputs == nil {
		text, regexp = snapshot.SearchText, snapshot.SearchRegexp
		if text == "" {
			text = snapshot.Query.Text
		}
	}
	return text, regexp
}
