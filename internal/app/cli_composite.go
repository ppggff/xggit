package app

// Cross-feature coordination. Check source and author bindings before collaborating on a
// composite item.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/historyread"
	"xggit/internal/sourceread"
)

type cliCompositePlan struct {
	commandID string
	command   collaboration.Request
}

func (a *App) planCLIComposite(scope cli.TodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) (cliCompositePlan, *collaboration.Result, error) {
	command := collaboration.Request{Repository: r.Repository, RequestID: r.RequestKey, Title: r.Title, Body: r.Body, ExpectedRevision: r.Revision}
	id := "todo.create"
	var todo collaboration.Todo
	if method == "cli.todo.update" {
		object, err := scope.Object(r.Target, "todo")
		if err != nil {
			return cliCompositePlan{}, nil, err
		}
		todo = scope.State.Todos[object.ID]
		id, command.Repository, command.Target = "todo.update", object.Space, object.ID
	} else {
		command.TodoType = collaboration.TodoComposite
		if command.Repository == "" || strings.TrimSpace(r.Title) == "" || r.AtRef != "" || len(r.Mentions) != 0 {
			return cliCompositePlan{}, nil, cli.TodoError("invalid_arguments", "组合事项需要仓库及标题")
		}
	}
	raw, _ := json.Marshal(r)
	command.CLICompositeKey = collaboration.Hash(method + "\n" + string(raw))
	old, found, err := a.collaboration.store.CLICompositeReceipt(command.Repository, r.RequestKey, command.CLICompositeKey, actor)
	if err != nil {
		return cliCompositePlan{}, nil, cli.TodoError("request_key_conflict", err.Error())
	}
	if found {
		return cliCompositePlan{id, command}, &old, nil
	}
	if id == "todo.update" && todo.Revision != r.Revision {
		return cliCompositePlan{}, nil, cli.TodoError("revision_conflict", collaboration.ErrConflict.Error())
	}
	for _, input := range r.Items {
		edit := collaboration.TodoItemChange{Action: input.Action, Position: input.Position}
		if input.Note != nil {
			edit.Note = *input.Note
		}
		if input.Action == "add" {
			item, err := a.resolveCLIItem(scope, actor, command.Repository, input.Ref)
			if err != nil {
				return cliCompositePlan{}, nil, err
			}
			if input.Note != nil {
				item.Note = *input.Note
			}
			if input.Excerpt && (item.Kind != "git" || item.Source.Start == 0 && item.Source.Anchor.Line == 0) {
				return cliCompositePlan{}, nil, cli.TodoError("lines_unavailable", "请选择需要保存摘录的代码行")
			}
			edit.Item = item
		} else {
			item, ok := scope.FindTodoItem(todo, input.Ref)
			if !ok {
				return cliCompositePlan{}, nil, cli.TodoError("not_found", "此事项没有该引用条目")
			}
			edit.ID = item.ID
		}
		command.ItemChanges = append(command.ItemChanges, edit)
	}
	return cliCompositePlan{id, command}, nil, nil
}

func (a *App) resolveCLIItem(scope cli.TodoScope, actor collaboration.Actor, repo, ref string) (collaboration.TodoItem, error) {
	parts := strings.Split(ref, ":")
	if len(parts) > 1 {
		if len(parts) < 5 || parts[0] != "xggit" {
			return collaboration.TodoItem{}, cli.TodoError("invalid_arguments", "无效引用")
		}
		if parts[1] != scope.Instance {
			return collaboration.TodoItem{}, cli.TodoError("instance_mismatch", "引用属于另一个实例")
		}
		if !scope.Spaces[parts[2]] {
			return collaboration.TodoItem{}, cli.TodoError("permission_denied", "引用不在授权仓库范围内")
		}
		if parts[2] != repo {
			return collaboration.TodoItem{}, cli.TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
	}
	if cli.IsGitRef(ref) || len(parts) == 6 && parts[3] == "source" {
		if !scope.ContentRead {
			return collaboration.TodoItem{}, cli.TodoError("permission_denied", "需开启正文权限")
		}
		if cli.IsGitRef(ref) {
			return a.compositeGitReference(repo, ref)
		}
		anchor, _, err := scope.SourceAnchor(ref)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		binding, err := a.cliSourceBinding(repo)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		return collaboration.TodoItem{Kind: "git", Source: cli.TodoSource(binding.Identity, cli.AnchorTarget(anchor))}, nil
	}
	kind := ""
	if len(parts) == 5 && parts[3] == "comment" {
		kind = "comment"
	}
	if object, err := scope.Object(ref, kind); err == nil {
		if object.Space != repo {
			return collaboration.TodoItem{}, cli.TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: object.Kind, Target: object.ID}, nil
	} else if len(parts) == 5 || cli.MarkNumber(ref) == 0 {
		return collaboration.TodoItem{}, err
	}
	if object, err := scope.Object(ref, "comment"); err == nil {
		if object.Space != repo {
			return collaboration.TodoItem{}, cli.TodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: "comment", Target: object.ID}, nil
	}
	if s := a.current(); s != nil && a.collaborationSpace(s) == repo {
		for _, group := range a.activeCLIMarks(s, s.current()) {
			if cli.SameActor(group.Actor, actor) {
				for _, mark := range group.Items {
					if mark.Number == cli.MarkNumber(ref) {
						return a.compositeMarkItem(s, s.current(), group, mark, scope.ContentRead)
					}
				}
			}
		}
	}
	return collaboration.TodoItem{}, cli.TodoError("not_found", "找不到该事项、已发布评论或当前作者的标记")
}

func (a *App) compositeGitReference(repo, ref string) (collaboration.TodoItem, error) {
	source, err := a.cliGitReference(ref)
	if err != nil {
		return collaboration.TodoItem{}, err
	}
	if source.Repository != repo || !a.cliSourceBindingCurrent(repo, source.Binding) {
		return collaboration.TodoItem{}, cli.TodoError("source_changed", "引用的仓库来源已变化")
	}
	t := source.Reference.Target
	if source.Reference.Anchor.Kind != "" && t.Anchor.Kind == "" {
		t = cli.AnchorTarget(source.Reference.Anchor)
	}
	return collaboration.TodoItem{Kind: "git", Source: cli.TodoSource(source.Binding.Identity, t)}, nil
}

func (a *App) compositeMarkItem(s *session, p *page, group cli.MarkGroup, mark cli.MarkItem, canRead bool) (collaboration.TodoItem, error) {
	var item collaboration.TodoItem
	var err error
	switch {
	case mark.Target.Kind == "todo-panel":
		target := p.todoListValue().Selected
		item = collaboration.TodoItem{Kind: "todo", Target: target}
		if id, ok := strings.CutPrefix(target, "thread:"); ok {
			item.Kind, item.Target = "thread", id
		}
	case !canRead:
		return item, cli.TodoError("permission_denied", "需开启正文权限")
	case cli.IsGitRef(mark.Target.Ref):
		item, err = a.compositeGitReference(group.Repository, mark.Target.Ref)
	case mark.Target.Kind == "file-body" && p.hasSource():
		binding, e := a.cliSourceBinding(group.Repository)
		if e != nil {
			return item, e
		}
		source := collaboration.TodoSource{Identity: binding.Identity, Path: p.sourcePath}
		if historyread.FixedRevision(p.sourceRev) {
			source.Version, source.FixedVersion = "head", p.sourceRev
		} else if p.sourceRev == "INDEX" || p.sourceRev == "WORKTREE" {
			source.Version, source.Worktree = strings.ToLower(p.sourceRev), p.repo.Location()
			source.SourceDigest, _ = p.bodyDocumentValue().ReadingDigests()
			if source.SourceDigest == "" {
				return item, cli.TodoError("source_changed", "当前文件版本无法确认")
			}
		} else {
			return item, cli.TodoError("target_unavailable", "当前文件版本不可保存")
		}
		item = collaboration.TodoItem{Kind: "git", Source: source}
	case mark.Target.Kind == "file-body" && historyread.FixedRevision(p.Comparison.Old) && historyread.FixedRevision(p.Comparison.New):
		binding, e := a.cliSourceBinding(group.Repository)
		if e != nil {
			return item, e
		}
		item = collaboration.TodoItem{Kind: "git", Source: collaboration.TodoSource{
			Identity: binding.Identity, Old: p.Comparison.Old, New: p.Comparison.New, Path: p.currentPath}}
	default:
		return item, cli.TodoError("target_unavailable", "请先标记可核实的工作区行段")
	}
	item.Note, item.SourceMark, item.ProposedBy = mark.Label, mark.Number, group.Actor
	return item, err
}

// Git/excerpt I/O runs off the event thread. A second admission prevents a
// delayed read from saving a replaced mark, binding, or revoked authorization.
func (a *App) queryCLICompositeExcerpt(ctx context.Context, req automation.Request, r automation.TodoRequest) automation.Response {
	type excerptRead struct {
		index  int
		plan   cliSourcePlan
		result string
	}
	var initial cliCompositePlan
	var reads []excerptRead
	prepare := func() (cli.TodoScope, collaboration.Actor, cliCompositePlan, *collaboration.Result, automation.Response) {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return cli.TodoScope{}, collaboration.Actor{}, cliCompositePlan{}, nil, failure
		}
		scope, grant, failure := a.cliTodoAccess(req.Instance, req, r)
		if failure.Error != nil {
			return scope, collaboration.Actor{}, cliCompositePlan{}, nil, failure
		}
		author := scope.Author
		actor := collaboration.Actor{ID: author.ID, Name: author.DisplayName, Kind: "agent", ClientID: grant.ID, PublicNumber: author.Number}
		plan, existing, err := a.planCLIComposite(scope, actor, req.Method, r)
		if err != nil {
			return scope, actor, plan, nil, cli.TodoFailure(err)
		}
		return scope, actor, plan, existing, automation.Response{}
	}
	prepared := a.automationOnUI(ctx, func() automation.Response {
		scope, _, plan, previous, failure := prepare()
		if failure.Error != nil {
			return failure
		}
		if previous != nil {
			return a.cliTodoReceipt(scope, plan.command, r.RequestKey, *previous)
		}
		initial = plan
		for i, input := range r.Items {
			if !input.Excerpt {
				continue
			}
			source := plan.command.ItemChanges[i].Item.Source
			probe := cliSourcePlan{repository: plan.command.Repository, target: cli.SavedTodoTarget(source)}
			var err error
			probe.binding, err = a.cliSourceBinding(probe.repository)
			if err != nil {
				return cli.TodoFailure(err)
			}
			if probe.binding.Identity != source.Identity {
				return cli.Error("source_changed")
			}
			probe.runner, err = a.newExecutionBinding(probe.binding.Executor)
			if err != nil {
				return cli.TodoFailure(err)
			}
			reads = append(reads, excerptRead{index: i, plan: probe})
		}
		return automation.Response{}
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for i := range reads {
		read := &reads[i]
		p := read.plan
		result := sourceread.Read(readCtx, p.runner, p.binding.Location, p.binding.Identity, p.target, 0)
		if result.Status != "current" {
			return cli.Error(result.Status)
		}
		if result.Truncated || len(result.Lines) == 0 || len(result.Lines) > collaboration.MaxTodoExcerptLines {
			return cli.Error("excerpt_too_large")
		}
		lines := make([]string, len(result.Lines))
		for i, line := range result.Lines {
			lines[i] = line.Text
		}
		read.result = strings.Join(lines, "\n")
		if len(read.result) > collaboration.MaxTodoItemExcerpt {
			return cli.Error("excerpt_too_large")
		}
	}
	return a.automationOnUI(ctx, func() automation.Response {
		scope, actor, plan, previous, failure := prepare()
		if failure.Error != nil {
			return failure
		}
		if previous != nil {
			return a.cliTodoReceipt(scope, plan.command, r.RequestKey, *previous)
		}
		if !scope.ContentRead || !slices.Equal(plan.command.ItemChanges, initial.command.ItemChanges) {
			return cli.Error("source_changed")
		}
		for _, read := range reads {
			if !a.cliSourceBindingCurrent(read.plan.repository, read.plan.binding) {
				return cli.Error("source_changed")
			}
			plan.command.ItemChanges[read.index].Item.Excerpt = read.result
		}
		return a.submitCLITodo(scope, actor, plan.commandID, plan.command, r.RequestKey)
	})
}

func (a *App) resolveNativeMarkSave(s *session, p *page, command string, r collaboration.Request) (collaboration.TodoItem, error) {
	if command != "todo.update" || r.ViewToken == "" || r.ViewToken != a.cliViewToken(s, p) ||
		len(r.ItemChanges) != 0 || r.DraftID != "" {
		return collaboration.TodoItem{}, &feature.Rejection{Code: "view_changed", Message: "原标记现场已变化"}
	}
	for _, group := range a.activeCLIMarks(s, p) {
		for _, mark := range group.Items {
			if mark.Number == r.MarkNumber {
				return a.compositeMarkItem(s, p, group, mark, true)
			}
		}
	}
	return collaboration.TodoItem{}, &feature.Rejection{Code: "target_changed", Message: "标记已清除或失效"}
}
