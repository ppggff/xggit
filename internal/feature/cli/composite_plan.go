package cli

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/historyread"
)

type compositePlan struct {
	commandID string
	command   collaboration.Request
}

func (h Todos) planComposite(scope TodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) (compositePlan, *collaboration.Result, error) {
	command := collaboration.Request{Repository: r.Repository, RequestID: r.RequestKey, Title: r.Title, Body: r.Body, ExpectedRevision: r.Revision}
	id := "todo.create"
	var todo collaboration.Todo
	if method == "cli.todo.update" {
		object, err := scope.Object(r.Target, "todo")
		if err != nil {
			return compositePlan{}, nil, err
		}
		todo = scope.State.Todos[object.ID]
		id, command.Repository, command.Target = "todo.update", object.Space, object.ID
	} else {
		command.TodoType = collaboration.TodoComposite
		if command.Repository == "" || strings.TrimSpace(r.Title) == "" || r.AtRef != "" || len(r.Mentions) != 0 {
			return compositePlan{}, nil, TodoError("invalid_arguments", "组合事项需要仓库及标题")
		}
	}
	raw, _ := json.Marshal(r)
	command.CLICompositeKey = collaboration.Hash(method + "\n" + string(raw))
	old, found, err := h.Store.CLICompositeReceipt(command.Repository, r.RequestKey, command.CLICompositeKey, actor)
	if err != nil {
		return compositePlan{}, nil, TodoError("request_key_conflict", err.Error())
	}
	if found {
		return compositePlan{id, command}, &old, nil
	}
	if id == "todo.update" && todo.Revision != r.Revision {
		return compositePlan{}, nil, TodoError("revision_conflict", collaboration.ErrConflict.Error())
	}
	for _, input := range r.Items {
		edit := collaboration.TodoItemChange{Action: input.Action, Position: input.Position}
		if input.Note != nil {
			edit.Note = *input.Note
		}
		if input.Action == "add" {
			item, err := h.resolveItem(scope, actor, command.Repository, input.Ref)
			if err != nil {
				return compositePlan{}, nil, err
			}
			if input.Note != nil {
				item.Note = *input.Note
			}
			if input.Excerpt && (item.Kind != "git" || item.Source.Start == 0 && item.Source.Anchor.Line == 0) {
				return compositePlan{}, nil, TodoError("lines_unavailable", "请选择需要保存摘录的代码行")
			}
			edit.Item = item
		} else {
			item, ok := scope.FindTodoItem(todo, input.Ref)
			if !ok {
				return compositePlan{}, nil, TodoError("not_found", "此事项没有该引用条目")
			}
			edit.ID = item.ID
		}
		command.ItemChanges = append(command.ItemChanges, edit)
	}
	return compositePlan{id, command}, nil, nil
}

func (h Todos) resolveItem(scope TodoScope, actor collaboration.Actor, repo, ref string) (collaboration.TodoItem, error) {
	parts := strings.Split(ref, ":")
	if len(parts) > 1 {
		if len(parts) < 5 || parts[0] != "xggit" {
			return collaboration.TodoItem{}, TodoError("invalid_arguments", "无效引用")
		}
		if parts[1] != scope.Instance {
			return collaboration.TodoItem{}, TodoError("instance_mismatch", "引用属于另一个实例")
		}
		if !scope.Spaces[parts[2]] {
			return collaboration.TodoItem{}, TodoError("permission_denied", "引用不在授权仓库范围内")
		}
		if parts[2] != repo {
			return collaboration.TodoItem{}, TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
	}
	if IsGitRef(ref) || len(parts) == 6 && parts[3] == "source" {
		if !scope.ContentRead {
			return collaboration.TodoItem{}, TodoError("permission_denied", "需开启正文权限")
		}
		if IsGitRef(ref) {
			return h.Sources.gitItem(repo, ref)
		}
		anchor, _, err := scope.SourceAnchor(ref)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		binding, err := h.Sources.Default(repo)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		return collaboration.TodoItem{Kind: "git", Source: TodoSource(binding.Identity, AnchorTarget(anchor))}, nil
	}
	kind := ""
	if len(parts) == 5 && parts[3] == "comment" {
		kind = "comment"
	}
	if object, err := scope.Object(ref, kind); err == nil {
		if object.Space != repo {
			return collaboration.TodoItem{}, TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: object.Kind, Target: object.ID}, nil
	} else if len(parts) == 5 || MarkNumber(ref) == 0 {
		return collaboration.TodoItem{}, err
	}
	if object, err := scope.Object(ref, "comment"); err == nil {
		if object.Space != repo {
			return collaboration.TodoItem{}, TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: "comment", Target: object.ID}, nil
	}
	page := h.Marks(repo)
	for _, group := range page.Groups {
		if SameActor(group.Actor, actor) {
			for _, mark := range group.Items {
				if mark.Number == MarkNumber(ref) {
					return page.item(h.Sources, group, mark, scope.ContentRead)
				}
			}
		}
	}
	return collaboration.TodoItem{}, TodoError("not_found", "找不到该事项、已发布评论或当前作者的标记")
}

func (s Sources) gitItem(repo, ref string) (collaboration.TodoItem, error) {
	source, err := s.references.Reference(ref)
	if err != nil {
		return collaboration.TodoItem{}, err
	}
	if source.Repository != repo || !s.Current(repo, source.Binding) {
		return collaboration.TodoItem{}, TodoError("source_changed", "引用的仓库来源已变化")
	}
	t := source.Reference.Target
	if source.Reference.Anchor.Kind != "" && t.Anchor.Kind == "" {
		t = AnchorTarget(source.Reference.Anchor)
	}
	return collaboration.TodoItem{Kind: "git", Source: TodoSource(source.Binding.Identity, t)}, nil
}

// MarkPage borrows the visible page for one mark lookup. Defer expensive
// document fingerprints and list reads until the mark actually needs them.
type MarkPage struct {
	Groups                                []MarkGroup
	Selected                              func() string
	HasSource                             bool
	Path, Revision, Old, New, CurrentPath string
	Worktree                              func() (location, digest string)
}

func (p MarkPage) item(s Sources, group MarkGroup, mark MarkItem, canRead bool) (collaboration.TodoItem, error) {
	var item collaboration.TodoItem
	var err error
	switch {
	case mark.Target.Kind == "todo-panel":
		target := p.Selected()
		item = collaboration.TodoItem{Kind: "todo", Target: target}
		if id, ok := strings.CutPrefix(target, "thread:"); ok {
			item.Kind, item.Target = "thread", id
		}
	case !canRead:
		return item, TodoError("permission_denied", "需开启正文权限")
	case IsGitRef(mark.Target.Ref):
		item, err = s.gitItem(group.Repository, mark.Target.Ref)
	case mark.Target.Kind == "file-body" && p.HasSource:
		binding, e := s.Default(group.Repository)
		if e != nil {
			return item, e
		}
		source := collaboration.TodoSource{Identity: binding.Identity, Path: p.Path}
		if historyread.FixedRevision(p.Revision) {
			source.Version, source.FixedVersion = "head", p.Revision
		} else if p.Revision == "INDEX" || p.Revision == "WORKTREE" {
			source.Version = strings.ToLower(p.Revision)
			source.Worktree, source.SourceDigest = p.Worktree()
			if source.SourceDigest == "" {
				return item, TodoError("source_changed", "当前文件版本无法确认")
			}
		} else {
			return item, TodoError("target_unavailable", "当前文件版本不可保存")
		}
		item = collaboration.TodoItem{Kind: "git", Source: source}
	case mark.Target.Kind == "file-body" && historyread.FixedRevision(p.Old) && historyread.FixedRevision(p.New):
		binding, e := s.Default(group.Repository)
		if e != nil {
			return item, e
		}
		item = collaboration.TodoItem{Kind: "git", Source: collaboration.TodoSource{
			Identity: binding.Identity, Old: p.Old, New: p.New, Path: p.CurrentPath}}
	default:
		return item, TodoError("target_unavailable", "请先标记可核实的工作区行段")
	}
	item.Note, item.SourceMark, item.ProposedBy = mark.Label, mark.Number, group.Actor
	return item, err
}

func (s Sources) NativeMark(command string, r collaboration.Request, view func() string, visible func() MarkPage) (collaboration.TodoItem, error) {
	if command != "todo.update" || r.ViewToken == "" || r.ViewToken != view() ||
		len(r.ItemChanges) != 0 || r.DraftID != "" {
		return collaboration.TodoItem{}, &feature.Rejection{Code: "view_changed", Message: "原标记现场已变化"}
	}
	page := visible()
	for _, group := range page.Groups {
		for _, mark := range group.Items {
			if mark.Number == r.MarkNumber {
				return page.item(s, group, mark, true)
			}
		}
	}
	return collaboration.TodoItem{}, &feature.Rejection{Code: "target_changed", Message: "标记已清除或失效"}
}
