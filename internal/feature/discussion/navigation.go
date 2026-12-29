package discussion

import (
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

// A plan either publishes a prepared collaboration change or asks the
// shared reading lifecycle to visit a stable target in a workspace.
type Plan struct {
	Change                                                    *Change
	Command, Repository, Page, Target, Mode, Source, Revision string
}
type OpenRequest struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Mode       string `json:"mode,omitempty"`
}
type LocateRequest struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
}
type ItemRequest struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Source     string `json:"source,omitempty"`
	Revision   string `json:"revision,omitempty"`
}

func prepareOpen(h Host, r OpenRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Plan{Command: "todo.open", Repository: r.Repository, Page: r.Page, Target: r.Target, Mode: r.Mode})
}
func prepareLocate(h Host, r LocateRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Plan{Command: "comment.locate", Repository: r.Repository, Page: r.Page, Target: r.Target})
}
func prepareItem(h Host, r ItemRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Plan{Command: "todo.item.open", Repository: r.Repository, Page: r.Page, Target: r.Target, Source: r.Source, Revision: r.Revision})
}

// CheckOpen is called at both admission and publication, since a handoff
// may have replaced the store or removed an entry.
func CheckOpen(store *collaboration.Store, space, target string) error {
	if target == "" {
		return nil
	}
	if store == nil {
		return fmt.Errorf("协作存储不可用")
	}
	todo, ok := store.Context([]string{target}, nil).Todos[target]
	if !ok || todo.Space != space {
		return fmt.Errorf("事项不属于该仓库")
	}
	return nil
}
func Location(state collaboration.State, space, target string) (collaboration.Anchor, error) {
	if id, ok := strings.CutPrefix(target, "thread:"); ok {
		th, ok := state.Threads[id]
		if !ok || th.Space != space {
			return collaboration.Anchor{}, fmt.Errorf("讨论不存在")
		}
		return th.Anchor, nil
	}
	todo, ok := state.Todos[target]
	if !ok || todo.Space != space {
		return collaboration.Anchor{}, fmt.Errorf("事项不存在")
	}
	return todo.Anchor, nil
}
func Item(todo collaboration.Todo, revision, id string) (collaboration.TodoItem, error) {
	value, _ := strconv.ParseUint(revision, 10, 64)
	index := slices.IndexFunc(todo.Items, func(item collaboration.TodoItem) bool { return item.ID == id })
	if todo.Revision != value || index < 0 {
		return collaboration.TodoItem{}, &feature.Rejection{Code: "revision_conflict", Message: "事项引用已变化，请重新选择"}
	}
	return todo.Items[index], nil
}
func ItemCurrent(state collaboration.State, id, target string, revision uint64, source bool, entry, comment string) bool {
	todo := state.Todos[id]
	return todo.ID != "" && todo.Revision == revision && slices.ContainsFunc(todo.Items, func(item collaboration.TodoItem) bool {
		if item.ID != target {
			return false
		}
		current := collaboration.DescribeTodoItem(state, todo.Space, item)
		return current.Available && (source || current.Entry == entry && current.Comment == comment)
	})
}

// Prefer the addressed page over the first matching sibling, including
// when a background Todo page was explicitly addressed.
func TodoDestination[T comparable](origin T, rows iter.Seq2[int, T], hasList func(T) bool) T {
	if hasList(origin) {
		return origin
	}
	for _, v := range rows {
		if hasList(v) {
			return v
		}
	}
	var zero T
	return zero
}

// A reused tab without an explicit target keeps its selection and
// composer. A new tab always starts with its requested selection.
type TodoTarget struct{ Entry, Comment string }

func (s State) OpenedTodo(v TodoTarget, created bool) State {
	if !created && v.Entry == "" {
		return s
	}
	s = s.SelectedEntry(v.Entry)
	if v.Comment != "" {
		s = s.SelectedComment(v.Entry, v.Comment)
	}
	return s
}

// SnapshotPatch preserves the legacy unprefixed thread fallback ahead of Todos.
func SnapshotPatch(state collaboration.State, thread string, currentSpace func() string) (string, error) {
	th, ok := state.Threads[ThreadID(thread)]
	anchor := th.Anchor
	space := th.Space
	if !ok {
		t, found := state.Todos[thread]
		ok = found
		anchor = t.Anchor
		space = t.Space
	}
	if !ok || space != currentSpace() || anchor.Snapshot == "" {
		return "", fmt.Errorf("评论快照不可用")
	}
	return anchor.Patch, nil
}

type VisitKind uint8

const (
	UnsupportedVisit VisitKind = iota
	VisitTodo
	VisitItem
	VisitComment
)

func (p Plan) VisitKind() VisitKind {
	switch p.Command {
	case "todo.open":
		return VisitTodo
	case "todo.item.open":
		return VisitItem
	case "comment.locate":
		return VisitComment
	default:
		return UnsupportedVisit
	}
}

// Visit is resolved before the host takes the original page guard. Admission
// and publication check the same store contract for a Todo.
type Visit struct{ NewTodo, LocateComment bool }

func (p Plan) Visit(store *collaboration.Store, space func() string, restoring func() bool) (Visit, error) {
	switch p.VisitKind() {
	case VisitTodo:
		if err := CheckOpen(store, space(), p.Target); err != nil {
			return Visit{}, err
		}
		return Visit{NewTodo: p.Mode == "new"}, nil
	case VisitComment:
		if restoring() {
			return Visit{}, fmt.Errorf("请等待读取完成")
		}
		return Visit{LocateComment: true}, nil
	default:
		return Visit{}, fmt.Errorf("missing formal reading resolver: %s", p.Command)
	}
}

type ItemSource struct {
	Space string
	State collaboration.State
	Todo  collaboration.Todo
	Item  collaboration.TodoItem
}

// ResolveItem accepts only the still-selected composition. No store access
// is allowed for a hidden, stale or obstructed source.
func (p Plan) ResolveItem(store *collaboration.Store, foreground bool, selected func() string, modal func() bool, space func() string) (ItemSource, error) {
	if !foreground || selected() != p.Source || modal() || store == nil {
		return ItemSource{}, &feature.Rejection{Code: "view_changed", Message: "原组合事项已离开前台"}
	}
	s := space()
	state := store.Published(map[string]bool{s: true})
	todo := state.Todos[p.Source]
	item, err := Item(todo, p.Revision, p.Target)
	if err != nil {
		return ItemSource{}, err
	}
	return ItemSource{Space: s, State: state, Todo: todo, Item: item}, nil
}
