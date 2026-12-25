package app

import (
	"fmt"
	"slices"
	"sync/atomic"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"

	"github.com/egoist/mygo/ui"
)

// Only the candidate is bound to MyGo. All model mutation (including legacy
// loaders/restoration) advances a runtime revision through these methods.
type historySelected struct {
	ui.Selection[string]
	revision uint64
}

func (s *historySelected) Add(id string) {
	if !s.Has(id) {
		s.Selection.Add(id)
		s.revision++
	}
}
func (s *historySelected) Remove(id string) {
	if s.Has(id) {
		s.Selection.Remove(id)
		s.revision++
	}
}
func (s *historySelected) Clear() {
	if s.Len() > 0 {
		s.Selection.Clear()
		s.revision++
	}
}
func (s *historySelected) replace(ids []string) {
	if s.Len() == len(ids) {
		same := true
		for _, id := range ids {
			if !s.Has(id) {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	s.Selection.Clear()
	for _, id := range ids {
		s.Selection.Add(id)
	}
	s.revision++
}

var historyCommandIdentity atomic.Uint64

type historyProjectionState struct {
	mergeSource             *gitread.Commit
	commitCount, mergeCount int
	mergeIDs                []string
	rows                    *graph.Row
	count                   int
	historyGeneration       uint64
	projection              uint64
	index                   *graph.CommitIndex
}

func historyProjection(p *page) *historyProjectionState {
	r := &p.historyProjection
	if p.commandInstance == 0 {
		p.commandInstance = historyCommandIdentity.Add(1)
	}
	var first *graph.Row
	if len(p.graph.Rows) > 0 {
		first = &p.graph.Rows[0]
	}
	rowsChanged := r.index == nil || r.rows != first || r.count != len(p.graph.Rows)
	if rowsChanged || r.historyGeneration != p.primaryJob.Seq {
		r.historyGeneration = p.primaryJob.Seq
		r.projection++
	}
	if rowsChanged {
		r.rows, r.count = first, len(p.graph.Rows)
		r.index = p.graph.RowIndex()
	}
	return r
}

func historyProjectionToken(p *page) string {
	r := historyProjection(p)
	return fmt.Sprintf("projection:%d:%d", p.commandInstance, r.projection)
}

func historySelectionToken(p *page) string {
	if p.commandInstance == 0 {
		historyProjection(p)
	}
	return fmt.Sprintf("selection:%d:%d", p.commandInstance, p.selected.revision)
}

type historySelectionIntent struct {
	owner        *session
	page         *page
	ids          []string
	chosen       []gitread.Commit // At most two, never retain a large selected set in results.
	row          int
	hiddenCursor string
	before       cmdkernel.Target
	target       cmdkernel.Target
	reuse        *cmdexec.Execution
	ready        bool
	reveal       bool
}

func selectionOf(e *cmdexec.Execution) *historySelectionIntent {
	return cmdexec.ValueOf[historySelectionIntent](e)
}

func (a *App) historySelectionPage(args cmdexec.Args) (*session, *page, error) {
	return a.commandOwnerPageByID(args, func(p *page) bool { return p.historyState() != nil })
}

func (a *App) historyOwner(s *session, p *page) cmdkernel.Owner {
	owner := cmdkernel.Owner{RepoIdentity: p.repo.Identity(), Worktree: p.repo.Path, PageID: p.id}
	if ref, ok := a.catalogLookup(p.repo.Location()); ok {
		owner.SourceID = ref.SourceID
	}
	return owner
}

// commandIdentity numbers the sessions; no two have ever had the same one.
func (s *session) commandIdentity() uint64 {
	if s.commandEpoch == 0 {
		s.commandEpoch = historyCommandIdentity.Add(1)
	}
	return s.commandEpoch
}

func (a *App) historyOwnerGuard(s *session, p *page) cmdkernel.Guard {
	s.commandIdentity()
	if p.commandInstance == 0 {
		historyProjection(p)
	}
	return cmdkernel.Guard{Owner: a.historyOwner(s, p), SourceEpoch: s.commandEpoch, PageIncarnation: p.commandInstance}
}

func (a *App) liveHistoryGuard(intent *historySelectionIntent) cmdkernel.Guard {
	for _, s := range a.sessions.All() {
		if s == intent.owner {
			for _, p := range s.pages.All() {
				if p == intent.page {
					return a.historyOwnerGuard(s, p)
				}
			}
			for _, p := range s.workPages {
				if p == intent.page {
					return a.historyOwnerGuard(s, p)
				}
			}
		}
	}
	return cmdkernel.Guard{}
}

// One or two visible commits are the common navigation case. Folded keys use
// the loaded traversal so a hidden selection keeps its original ordering.
func smallHistorySelection(p *page, selected *ui.Selection[string]) ([]gitread.Commit, bool) {
	if selected.Len() == 0 {
		return nil, true
	}
	if selected.Len() > 2 || len(p.graph.Rows) == 0 || len(p.commits) != len(p.graph.Rows) {
		return nil, false
	}
	projection := &p.historyProjection
	if projection.rows != &p.graph.Rows[0] || projection.count != len(p.graph.Rows) {
		return nil, false
	}
	var indices [2]int
	n := 0
	for id := range selected.All() {
		i, ok := projection.index.Lookup(id)
		if !ok || p.commits[i].OID != id {
			return nil, false
		}
		indices[n] = i
		n++
	}
	if n == 2 && indices[0] > indices[1] {
		indices[0], indices[1] = indices[1], indices[0]
	}
	commits := make([]gitread.Commit, n)
	for j, i := range indices[:n] {
		commits[j] = p.commits[i]
	}
	return commits, true
}

func (a *App) historyTarget(s *session, p *page) cmdkernel.Target {
	target := cmdkernel.Target{Owner: a.historyOwner(s, p), SelectionCount: p.selected.Len(), SelectionKey: historySelectionToken(p)}
	if p.selected.Len() <= 2 {
		for _, commit := range selectedHistory(p) {
			target.ObjectIDs = append(target.ObjectIDs, commit.OID)
		}
	}
	return target
}

func (a *App) resolveHistorySelection(args cmdexec.Args) (*historySelectionIntent, error) {
	s, p, err := a.historySelectionPage(args)
	if err != nil {
		return nil, err
	}
	projection := historyProjection(p)
	if args.ProjectionToken != "" && args.ProjectionToken != historyProjectionToken(p) {
		return nil, fmt.Errorf("历史行已变化，请重新查询")
	}
	if args.SelectionToken != "" && args.SelectionToken != historySelectionToken(p) {
		return nil, fmt.Errorf("选集已变化，请重新查询")
	}
	allowed := map[string]map[string]bool{
		"replace": {"commits": true}, "all": {}, "clear": {}, "toggle": {"target": true},
		"range": {"first": true, "last": true, "operation": true}, "ranges": {"ranges": true},
	}
	fields, ok := allowed[args.Mode]
	if !ok {
		return nil, fmt.Errorf("请选择选择方式")
	}
	for key := range args.Present {
		if !fields[key] && key != "mode" && key != "page" && key != "repository" && key != "projectionToken" && key != "selectionToken" && key != "cursor" {
			return nil, fmt.Errorf("选择方式不接受参数：%s", key)
		}
	}
	if args.Mode != "clear" && args.Mode != "replace" && args.ProjectionToken == "" {
		return nil, fmt.Errorf("批量选择需要历史行版本")
	}
	if (args.Mode == "toggle" || args.Mode == "ranges" || args.Mode == "range" && args.Operation != "replace") && args.SelectionToken == "" {
		return nil, fmt.Errorf("增减选择需要选集版本")
	}
	check := func(id string) (int, error) {
		row, ok := projection.index.Lookup(id)
		if !ok || !fixedFileRevision(id) {
			return 0, fmt.Errorf("提交不在当前可选择历史中：%s", id)
		}
		return row, nil
	}
	var selected ui.Selection[string]
	if args.Mode == "toggle" || args.Mode == "ranges" || args.Mode == "range" && args.Operation != "replace" {
		for id := range p.selected.All() {
			selected.Add(id)
		}
	}
	switch args.Mode {
	case "replace":
		if args.Commits == nil {
			return nil, fmt.Errorf("请提供提交数组，清空可使用空数组")
		}
		for _, id := range args.Commits {
			if _, err := check(id); err != nil {
				return nil, err
			}
			selected.Add(id)
		}
	case "all":
		for _, row := range p.graph.Rows {
			selected.Add(row.Commit.OID)
		}
	case "toggle":
		if _, err := check(args.Target); err != nil {
			return nil, err
		}
		if selected.Has(args.Target) {
			selected.Remove(args.Target)
		} else {
			selected.Add(args.Target)
		}
	case "range", "ranges":
		ranges := args.Ranges
		if args.Mode == "range" {
			ranges = []cmdexec.SelectionRange{{First: args.First, Last: args.Last, Operation: args.Operation}}
		}
		if len(ranges) == 0 && args.Mode == "ranges" { /* Cursor-only change is valid. */
		}
		for _, r := range ranges {
			lo, err := check(r.First)
			if err != nil {
				return nil, err
			}
			hi, err := check(r.Last)
			if err != nil {
				return nil, err
			}
			if lo > hi {
				lo, hi = hi, lo
			}
			if r.Operation != "replace" && r.Operation != "add" && r.Operation != "remove" {
				return nil, fmt.Errorf("区间操作无效")
			}
			if r.Operation == "replace" {
				selected.Clear()
			}
			for i := lo; i <= hi; i++ {
				id := p.graph.Rows[i].Commit.OID
				if r.Operation == "remove" {
					selected.Remove(id)
				} else {
					selected.Add(id)
				}
			}
		}
	}
	intent := &historySelectionIntent{owner: s, page: p, row: p.row, before: a.historyTarget(s, p)}
	candidates := p.commits
	if small, ok := smallHistorySelection(p, &selected); ok {
		candidates = small
	}
	for _, commit := range candidates {
		if selected.Has(commit.OID) {
			intent.ids = append(intent.ids, commit.OID)
			if len(intent.chosen) < 2 {
				intent.chosen = append(intent.chosen, commit)
			}
		}
	}
	if len(intent.ids) > 2 {
		intent.chosen = nil
	}
	if args.Cursor != "" {
		intent.row, err = check(args.Cursor)
		if err != nil {
			return nil, err
		}
	} else if len(intent.ids) > 0 {
		cursor := intent.ids[0]
		if selected.Has(historyGraphCursor(p)) && (args.Mode == "toggle" || args.Mode == "range" && args.Operation != "replace" || args.Mode == "ranges") {
			cursor = historyGraphCursor(p)
		}
		if row, visible := projection.index.Lookup(cursor); visible {
			intent.row = row
		} else {
			intent.row, intent.hiddenCursor = -1, cursor
		}
	} else {
		intent.row = -1
	}
	intent.target = cmdkernel.Target{Owner: intent.before.Owner, SelectionCount: len(intent.ids)}
	if len(intent.ids) <= 2 {
		intent.target.ObjectIDs = slices.Clone(intent.ids)
	}
	// Same-set reselect keeps the revision so an in-flight typed read remains valid.
	next := p.selected.revision
	if !sameHistoryIDs(&p.selected, intent.ids) {
		next++
	}
	intent.target.SelectionKey = fmt.Sprintf("selection:%d:%d", p.commandInstance, next)
	if len(intent.chosen) == 1 && selectedCommitMatches(p, intent.chosen[0]) {
		intent.ready = detailMatchesSnapshot(p) && !p.detailJob.Busy && !p.fileJob.Busy && p.detailJob.Result != "input_blocked" && p.fileJob.Result != "input_blocked"
		for _, j := range []*cmdexec.Slot{&p.detailJob, &p.fileJob} {
			if j.Busy && j.Command != nil {
				old := j.Command.Execution
				if selectionOf(old) != nil && !old.Kernel.Reused && old.Kernel.Running() && old.Kernel.Result.Target.Equal(intent.target) && old.Kernel.Guard.Matches(a.historyOwnerGuard(s, p)) {
					intent.reuse = old
					break
				}
			}
		}
	}
	return intent, nil
}

func sameHistoryIDs(s *historySelected, ids []string) bool {
	if s.Len() != len(ids) {
		return false
	}
	for _, id := range ids {
		if !s.Has(id) {
			return false
		}
	}
	return true
}

func selectedCommitMatches(p *page, c gitread.Commit) bool {
	old := p.repo.EmptyTree
	if len(c.Parents) > 0 {
		old = c.Parents[0]
	}
	if c.Shallow {
		old = ""
	}
	return p.selected.Len() == 1 && p.selected.Has(c.OID) && p.commit.OID == c.OID && p.Comparison.New == c.OID && p.Comparison.Old == old && p.Scope == "" && p.detailJob.Err == "" && p.fileJob.Err == ""
}
