package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/workspacesnapshot"
)

type listFindHit struct {
	id  string
	row int
}

func listFindStep(hits []listFindHit, current, direction string) listFindHit {
	if len(hits) == 0 {
		return listFindHit{row: -1}
	}
	index := slices.IndexFunc(hits, func(hit listFindHit) bool { return hit.id == current })
	if direction == "previous" {
		if index <= 0 {
			return hits[len(hits)-1]
		}
		return hits[index-1]
	}
	return hits[(index+1)%len(hits)]
}

func listFindCount(hits []listFindHit, current string) (index, count int) {
	if current == "" {
		return 0, len(hits)
	}
	return slices.IndexFunc(hits, func(hit listFindHit) bool { return hit.id == current }) + 1, len(hits)
}

type historyFindCache struct {
	key     string
	query   string
	hits    []listFindHit
	matcher historyview.FindMatcher
}

func (p *page) activeHistoryFind() *workspacesnapshot.AppListFind {
	if p.hasComparisonTable() {
		return &p.comparisonFind
	}
	return &p.historyFind
}

func (p *page) historyFindResults() historyFindCache {
	return p.findInHistoryList(p.historyListProjection(), *p.activeHistoryFind())
}

func (p *page) findInHistoryList(list historyListProjection, find workspacesnapshot.AppListFind) historyFindCache {
	if (!find.Enabled && list.mode == "") || strings.TrimSpace(find.Query) == "" {
		p.historyFindCache = historyFindCache{}
		return p.historyFindCache
	}
	key, query := list.key, strings.TrimSpace(find.Query)
	if p.historyFindCache.key == key && p.historyFindCache.query == query {
		return p.historyFindCache
	}
	cache := historyFindCache{key: key, query: query, matcher: historyview.NewFindMatcher(query)}
	check := func(i int) {
		commit := list.layout.Rows[i].Commit
		if cache.matcher.Matches(commit.Message, commit.Author, commit.Identity().Committer, commit.OID) {
			cache.hits = append(cache.hits, listFindHit{id: commit.OID, row: i})
		}
	}
	// Appending to a literal query cannot introduce a new hit in the same
	// document. A replacement, deletion or new document needs a fresh scan.
	last := &p.historyFindCache
	if last.key == key && last.query != "" && utf8.ValidString(last.query) && strings.HasPrefix(query, last.query) {
		for _, hit := range last.hits {
			check(hit.row)
		}
	} else {
		for i := range list.layout.Rows {
			check(i)
		}
	}
	p.historyFindCache = cache
	return cache
}

func (p *page) filteredHistoryList(list historyListProjection, find workspacesnapshot.AppListFind, results historyFindCache) historyListProjection {
	if list.mode == "" || find.Enabled || results.query == "" {
		return list
	}
	rows := make([]gitread.Commit, 0, len(results.hits))
	for _, hit := range results.hits {
		rows = append(rows, *list.layout.Rows[hit.row].Commit)
	}
	list.layout = graph.Build(rows, nil)
	list.key = preferenceKey([]string{list.key, results.query})
	return list
}

func (p *page) historyFindPlan(args uiCommandArgs) (before, after commandKernelPresentation, swap func(), stored *prefs, err error) {
	swap = func() {}
	if !p.hasCommitTable() {
		err = fmt.Errorf("当前页面没有历史列表")
		return
	}
	local := p.hasComparisonTable()
	state := p.activeHistoryFind()
	old, next := *state, *state
	before = textPresentation("history-find", "query", old.Query)
	before.Visible, before.Revision, before.Serial = old.Enabled, old.Current, p.historyRevealSerial
	after = before
	row := -1
	switch {
	case args.Query != nil && args.Direction == "" && (args.Mode == "locate" || args.Mode == "" && (old.Enabled || local) || local && args.Mode == "filter"):
		next.Enabled = args.Mode == "locate" || args.Mode == "" && old.Enabled
		if next.Query != *args.Query {
			next.Query, next.Current = *args.Query, ""
		}
	case args.Mode != "" && args.Query == nil && args.Direction == "":
		next.Enabled = args.Mode == "locate"
	case args.Direction != "" && args.Mode == "" && args.Query == nil && (old.Enabled || local):
		hits := p.historyFindResults().hits
		hit := listFindStep(hits, old.Current, args.Direction)
		next.Current, row = hit.id, hit.row
		if local && !old.Enabled && row >= 0 {
			row, _ = listFindCount(hits, hit.id)
			row--
		}
	default:
		err = fmt.Errorf("请指定搜索模式、定位词或移动方向")
		return
	}
	after = textPresentation("history-find", "query", next.Query)
	after.Visible, after.Revision, after.Serial = next.Enabled, next.Current, before.Serial
	if row >= 0 {
		after.Serial++
	}
	swap = func() {
		if old != next {
			p.historyFindRevision++
		}
		if local && (next.Enabled != old.Enabled || !next.Enabled && next.Query != old.Query) {
			p.historyReadingVersion++
		}
		*state = next
		if row >= 0 {
			p.revealHistoryRow(row, ui.Center)
			p.historyFindReveal = p.historyRevealSerial
		} else if p.historyFindReveal != 0 && p.historyFindReveal == p.historyRevealSerial {
			p.historyRevealIndex = -1
			p.historyFindReveal = 0
		}
	}
	return
}
