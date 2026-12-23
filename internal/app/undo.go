package app

import (
	"maps"
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/workspacesnapshot"
)

// These commands are created only from live UI state. Persisted activity records
// are descriptive data, never executable undo instructions.
const undoCapacity = 50

type undoHistory struct {
	past, future []undoCommand
	busy         bool
	cancel       func()
	notice       string
	current      *undoReplayIntent
	generation   uint64
}

type undoCommand struct {
	group            *undoGroup
	id               string
	origin, latest   *undoReceiptReference
	kind             string
	pageID, worktree string
	before, after    filterState
	bookmark         Bookmark
	wasStarred       bool
	starIndex        int
	closed           *savedPage
	index            int
}
type filterState struct {
	ReferenceMode string `json:",omitempty"`

	Context          []string
	Query            gitread.Query
	Included, Hidden map[string]bool
}

func cloneFlags(v map[string]bool) map[string]bool {
	r := map[string]bool{}
	for k, on := range v {
		if on {
			r[k] = true
		}
	}
	return r
}
func filterQuery(q gitread.Query) gitread.Query {
	q.Skip = 0
	q.Limit = 0
	q.Tips = nil
	q.Filters = slices.Clone(q.Filters)
	q.Exact = slices.Clone(q.Exact)
	if len(q.Filters) == 0 {
		q.Filters = nil
	}
	if len(q.Exact) == 0 {
		q.Exact = nil
	}
	return q
}
func currentFilter(s *session, p *page) filterState {
	q := p.query
	q.Text, q.Kind = historySearchInputs(p)
	q.Regexp = historySearchRegexp(p)
	q.Filters = slices.Clone(p.historyFilters)
	q.Path, q.Since, q.Until, q.Follow = p.queryPath, p.since, p.until, p.follow
	source := p.sourceRev
	if hasHistory(p) {
		source = ""
	} // Displayed blob revision is not a query owner.
	scope := []string{p.kind, p.repo.Path, source}
	if p.kind == "file" || p.kind == "revision" {
		scope = append(scope, p.query.Tips...)
	}
	return filterState{ReferenceMode: p.referenceMode, Context: scope, Query: filterQuery(q), Included: cloneFlags(p.included), Hidden: cloneFlags(p.hidden)}
}

// Older snapshots included the currently displayed blob revision in Context.
// Ignore only that derived slot; page kind, worktree, frozen tips, query and
// unsubmitted input checks continue to protect the actual owned fields.
func sameFilterState(a, b filterState) bool {
	normalize := func(v filterState) filterState {
		if len(v.Context) >= 3 && (v.Context[0] == "history" || v.Context[0] == "file" || v.Context[0] == "revision") {
			v.Context = slices.Clone(v.Context)
			v.Context[2] = ""
		}
		return v
	}
	return reflect.DeepEqual(normalize(a), normalize(b))
}
func installFilter(s *session, p *page, v filterState) {
	p.query.Order = v.Query.Order
	p.query.Exact = slices.Clone(v.Query.Exact)
	p.queryText, p.queryKind, p.searchRegexp = v.Query.Text, v.Query.Kind, v.Query.Regexp
	p.queryPath, p.since, p.until, p.follow = v.Query.Path, v.Query.Since, v.Query.Until, v.Query.Follow
	p.historyFilters = slices.Clone(v.Query.Filters)
	p.included, p.hidden = cloneFlags(v.Included), cloneFlags(v.Hidden)
	p.referenceMode = v.ReferenceMode
}
func (s *session) pushUndo(cmd undoCommand) bool {
	if s.undo.busy {
		return false
	}
	if cmd.id == "" {
		cmd.id = operation.Token()
	}
	if !validUndoSize(cmd) {
		s.clearDiscardedUndoGroups(s.undo.future)
		s.undo.future = nil
		s.undo.notice = "此操作状态过大，未加入撤销历史"
		return false
	}
	s.clearDiscardedUndoGroups(s.undo.future)
	s.undo.past = append(s.undo.past, cmd)
	if len(s.undo.past) > undoCapacity {
		s.clearDiscardedUndoGroups(s.undo.past[:len(s.undo.past)-undoCapacity])
		s.undo.past = slices.Clone(s.undo.past[len(s.undo.past)-undoCapacity:])
	}
	s.undo.future = nil
	s.undo.notice = ""
	return true
}
func bookmarkIndex(xs []Bookmark, b Bookmark) int {
	return slices.IndexFunc(xs, func(v Bookmark) bool { return v.Kind == b.Kind && v.Target == b.Target && v.Path == b.Path })
}
func (a *App) undoReady(s *session, redo bool) (undoCommand, string) {
	if s == nil || s.repo == nil {
		return undoCommand{}, "没有可撤销的操作"
	}
	if s.undo.busy {
		return undoCommand{}, "正在恢复筛选…"
	}
	stack := s.undo.past
	if redo {
		stack = s.undo.future
	}
	if len(stack) == 0 {
		return undoCommand{}, "没有可撤销的操作"
	}
	cmd := stack[len(stack)-1]
	if undoOriginKind(cmd.kind) == "" || !validUndoSize(cmd) || cmd.starIndex < 0 || cmd.index < 0 || cmd.kind == "close-page" && (cmd.closed == nil || cmd.index == 0 || cmd.closed.PageID != cmd.pageID) {
		return cmd, "逆向载荷无效或不支持"
	}
	if cmd.kind == "favorite" {
		expected := !cmd.wasStarred
		if redo {
			expected = cmd.wasStarred
		}
		if (bookmarkIndex(a.prefs.Stars[s.repo.Identity()], cmd.bookmark) >= 0) != expected {
			return cmd, "收藏已变化，无法恢复此操作"
		}
	} else if cmd.kind == "close-page" {
		p := findUndoPage(s, cmd.pageID)
		if !redo && p != nil {
			return cmd, "页面已经存在"
		}
		if redo && (p == nil || s.pages.IndexOf(p) <= 0 || s.current() != p || !sameClosedPage(pageSnapshot(p), *cmd.closed)) {
			return cmd, "页面已变化，请先返回原页面"
		}
	} else {
		p := findUndoPage(s, cmd.pageID)
		if p == nil || p.repo.Path != cmd.worktree || p.restorePending() || p.historyJob.busy {
			return cmd, "目标历史不可用或正在加载"
		}
		expected := cmd.after
		if redo {
			expected = cmd.before
		}
		if cmd.kind == "scope" {
			// sourceRev follows the selected file and may become empty with
			// filtered-out history. It is not an owner of repository ref scope.
			if !p.dynamicReferences() || !scopeFlagsMatch(p, expected) {
				return cmd, "引用范围已变化，请先恢复原范围"
			}
		} else if !sameFilterState(currentFilter(s, p), expected) {
			return cmd, "筛选或搜索输入已变化，请先恢复原条件"
		}
	}
	return cmd, ""
}
func findUndoPage(s *session, id string) *page {
	for _, p := range s.pages.All() {
		if p.id == id {
			return p
		}
	}
	return nil
}
func sameClosedPage(a, b savedPage) bool {
	// Ignore automatic reading geometry, but protect user input as well as navigation.
	return reflect.DeepEqual(a.ReadingOptions, b.ReadingOptions) && sameSidebarIntent(a.Sidebar, b.Sidebar) && a.ReferenceMode == b.ReferenceMode && maps.Equal(a.Included, b.Included) && maps.Equal(a.Hidden, b.Hidden) && reflect.DeepEqual(a.Selected, b.Selected) && a.FileFilter == b.FileFilter && a.DiffContext == b.DiffContext && a.Mode == b.Mode && a.Preview == b.Preview && a.Side == b.Side && a.OnlyFile == b.OnlyFile && a.FullContext == b.FullContext && a.FilesHidden == b.FilesHidden && a.DetailsHidden == b.DetailsHidden && reflect.DeepEqual(a.Inputs, b.Inputs) && a.PageID == b.PageID && a.Path == b.Path && a.Kind == b.Kind && a.Commit == b.Commit && a.SourceRev == b.SourceRev && a.CurrentPath == b.CurrentPath && a.Comparison == b.Comparison && reflect.DeepEqual(a.Query.Tips, b.Query.Tips) && reflect.DeepEqual(filterQuery(a.Query), filterQuery(b.Query))
}
func installedFilterState(q gitread.Query, requested filterState) filterState {
	requested.Query = filterQuery(q)
	return requested
}

// The receipt payload key is persisted with workspace v2. Its shape must stay
// independent of new runtime/SDK fields, just like the workspace wire document.
func cmdState(cmd undoCommand) any {
	return struct {
		Kind, PageID, Worktree string
		Before, After          workspacesnapshot.AppFilterState
		Bookmark               workspacesnapshot.AppBookmark
		WasStarred             bool
		StarIndex              int
		Closed                 *workspacesnapshot.AppSavedPage
		Index                  int
	}{cmd.kind, cmd.pageID, cmd.worktree, encodeAppFilterState(cmd.before), encodeAppFilterState(cmd.after), encodeAppBookmark(cmd.bookmark), cmd.wasStarred, cmd.starIndex, snapshotPointer(cmd.closed, encodeAppSavedPage), cmd.index}
}

func captureFilterReferences(p *page) *filterState {
	if p == nil {
		return nil
	}
	return &filterState{ReferenceMode: p.referenceMode, Included: cloneFlags(p.included), Hidden: cloneFlags(p.hidden)}
}

func filterBaseline(p *page, execution *uiCommandExecution) *filterState {
	if p.appliedFilter == nil {
		return nil
	}
	v := *p.appliedFilter
	refs := captureFilterReferences(p)
	if execution != nil && execution.filterReferences != nil {
		refs = execution.filterReferences
	}
	v.ReferenceMode = refs.ReferenceMode
	v.Included, v.Hidden = cloneFlags(refs.Included), cloneFlags(refs.Hidden)
	return &v
}

func cloneFilterState(v *filterState) *filterState {
	if v == nil {
		return nil
	}
	out := *v
	out.Query = cloneUIQuery(v.Query)
	out.Context = append([]string(nil), v.Context...)
	out.Included, out.Hidden = cloneFlags(v.Included), cloneFlags(v.Hidden)
	return &out
}
