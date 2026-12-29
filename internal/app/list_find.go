package app

// Cross-feature coordination. The shared table combines comparison search or history search
// with page delivery, task slots and native focus.

import (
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
	if list.ClearCriteria(find) {
		p.locateConditions = nil
	}
	result, cache := list.FindRows(find, p.historyFindCache, p.enrich.state, p.historyIndex, func() (string, *history.Matches) {
		key := p.resolveLocate(find).Key()
		return key, p.completeLocate(key)
	})
	if cache {
		p.historyFindCache = result
	}
	return result
}

func (p *page) historyFindPlan(args history.Plan, focus navigationFocus) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	if err = args.CheckFind(p.hasCommitTable(), func() history.FilterStatus { return p.historyFilter() }); err != nil {
		return
	}
	local := p.hasComparisonTable()
	old := p.activeHistoryFind()

	before = history.FindSummary(old, p.historyRevealSerial)
	after = before
	if args.LocateAction(local) {
		after, swap, err = p.historyLocateAction(args, focus, before)
		return
	}
	change, err := history.PrepareFind(old, args, local, args.FindRows(local, p.historyFindResults), before.Serial)
	if err != nil {
		return
	}
	row := change.Row
	after = change.After
	swap = func() {
		p.historyFindIntent++
		update := change.Update(old, local)
		p.timeline = p.timeline.ApplyFind(update)
		if update.Input {
			p.historyFindRevision++
		}
		if update.Reading {
			p.historyReadingVersion++
		}
		if local {
			p.installComparisonState(p.compare.WithFind(change.Next))
		}
		if update.Reset {
			p.resetScan()
		} else if update.DropMove {
			p.dropLocateMove()
		}
		if update.FocusText {
			p.historyFocusSerial++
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
