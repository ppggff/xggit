package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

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

func (a *App) planCLIComposite(scope cliTodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) (cliCompositePlan, *collaboration.Result, error) {
	command := collaboration.Request{Repository: r.Repository, RequestID: r.RequestKey, Title: r.Title, Body: r.Body, ExpectedRevision: r.Revision}
	id := "todo.create"
	var todo collaboration.Todo
	if method == "cli.todo.update" {
		object, err := scope.object(r.Target, "todo")
		if err != nil {
			return cliCompositePlan{}, nil, err
		}
		todo = scope.state.Todos[object.id]
		id, command.Repository, command.Target = "todo.update", object.space, object.id
	} else {
		command.TodoType = collaboration.TodoComposite
		if command.Repository == "" || strings.TrimSpace(r.Title) == "" || r.AtRef != "" || len(r.Mentions) != 0 {
			return cliCompositePlan{}, nil, cliTodoError("invalid_arguments", "组合事项需要仓库及标题")
		}
	}
	raw, _ := json.Marshal(r)
	command.CLICompositeKey = collaboration.Hash(method + "\n" + string(raw))
	old, found, err := a.collaboration.store.CLICompositeReceipt(command.Repository, r.RequestKey, command.CLICompositeKey, actor)
	if err != nil {
		return cliCompositePlan{}, nil, cliTodoError("request_key_conflict", err.Error())
	}
	if found {
		return cliCompositePlan{id, command}, &old, nil
	}
	if id == "todo.update" && todo.Revision != r.Revision {
		return cliCompositePlan{}, nil, cliTodoError("revision_conflict", collaboration.ErrConflict.Error())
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
				return cliCompositePlan{}, nil, cliTodoError("lines_unavailable", "请选择需要保存摘录的代码行")
			}
			edit.Item = item
		} else {
			item, ok := scope.findTodoItem(todo, input.Ref)
			if !ok {
				return cliCompositePlan{}, nil, cliTodoError("not_found", "此事项没有该引用条目")
			}
			edit.ID = item.ID
		}
		command.ItemChanges = append(command.ItemChanges, edit)
	}
	return cliCompositePlan{id, command}, nil, nil
}

func (s cliTodoScope) findTodoItem(todo collaboration.Todo, ref string) (collaboration.TodoItem, bool) {
	if s.state.Todos[todo.ID].Space != todo.Space || todo.ID == "" {
		return collaboration.TodoItem{}, false
	}
	value := ref
	if strings.Contains(ref, ":") {
		var ok bool
		value, ok = strings.CutPrefix(ref, "xggit:"+s.instance+":"+todo.Space+":todo-item:")
		if !ok {
			return collaboration.TodoItem{}, false
		}
	}
	n := cliMarkNumber(value)
	for _, item := range todo.Items {
		if n != 0 && item.PublicNumber == n {
			return item, true
		}
	}
	return collaboration.TodoItem{}, false
}

func (a *App) resolveCLIItem(scope cliTodoScope, actor collaboration.Actor, repo, ref string) (collaboration.TodoItem, error) {
	parts := strings.Split(ref, ":")
	if len(parts) > 1 {
		if len(parts) < 5 || parts[0] != "xggit" {
			return collaboration.TodoItem{}, cliTodoError("invalid_arguments", "无效引用")
		}
		if parts[1] != scope.instance {
			return collaboration.TodoItem{}, cliTodoError("instance_mismatch", "引用属于另一个实例")
		}
		if !scope.spaces[parts[2]] {
			return collaboration.TodoItem{}, cliTodoError("permission_denied", "引用不在授权仓库范围内")
		}
		if parts[2] != repo {
			return collaboration.TodoItem{}, cliTodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
	}
	if isCLIGitRef(ref) || len(parts) == 6 && parts[3] == "source" {
		if !scope.contentRead {
			return collaboration.TodoItem{}, cliTodoError("permission_denied", "需开启正文权限")
		}
		if isCLIGitRef(ref) {
			return a.compositeGitReference(repo, ref)
		}
		anchor, _, err := scope.sourceAnchor(ref)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		binding, err := a.cliSourceBinding(repo)
		if err != nil {
			return collaboration.TodoItem{}, err
		}
		return collaboration.TodoItem{Kind: "git", Source: todoSource(binding.identity, cliAnchorTarget(anchor))}, nil
	}
	kind := ""
	if len(parts) == 5 && parts[3] == "comment" {
		kind = "comment"
	}
	if object, err := scope.object(ref, kind); err == nil {
		if object.space != repo {
			return collaboration.TodoItem{}, cliTodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: object.kind, Target: object.id}, nil
	} else if len(parts) == 5 || cliMarkNumber(ref) == 0 {
		return collaboration.TodoItem{}, err
	}
	if object, err := scope.object(ref, "comment"); err == nil {
		if object.space != repo {
			return collaboration.TodoItem{}, cliTodoError("different_repository", "引用须与组合事项位于同一仓库")
		}
		return collaboration.TodoItem{Kind: "comment", Target: object.id}, nil
	}
	if s := a.current(); s != nil && a.collaborationSpace(s) == repo {
		for _, group := range a.activeCLIMarks(s, s.current()) {
			if sameCLIActor(group.Actor, actor) {
				for _, mark := range group.Items {
					if mark.Number == cliMarkNumber(ref) {
						return a.compositeMarkItem(s, s.current(), group, mark, scope.contentRead)
					}
				}
			}
		}
	}
	return collaboration.TodoItem{}, cliTodoError("not_found", "找不到该事项、已发布评论或当前作者的标记")
}

func (a *App) compositeGitReference(repo, ref string) (collaboration.TodoItem, error) {
	source, err := a.cliGitReference(ref)
	if err != nil {
		return collaboration.TodoItem{}, err
	}
	if source.repository != repo || !a.cliSourceBindingCurrent(repo, source.binding) {
		return collaboration.TodoItem{}, cliTodoError("source_changed", "引用的仓库来源已变化")
	}
	t := source.reference.Target
	if source.reference.Anchor.Kind != "" && t.Anchor.Kind == "" {
		t = cliAnchorTarget(source.reference.Anchor)
	}
	return collaboration.TodoItem{Kind: "git", Source: todoSource(source.binding.identity, t)}, nil
}

func (a *App) compositeMarkItem(s *session, p *page, group cliMarkGroup, mark cliMarkItem, canRead bool) (collaboration.TodoItem, error) {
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
		return item, cliTodoError("permission_denied", "需开启正文权限")
	case isCLIGitRef(mark.Target.Ref):
		item, err = a.compositeGitReference(group.Repository, mark.Target.Ref)
	case mark.Target.Kind == "file-body" && p.hasSource():
		binding, e := a.cliSourceBinding(group.Repository)
		if e != nil {
			return item, e
		}
		source := collaboration.TodoSource{Identity: binding.identity, Path: p.sourcePath}
		if historyread.FixedRevision(p.sourceRev) {
			source.Version, source.FixedVersion = "head", p.sourceRev
		} else if p.sourceRev == "INDEX" || p.sourceRev == "WORKTREE" {
			source.Version, source.Worktree = strings.ToLower(p.sourceRev), p.repo.Location()
			source.SourceDigest, _ = p.bodyDocumentValue().ReadingDigests()
			if source.SourceDigest == "" {
				return item, cliTodoError("source_changed", "当前文件版本无法确认")
			}
		} else {
			return item, cliTodoError("target_unavailable", "当前文件版本不可保存")
		}
		item = collaboration.TodoItem{Kind: "git", Source: source}
	case mark.Target.Kind == "file-body" && historyread.FixedRevision(p.Comparison.Old) && historyread.FixedRevision(p.Comparison.New):
		binding, e := a.cliSourceBinding(group.Repository)
		if e != nil {
			return item, e
		}
		item = collaboration.TodoItem{Kind: "git", Source: collaboration.TodoSource{
			Identity: binding.identity, Old: p.Comparison.Old, New: p.Comparison.New, Path: p.currentPath}}
	default:
		return item, cliTodoError("target_unavailable", "请先标记可核实的工作区行段")
	}
	item.Note, item.SourceMark, item.ProposedBy = mark.Label, mark.Number, group.Actor
	return item, err
}

func todoSource(identity string, t sourceread.Target) collaboration.TodoSource {
	anchor := t.Anchor
	anchor.Patch, anchor.Snapshot, anchor.Todo = "", "", ""
	q := collaboration.TodoSource{Anchor: anchor, Identity: identity, Commit: t.Commit, Old: t.Old, New: t.New,
		Path: t.Path, Side: t.Side, Scope: t.Scope, Version: t.Version, Worktree: t.Worktree,
		Expected: t.Expected, FixedVersion: t.FixedVersion, SourceDigest: t.SourceDigest, PinLine: t.PinLine,
		Parent: t.Parent, Start: t.Start, End: t.End}
	if t.WorktreeHead != nil {
		q.HasWorktreeHead, q.WorktreeHead = true, *t.WorktreeHead
	}
	return q
}

func savedTodoTarget(q collaboration.TodoSource) sourceread.Target {
	t := sourceread.Target{GitRequest: automation.GitRequest{Commit: q.Commit, Old: q.Old, New: q.New, Path: q.Path,
		Side: q.Side, Scope: q.Scope, Version: q.Version, Worktree: q.Worktree, Parent: q.Parent, Start: q.Start, End: q.End},
		Anchor: q.Anchor, Expected: q.Expected, FixedVersion: q.FixedVersion, SourceDigest: q.SourceDigest, PinLine: q.PinLine}
	if q.HasWorktreeHead {
		t.WorktreeHead = &q.WorktreeHead
	}
	return t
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
	prepare := func() (cliTodoScope, collaboration.Actor, cliCompositePlan, *collaboration.Result, automation.Response) {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return cliTodoScope{}, collaboration.Actor{}, cliCompositePlan{}, nil, failure
		}
		scope, grant, failure := a.cliTodoAccess(req.Instance, req, r)
		if failure.Error != nil {
			return scope, collaboration.Actor{}, cliCompositePlan{}, nil, failure
		}
		author := scope.author
		actor := collaboration.Actor{ID: author.ID, Name: author.DisplayName, Kind: "agent", ClientID: grant.ID, PublicNumber: author.Number}
		plan, existing, err := a.planCLIComposite(scope, actor, req.Method, r)
		if err != nil {
			return scope, actor, plan, nil, cliTodoFailure(err)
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
			probe := cliSourcePlan{repository: plan.command.Repository, target: savedTodoTarget(source)}
			var err error
			probe.binding, err = a.cliSourceBinding(probe.repository)
			if err != nil {
				return cliTodoFailure(err)
			}
			if probe.binding.identity != source.Identity {
				return automationError("source_changed")
			}
			probe.runner, err = a.newExecutionBinding(probe.binding.executor)
			if err != nil {
				return cliTodoFailure(err)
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
		result := sourceread.Read(readCtx, p.runner, p.binding.location, p.binding.identity, p.target, 0)
		if result.Status != "current" {
			return automationError(result.Status)
		}
		if result.Truncated || len(result.Lines) == 0 || len(result.Lines) > collaboration.MaxTodoExcerptLines {
			return automationError("excerpt_too_large")
		}
		lines := make([]string, len(result.Lines))
		for i, line := range result.Lines {
			lines[i] = line.Text
		}
		read.result = strings.Join(lines, "\n")
		if len(read.result) > collaboration.MaxTodoItemExcerpt {
			return automationError("excerpt_too_large")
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
		if !scope.contentRead || !slices.Equal(plan.command.ItemChanges, initial.command.ItemChanges) {
			return automationError("source_changed")
		}
		for _, read := range reads {
			if !a.cliSourceBindingCurrent(read.plan.repository, read.plan.binding) {
				return automationError("source_changed")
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
