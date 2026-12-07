package collaboration

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	TodoComposite       = "composite"
	MaxTodoItems        = 24
	MaxTodoItemNote     = 512
	MaxTodoItemExcerpt  = 4096
	MaxTodoExcerptLines = 24
)

// TodoSource is a verified location snapshot, with no runtime ref or raw patch.
// The digest and original worktree version are kept even if Git later changes.
type TodoSource struct {
	Anchor          Anchor `json:"anchor,omitzero"`
	Commit          string `json:"commit,omitempty"`
	Old             string `json:"old,omitempty"`
	New             string `json:"new,omitempty"`
	Path            string `json:"path,omitempty"`
	Side            string `json:"side,omitempty"`
	Scope           string `json:"scope,omitempty"`
	Version         string `json:"version,omitempty"`
	Worktree        string `json:"worktree,omitempty"`
	Identity        string `json:"identity,omitempty"`
	Expected        string `json:"expected,omitempty"`
	FixedVersion    string `json:"fixedVersion,omitempty"`
	SourceDigest    string `json:"sourceDigest,omitempty"`
	WorktreeHead    string `json:"worktreeHead,omitempty"`
	HasWorktreeHead bool   `json:"hasWorktreeHead,omitempty"`
	PinLine         bool   `json:"pinLine,omitempty"`
	Parent          int    `json:"parent,omitempty"`
	Start           int    `json:"start,omitempty"`
	End             int    `json:"end,omitempty"`
}

type TodoItem struct {
	ID           string     `json:"id,omitempty"`
	PublicNumber uint64     `json:"publicNumber,omitempty"`
	Kind         string     `json:"kind"`
	Target       string     `json:"target,omitempty"`
	Source       TodoSource `json:"source,omitzero"`
	Note         string     `json:"note,omitempty"`
	SourceMark   uint64     `json:"sourceMarkNumber,omitempty"`
	ProposedBy   Actor      `json:"proposedBy,omitzero"`
	AddedBy      Actor      `json:"addedBy,omitzero"`
	Excerpt      string     `json:"excerpt,omitempty"`
}

type TodoItemChange struct {
	Action   string   `json:"action"`
	Item     TodoItem `json:"item,omitzero"`
	ID       string   `json:"id,omitempty"`
	Position int      `json:"position,omitempty"` // one-based position after a move
	Note     string   `json:"note,omitempty"`
}

func appendOnlyTodoItems(edits []TodoItemChange) bool {
	return len(edits) != 0 && !slices.ContainsFunc(edits, func(e TodoItemChange) bool { return e.Action != "add" })
}

func applyTodoItems(state State, t *Todo, edits []TodoItemChange, actor Actor) error {
	if len(edits) > MaxTodoItems {
		return errors.New("事项引用修改过多")
	}
	for _, edit := range edits {
		i := slices.IndexFunc(t.Items, func(item TodoItem) bool { return item.ID == edit.ID })
		if i < 0 && edit.Action != "add" {
			return errors.New("引用条目不存在")
		}
		switch edit.Action {
		case "add":
			item := edit.Item
			if len(t.Items) >= MaxTodoItems {
				return errors.New("事项引用已达上限")
			}
			if !validTodoItem(state, *t, item) {
				return errors.New("引用目标已失效或不属于该仓库")
			}
			item.ID, item.PublicNumber, item.AddedBy = ID(), 0, actor
			t.Items = append(t.Items, item)
		case "remove":
			t.Items = slices.Delete(t.Items, i, i+1)
		case "move":
			to := edit.Position - 1
			if to < 0 || to >= len(t.Items) {
				return errors.New("引用条目序号超出范围")
			}
			item := t.Items[i]
			t.Items = slices.Insert(slices.Delete(t.Items, i, i+1), to, item)
		case "note":
			if !validTodoNote(edit.Note) {
				return errors.New("引用说明过长或格式无效")
			}
			t.Items[i].Note = edit.Note
		default:
			return errors.New("未知事项引用修改")
		}
	}
	if len(t.Items) == 0 {
		t.Items = nil
	}
	return nil
}

func validTodoNote(s string) bool {
	return len(s) <= MaxTodoItemNote && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func validTodoItem(state State, t Todo, item TodoItem) bool {
	if !validTodoNote(item.Note) || len(item.Excerpt) > MaxTodoItemExcerpt || !utf8.ValidString(item.Excerpt) ||
		strings.Count(item.Excerpt, "\n") >= MaxTodoExcerptLines || strings.ContainsRune(item.Excerpt, 0) {
		return false
	}
	if item.Kind != "git" && item.Excerpt != "" {
		return false
	}
	switch item.Kind {
	case "todo":
		return item.Target != t.ID && state.Todos[item.Target].Space == t.Space
	case "thread":
		return state.Threads[item.Target].Space == t.Space
	case "comment":
		c := state.Comments[item.Target]
		return !c.Retracted && state.Threads[c.Thread].Space == t.Space
	case "git":
		q := item.Source
		return item.Target == "" && q.Identity != "" && q.Anchor.Patch == "" && q.Anchor.Snapshot == "" &&
			(q.Anchor.Kind != "" || q.Commit != "" || q.New != "" || q.Version != "" || q.Scope != "")
	default:
		return false
	}
}

func hasCompositeData(state State) bool {
	for _, t := range state.Todos {
		if t.Type == TodoComposite || len(t.Items) != 0 {
			return true
		}
	}
	for _, r := range state.Receipts {
		if r.CompositeKey != "" {
			return true
		}
	}
	return false
}

func (s *Store) CLICompositeReceipt(repo, key, digest string, actor Actor) (Result, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.state.Receipts[receiptKey(repo, key, actor)]
	if ok && r.CompositeKey != digest {
		return Result{}, true, ErrRequestKey
	}
	return r.Result, ok, nil
}

func (s *Store) numberedTodo(id string, t Todo) Todo {
	t.PublicNumber = s.publicNumber("todo", id)
	t.ThreadIDs = slices.Clone(t.ThreadIDs)
	t.Items = slices.Clone(t.Items)
	for i := range t.Items {
		t.Items[i].PublicNumber = s.publicNumber("todo-item", t.Items[i].ID)
	}
	return t
}

type TodoItemTarget struct {
	Number    uint64
	Title     string
	Entry     string
	Comment   string
	Anchor    Anchor
	Available bool
}

func DescribeTodoItem(state State, space string, item TodoItem) TodoItemTarget {
	switch item.Kind {
	case "todo":
		t, ok := state.Todos[item.Target]
		if ok && t.Space == space {
			return TodoItemTarget{Number: t.PublicNumber, Title: t.Title, Entry: t.ID, Anchor: t.Anchor, Available: true}
		}
	case "thread", "comment":
		threadID, commentID := item.Target, ""
		if item.Kind == "comment" {
			c := state.Comments[item.Target]
			threadID, commentID = c.Thread, c.ID
		}
		t := state.Threads[threadID]
		if t.ID != "" && t.Space == space {
			c := state.Comments[RootComment(state, t.ID)]
			number := t.PublicNumber
			if item.Kind == "comment" {
				c = state.Comments[commentID]
				number = c.PublicNumber
			}
			if c.ID != "" && !c.Retracted {
				title := strings.TrimSpace(strings.SplitN(c.Body, "\n", 2)[0])
				runes := []rune(title)
				if len(runes) > 100 {
					title = string(runes[:100]) + "…"
				}
				if title == "" {
					title = AnchorTag(t.Anchor.Kind)
				}
				return TodoItemTarget{Number: number, Title: title, Entry: "thread:" + t.ID, Comment: commentID,
					Anchor: t.Anchor, Available: true}
			}
		}
	case "git":
		q := item.Source
		title := q.Anchor.Path
		if title == "" {
			title = q.Path
		}
		if title == "" {
			title = AnchorTag(q.Anchor.Kind)
		}
		return TodoItemTarget{Title: title, Anchor: q.Anchor, Available: true}
	}
	return TodoItemTarget{}
}
