package app

// Cross-feature coordination. The shared table combines comparison search
// or history search with page delivery, task slots and native focus.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/listfind"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

type listFindHit = listfind.Hit
type historyFindCache = history.FindResult

func (p *page) activeHistoryFind() workspacesnapshot.AppListFind {
	if p.hasComparisonTable() {
		return p.compare.Find()
	}
	return p.timeline.Find()
}

func (p *page) historyFindResults() historyFindCache {
	return p.findInHistoryList(p.historyListProjection(), p.activeHistoryFind())
}

func (p *page) findInHistoryList(list historyListProjection, find workspacesnapshot.AppListFind) historyFindCache {
	local := list.mode != ""
	if !local && find.Enabled {
		key := p.resolveLocate(find).key
		if v, complete := history.ResolvedResult(find, list.key, key, p.completeLocate(key)); complete {
			return v
		}
	}
	if !local && !find.Enabled {
		p.locateConditions = nil
	}
	var blocks history.Messages
	if p.enrich.state.Current(p.historyIndex) {
		blocks = p.enrich.state.Blocks()
	}
	p.historyFindCache = p.historyFindCache.Search(list.layout, list.key, find, local, blocks)
	return p.historyFindCache
}
func (p *page) filteredHistoryList(list historyListProjection, find workspacesnapshot.AppListFind, results historyFindCache) historyListProjection {
	if list.mode == "" || find.Enabled || results.Query() == "" {
		return list
	}
	list.layout = results.Filtered(list.layout)
	list.key = cmdkernel.Key([]string{list.key, results.Query()})
	return list
}
func (p *page) historyFindPlan(args cmdexec.Args, focus navigationFocus) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	if !p.hasCommitTable() {
		err = fmt.Errorf("当前页面没有历史列表")
		return
	}
	plan := historyEdit(args)
	if err = plan.ValidateEdit(); err != nil {
		return
	}
	local := p.hasComparisonTable()
	if err = p.historyFilter().checkEdit(); err != nil {
		return
	}
	old := p.activeHistoryFind()

	before = history.FindSummary(old, p.historyRevealSerial)
	after = before
	if plan.LocateAction(local) {
		after, swap, err = p.historyLocateAction(args, focus, before)
		return
	}
	var rows history.FindResult
	if local && plan.Direction != "" && plan.Mode == "" && plan.Query == nil {
		rows = p.historyFindResults()
	}
	change, err := history.PrepareFind(old, plan, local, rows, before.Serial)
	if err != nil {
		return
	}
	next, row := change.Next, change.Row
	after = change.After
	swap = func() {
		p.historyFindIntent++
		if old != next {
			p.historyFindRevision++
		}
		if change.ReadingChanged {
			p.historyReadingVersion++
		}
		if local {
			p.compare = p.compare.WithFind(next)
		} else {
			p.timeline = p.timeline.WithFind(next)
		}
		if change.ClearTerms {
			p.timeline = p.timeline.WithTermSelection(history.Terms{})
		}
		if !local {
			if change.Reset {
				p.resetScan()
			} else if change.DropMove {
				// Retain the previous hits but revoke all pending movement.
				p.dropLocateMove()
			}
			if change.FocusText {
				p.timeline = p.timeline.WithConditionFocus("text")
				p.historyFocusSerial++
			}
		}
		if row >= 0 {
			p.revealHistoryRow(row, ui.Center)
			p.historyFindReveal = p.historyRevealSerial
		} else {
			p.clearFindReveal()
		}
	}
	return
}
