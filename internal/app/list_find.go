package app

import (
	"fmt"
	"math/bits"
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
	// One-based block numbers, immutable for the lifetime of this projection.
	blockCount int
	blockByRow []uint8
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
	if find.Enabled && list.mode == "" {
		key := p.resolveLocate(find).key
		if p.scanMatches(key) && p.scan.ready {
			// The search document highlights the resolved terms, including
			// any previous valid expression behind an unfinished draft.
			return historyFindCache{key: list.key, query: key, hits: p.scan.hits}
		}
		if expressionDraft(find.Kind, find.Query, find.Regexp) || find.Pinned != "" || find.Regexp || find.Kind != "" && find.Kind != "commit" {
			return historyFindCache{query: key}
		}
	}
	if (!find.Enabled && list.mode == "") || strings.TrimSpace(find.Query) == "" {
		if list.mode == "" && !find.Enabled {
			p.locateConditions = nil
		}
		p.historyFindCache = historyFindCache{}
		return p.historyFindCache
	}
	key, query := list.key, strings.TrimSpace(find.Query)
	blocks := 0
	if p.enrich.index == p.historyIndex {
		blocks = len(p.enrich.blocks)
	}
	if p.historyFindCache.key != key || p.historyFindCache.blockCount != blocks {
		p.historyFindCache = historyFindCache{}
	}
	if p.historyFindCache.query == query {
		return p.historyFindCache
	}
	cache := historyFindCache{key: key, query: query, matcher: historyview.NewFindMatcher(query), blockCount: blocks}
	cache.blockByRow = p.historyFindCache.blockByRow
	if cache.blockByRow == nil && list.mode == "" && blocks > 1 && blocks <= 255 {
		cache.blockByRow = p.historyFindBlocks(list)
	}
	cache.hits = p.localHistoryHits(list, cache)
	p.historyFindCache = cache
	return cache
}

// Look up each cached OID once instead of probing every full-message block
// for every summary. Rebuild after a new block or a change in visible order.
func (p *page) historyFindBlocks(list historyListProjection) []uint8 {
	positions := historyProjection(p).index
	byRow := make([]uint8, len(list.layout.Rows))
	for i, block := range p.enrich.blocks {
		for id := range block {
			if row, ok := positions.Lookup(id); ok && byRow[row] == 0 {
				byRow[row] = uint8(i + 1)
			}
		}
	}
	return byRow
}

func (p *page) localHistoryHits(list historyListProjection, cache historyFindCache) []listFindHit {
	// Appending to a literal query cannot introduce a new hit in the same
	// document. A replacement, deletion or new document needs a fresh scan.
	last := &p.historyFindCache
	narrow := last.query != "" && utf8.ValidString(last.query) && strings.HasPrefix(cache.query, last.query)
	rows := list.layout.Rows
	candidates := len(rows)
	if narrow {
		candidates = len(last.hits)
	}
	// One bit per candidate lets us size the result exactly. Do not grow or
	// rewrite a hit list that an earlier page snapshot may still be reading.
	var matched []uint64
	count := 0
	for i := range candidates {
		row := i
		if narrow {
			row = last.hits[i].row
		}
		co := rows[row].Commit
		if co.SummaryOnly && cache.blockByRow != nil {
			if block := cache.blockByRow[row]; block != 0 {
				full := p.enrich.blocks[block-1][co.OID]
				co = &full
			}
		} else if co.SummaryOnly && cache.blockCount != 0 {
			full := p.fullHistoryRow(*co)
			co = &full
		}
		if cache.matcher.Matches(co.Message, co.Author, co.Identity().Committer, co.OID) {
			if matched == nil {
				matched = make([]uint64, (candidates+63)/64)
			}
			matched[i/64] |= 1 << (i % 64)
			count++
		}
	}
	if count == 0 {
		return nil
	}
	if count == candidates && count == len(last.hits) {
		return last.hits
	}
	hits := make([]listFindHit, 0, count)
	for block, word := range matched {
		for ; word != 0; word &= word - 1 {
			i := block*64 + bits.TrailingZeros64(word)
			if narrow {
				hits = append(hits, last.hits[i])
			} else {
				hits = append(hits, listFindHit{id: rows[i].Commit.OID, row: i})
			}
		}
	}
	return hits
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

// Cached or partial hits can still be displayed while navigation is blocked.
// Reject before looking up a row, recording an intent or queuing a jump.
func (p *page) historyFindStepError() *commandPreparationError {
	if !p.historyFind.Enabled || p.hasComparisonTable() {
		return nil
	}
	if historyFindDraftError(p.historyFind) != nil {
		return &commandPreparationError{code: "search_invalid", message: "请先补全定位表达式"}
	}
	if p.scan.stopped {
		return &commandPreparationError{code: "search_canceled", message: "定位已取消，请重试或修改定位条件"}
	}
	if p.scan.failure != "" || p.scan.task.err != "" {
		return &commandPreparationError{code: "search_failed", message: "定位失败，请重试或修改定位条件"}
	}
	return nil
}

func (p *page) historyFindPlan(args uiCommandArgs, focus navigationFocus) (before, after commandKernelPresentation, swap func(), stored *prefs, err error) {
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
	before.Value = preferenceKey(old)
	special := false
	queueStep := false
	var moveTarget string
	switch {
	case !local && (args.Mode == "set" && args.Query != nil || args.Mode == "clear" && args.Query == nil):
		next = workspacesnapshot.AppListFind{Enabled: true}
		if args.Query != nil {
			next.Query = *args.Query
			// A literal supplied by automation can look like an expression to the editor.
			if expressionDraft("", next.Query, false) {
				next.Pinned = gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "提交", Text: next.Query}})
				next.Query = ""
			}
		}
	case !local && old.Enabled && (args.Mode == "cancel" || args.Mode == "retry"):
		special = true
	case !local && old.Enabled && args.Mode == "discard":
		next.Query, next.Editing, next.Current = "", "", ""
	case !local && (old.Enabled || args.Mode == "expression" && args.Query != nil) && (args.Mode == "group" || args.Mode == "ungroup" || args.Mode == "negate-group" || args.Mode == "remove-group" || args.Mode == "expression" || args.Mode == "pin" || args.Mode == "edit" || args.Mode == "join" || args.Mode == "remove" || args.Mode == "exclude"):
		terms, e := gitread.DecodeTerms(old.Pinned)
		if e != nil {
			err = e
			return
		}
		if args.Mode == "edit" {
			i, e := termIndex(args.Target, len(terms))
			if e != nil {
				err = e
				return
			}
			term := terms[i]
			next.Query, next.Kind, next.Regexp, next.Editing = term.Text, commandSearchKindID(term.Kind), term.Regexp, args.Target
		} else {
			mode, target := args.Mode, args.Target
			if mode == "pin" && old.Editing != "" {
				mode, target = "replace", old.Editing
			}
			kind := commandSearchKind(old.Kind)
			if kind == "" {
				kind = "提交"
			}
			if mode == "expression" {
				text := old.Query
				if args.Query != nil {
					text = *args.Query
				}
				next.Enabled = true
				terms, err = parseHistoryExpression(text, nil)
			} else if mode == "pin" && expressionDraft(old.Kind, old.Query, old.Regexp) {
				terms, err = parseHistoryExpression(old.Query, terms)
			} else {
				terms, err = changeTerms(terms, mode, target, gitread.HistoryTerm{Kind: kind, Text: old.Query, Regexp: old.Regexp})
			}
			if err != nil {
				return
			}
			next.Pinned = gitread.EncodeTerms(terms)
			if args.Mode == "pin" || args.Mode == "expression" {
				next.Query, next.Kind, next.Regexp = "", "", false
			}
			next.Editing = ""
		}
		next.Current = ""
	case !local && (old.Enabled || args.Mode == "locate") && (args.Kind != "" || args.Regexp != nil):
		next.Enabled = true
		if args.Kind != "" {
			next.Kind = args.Kind
			if args.Kind == "date" || args.Kind == "path" {
				next.Regexp = false
			}
		}
		if args.Regexp != nil {
			next.Regexp = *args.Regexp
		}
		if args.Query != nil {
			next.Query = *args.Query
		}
		next.Current = ""

	case args.Query != nil && args.Direction == "" && (args.Mode == "locate" || args.Mode == "" && (old.Enabled || local) || local && args.Mode == "filter"):
		next.Enabled = args.Mode == "locate" || args.Mode == "" && old.Enabled
		if next.Query != *args.Query {
			next.Query, next.Current = *args.Query, ""
		}
	case (args.Mode == "locate" || args.Mode == "filter") && args.Query == nil && args.Direction == "":
		next.Enabled = args.Mode == "locate"
	case args.Direction != "" && (args.Mode == "" || !local && args.Mode == "step") && args.Query == nil && (old.Enabled || local):
		if blocked := p.historyFindStepError(); blocked != nil {
			err = blocked
			return
		}
		// Visible rows may supply immediate highlights, but a direction is
		// meaningful only against the complete ordered hit list.
		if !local && p.historyIndex != nil {
			key := gitread.EncodeTerms(findTerms(old))
			queueStep = key != "" && (!p.scanMatches(key) || !p.scan.ready)
		}
		if !queueStep {
			hits := p.historyFindResults().hits
			hit := listFindStep(hits, old.Current, args.Direction)
			if !local && hit.id != "" {
				moveTarget, row = hit.id, -1
				if visible, ok := historyProjection(p).index.Lookup(hit.id); ok {
					next.Current, row = hit.id, visible
				}
			} else {
				next.Current, row = hit.id, hit.row
				if local && !old.Enabled && row >= 0 {
					row, _ = listFindCount(hits, next.Current)
					row--
				}
			}
		}
	default:
		err = fmt.Errorf("请指定搜索模式、定位词或移动方向")
		return
	}
	next.PreviousTerms = ""
	invalidDraft := !local && historyFindDraftError(next) != nil
	if invalidDraft && old.Pinned == next.Pinned {
		next.PreviousTerms = gitread.EncodeTerms(findTerms(old))
		next.Current = old.Current
	}
	after = textPresentation("history-find", "query", next.Query)
	after.Visible, after.Revision, after.Serial = next.Enabled, next.Current, before.Serial
	after.Value = preferenceKey(next)
	if row >= 0 || special || queueStep || moveTarget != "" {
		after.Serial++
	}
	swap = func() {
		p.historyFindIntent++
		if old != next {
			p.historyFindRevision++
		}
		if local && (next.Enabled != old.Enabled || !next.Enabled && next.Query != old.Query) {
			p.historyReadingVersion++
		}
		*state = next
		if old.Pinned != next.Pinned || old.Enabled != next.Enabled {
			p.termSelection = termSelection{}
		}
		if !local {
			if special {
				p.resetScan()
				if args.Mode == "cancel" {
					p.scan.key = gitread.EncodeTerms(findTerms(next))
					p.scan.stopped = true
				}
				p.historyFindRevision++
			} else if old.Enabled != next.Enabled || gitread.EncodeTerms(findTerms(old)) != gitread.EncodeTerms(findTerms(next)) {
				p.resetScan()
			}
			if invalidDraft {
				// A prior scan may finish for highlighting, but a delayed step
				// or out-of-window target must no longer change the viewport.
				p.scan.step = ""
				if p.scan.pending != "" {
					p.scan.task.stop()
					p.scan.pending = ""
				}
			} else if queueStep {
				p.scan.step = args.Direction
				p.scan.moveFocus = focus
			}
			if moveTarget != "" {
				if p.scan.task.busy && p.scan.pending != "" {
					p.scan.task.stop()
				}
				p.scan.pending = ""
				p.scan.moveFocus = focus
				if row < 0 || p.scan.ready && p.needsFindPreview(row) {
					p.scan.pending = moveTarget
				}
			}
			if args.Mode == "edit" {
				p.conditionFocus = "text"
				p.historyFocusSerial++
			}
		}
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
