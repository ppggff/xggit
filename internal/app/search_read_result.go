package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
	"xggit/internal/searchview"
)

type searchReadPlan struct {
	pageRead
	query             searchread.Query
	saved             *savedPage
	record, restoring bool
	installed         bool
	recordValue       search.Record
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
	plan.resources = a.repositoryTaskResources(e, &p.primaryJob, p.repo)
	a.beginSearchRead(plan, a.commands.activeTask)
	if record {
		trackQuery(p, QueryFailure{Kind: "code", Query: gitread.Query{Text: plan.query.Text, Kind: "版本代码", Regexp: plan.query.Regexp}, Revision: plan.query.Revision})
	}
}
func (a *App) prepareSearchRead(p *page, e *cmdexec.Execution) (*searchReadPlan, error) {
	s := a.sessionForPage(p)
	if s == nil || p.repo == nil || p.kind != pagekind.Search {
		return nil, fmt.Errorf("Search读取缺少原页面")
	}
	p.captureSearchComponentPose()
	plan := &searchReadPlan{pageRead: a.newPageRead(s, p, &p.primaryJob, e), query: searchread.Query{Revision: p.sourceRev}}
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
	if plan.start(a, parent, plan.repo.Location(), "search-code", func(ctx context.Context) (func(), error) {
		data, err := searchread.Read(ctx, plan.repo, plan.query)
		return func() {
			a.publishSearchResult(plan, searchReadResult{data: data, failure: err})
			p.endPrimary(plan.generation)
		}, err
	}) {
		p.beginPrimary(p.primary.next, nil)
	}
}
func (a *App) searchReadCurrent(plan *searchReadPlan) bool {
	p := plan.page
	return plan.current(a) && p.primary.owns(plan.generation) && readtarget.SameRepository(p.repo, plan.repo) && p.kind == pagekind.Search && p.sourceRev == plan.query.Revision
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
func (a *App) publishSearchResult(plan *searchReadPlan, result searchReadResult) bool {
	if !a.searchReadCurrent(plan) {
		plan.discard()
		return false
	}
	body := bodySummary{Kind: "search", Status: pageReadStatus(result.failure), Revision: plan.query.Revision}
	if result.failure == nil {
		body.Count = len(result.data.Hits)
	}
	if !plan.publish(a, pageReadResult{body: body, install: func() { installSearchResult(plan, result) }}) {
		return false
	}
	if result.failure == nil {
		a.continueSearchResult(plan)
	}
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
