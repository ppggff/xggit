package app

import (
	"fmt"
	"strings"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type cliCompositeItem struct {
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

func (s cliTodoScope) compositeItem(space string, item collaboration.TodoItem, selected bool) cliCompositeItem {
	ref := (cliObject{"todo-item", space, item.ID, item.PublicNumber}).ref(s.instance)
	p := cliCompositeItem{Number: item.PublicNumber, Ref: ref, Kind: item.Kind, Note: item.Note, SourceMark: item.SourceMark,
		ProposedBy: item.ProposedBy, AddedBy: item.AddedBy, LocationStatus: "recorded"}
	source, status := s.compositeItemSource(space, item)
	target := collaboration.DescribeTodoItem(s.state, space, item)
	if !target.Available {
		p.LocationStatus = "target_unavailable"
		return p
	}
	if item.Kind == "git" && !s.contentRead {
		p.LocationStatus = "permission_denied"
		return p
	}
	p.Title, p.TargetNumber = target.Title, target.Number
	if target.Number != 0 {
		p.TargetRef = (cliObject{item.Kind, space, item.Target, target.Number}).ref(s.instance)
		p.ReplyTarget = p.TargetRef
		if item.Kind == "comment" {
			p.ReplyParent = p.TargetRef
			p.ReplyTarget = s.threadObject(s.state.Comments[item.Target].Thread).ref(s.instance)
		}
	}
	if status == "" && s.contentRead {
		p.Source = safeCLISource(source.Anchor)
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
	if s.contentRead {
		p.HasExcerpt = item.Excerpt != ""
		if selected {
			p.Excerpt = item.Excerpt
		}
	}
	return p
}

func (s cliTodoScope) compositeItemSource(space string, item collaboration.TodoItem) (collaboration.TodoSource, string) {
	target := collaboration.DescribeTodoItem(s.state, space, item)
	switch {
	case !target.Available:
		return collaboration.TodoSource{}, "target_unavailable"
	case item.Kind == "git":
		return item.Source, ""
	case target.Anchor.Kind == "" || target.Anchor.Kind == "repo" || target.Anchor.Kind == "todo":
		return collaboration.TodoSource{}, "none"
	default:
		return todoSource("", cliAnchorTarget(target.Anchor)), ""
	}
}

func (s cliTodoScope) compositeReference(repo, ref string) (collaboration.Todo, collaboration.TodoItem, bool) {
	value, _ := strings.CutPrefix(ref, fmt.Sprintf("xggit:%s:%s:todo-item:", s.instance, repo))
	n := cliMarkNumber(value)
	if n == 0 || !s.spaces[repo] {
		return collaboration.Todo{}, collaboration.TodoItem{}, false
	}
	for _, todo := range s.state.Todos {
		if todo.Space == repo {
			if item, ok := s.findTodoItem(todo, value); ok {
				return todo, item, true
			}
		}
	}
	return collaboration.Todo{}, collaboration.TodoItem{}, false
}

func (s cliTodoScope) compositeProjection(o cliObject, r automation.TodoRequest) ([]cliCompositeItem, *cliCompositeItem, *automation.Error) {
	todo := s.state.Todos[o.id]
	if r.Item != "" {
		item, ok := s.findTodoItem(todo, r.Item)
		if !ok || o.kind != "todo" {
			return nil, nil, cliTodoError("not_found", "此事项没有该引用条目")
		}
		p := s.compositeItem(o.space, item, true)
		return nil, &p, nil
	}
	if o.kind != "todo" || len(todo.Items) == 0 {
		return nil, nil, nil
	}
	result := make([]cliCompositeItem, 0, len(todo.Items))
	for _, item := range todo.Items {
		result = append(result, s.compositeItem(o.space, item, false))
	}
	return result, nil, nil
}
