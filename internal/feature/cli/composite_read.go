package cli

import (
	"fmt"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type CompositeItem struct {
	Number         uint64               `json:"number"`
	Ref            string               `json:"ref"`
	Kind           string               `json:"kind"`
	TargetNumber   uint64               `json:"targetNumber,omitempty"`
	TargetRef      string               `json:"targetRef,omitempty"`
	Title          string               `json:"title,omitempty"`
	Note           string               `json:"note,omitempty"`
	SourceMark     uint64               `json:"sourceMarkNumber,omitempty"`
	ProposedBy     collaboration.Actor  `json:"proposedBy,omitzero"`
	AddedBy        collaboration.Actor  `json:"addedBy,omitzero"`
	LocationStatus string               `json:"locationStatus"`
	Source         collaboration.Anchor `json:"source,omitzero"`
	SourceRef      string               `json:"sourceRef,omitempty"`
	HasExcerpt     bool                 `json:"hasExcerpt,omitempty"`
	Excerpt        string               `json:"excerpt,omitempty"`
	ReplyTarget    string               `json:"replyTarget,omitempty"`
	ReplyParent    string               `json:"replyParent,omitempty"`
}

func (s TodoScope) compositeItem(space string, item collaboration.TodoItem, selected bool) CompositeItem {
	ref := (Object{"todo-item", space, item.ID, item.PublicNumber}).Ref(s.Instance)
	p := CompositeItem{Number: item.PublicNumber, Ref: ref, Kind: item.Kind, Note: item.Note, SourceMark: item.SourceMark,
		ProposedBy: item.ProposedBy, AddedBy: item.AddedBy, LocationStatus: "recorded"}
	source, status := s.CompositeItemSource(space, item)
	target := collaboration.DescribeTodoItem(s.State, space, item)
	if !target.Available {
		p.LocationStatus = "target_unavailable"
		return p
	}
	if item.Kind == "git" && !s.ContentRead {
		p.LocationStatus = "permission_denied"
		return p
	}
	p.Title, p.TargetNumber = target.Title, target.Number
	if target.Number != 0 {
		p.TargetRef = (Object{item.Kind, space, item.Target, target.Number}).Ref(s.Instance)
		p.ReplyTarget = p.TargetRef
		if item.Kind == "comment" {
			p.ReplyParent = p.TargetRef
			p.ReplyTarget = s.threadObject(s.State.Comments[item.Target].Thread).Ref(s.Instance)
		}
	}
	if status == "" && s.ContentRead {
		p.Source = SafeSource(source.Anchor)
		if p.Source.Kind == "" {
			p.Source = collaboration.Anchor{Kind: "file", OID: source.FixedVersion, Old: source.Old, New: source.New,
				Path: source.Path, Side: source.Side, Source: source.Scope, Worktree: source.Worktree,
				Line: source.Start, EndLine: source.End}
		}
		p.SourceRef = ref
		if source.Scope != "" || source.Anchor.Worktree != "" || source.Version == "worktree" || source.Version == "index" {
			p.LocationStatus = "needs_check"
		}
	}
	if s.ContentRead {
		p.HasExcerpt = item.Excerpt != ""
		if selected {
			p.Excerpt = item.Excerpt
		}
	}
	return p
}

func (s TodoScope) CompositeItemSource(space string, item collaboration.TodoItem) (collaboration.TodoSource, string) {
	target := collaboration.DescribeTodoItem(s.State, space, item)
	switch {
	case !target.Available:
		return collaboration.TodoSource{}, "target_unavailable"
	case item.Kind == "git":
		return item.Source, ""
	case target.Anchor.Kind == "" || target.Anchor.Kind == "repo" || target.Anchor.Kind == "todo":
		return collaboration.TodoSource{}, "none"
	default:
		return TodoSource("", AnchorTarget(target.Anchor)), ""
	}
}

func (s TodoScope) CompositeReference(repo, ref string) (collaboration.Todo, collaboration.TodoItem, bool) {
	value, _ := strings.CutPrefix(ref, fmt.Sprintf("xggit:%s:%s:todo-item:", s.Instance, repo))
	n := MarkNumber(value)
	if n == 0 || !s.Spaces[repo] {
		return collaboration.Todo{}, collaboration.TodoItem{}, false
	}
	for _, todo := range s.State.Todos {
		if todo.Space == repo {
			if item, ok := s.FindTodoItem(todo, value); ok {
				return todo, item, true
			}
		}
	}
	return collaboration.Todo{}, collaboration.TodoItem{}, false
}

func (s TodoScope) compositeProjection(o Object, r automation.TodoRequest) ([]CompositeItem, *CompositeItem, *automation.Error) {
	todo := s.State.Todos[o.ID]
	if r.Item != "" {
		item, ok := s.FindTodoItem(todo, r.Item)
		if !ok || o.Kind != "todo" {
			return nil, nil, TodoError("not_found", "此事项没有该引用条目")
		}
		p := s.compositeItem(o.Space, item, true)
		return nil, &p, nil
	}
	if o.Kind != "todo" || len(todo.Items) == 0 {
		return nil, nil, nil
	}
	result := make([]CompositeItem, 0, len(todo.Items))
	for _, item := range todo.Items {
		result = append(result, s.compositeItem(o.Space, item, false))
	}
	return result, nil, nil
}
