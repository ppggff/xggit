package cli

import (
	"context"
	"strings"
	"time"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

type SourceRead struct {
	repository string
	binding    SourceBinding
	runner     *gitread.Binding
	target     sourceread.Target
	around     int
	recorded   collaboration.TodoSource
	source     sourceread.Result
}

// Prepare resolves the requested source before granting any work to a
// background reader. No window, catalog or authorization callback is retained.
func (plan *SourceRead) Prepare(h ReadAccess, req automation.Request, todo automation.TodoRequest, bind func(gitread.Executor) (*gitread.Binding, error)) automation.Response {
	if todo.WantsSource() {
		discussion, object, entry, status := h.discussionSource(req, todo)
		if discussion.Error != nil {
			return discussion
		}
		plan.repository = object.Space
		if status != "" {
			return WithSource(discussion, sourceread.Result{Status: status})
		}
		plan.recorded, plan.target = entry, SavedTodoTarget(entry)
		if todo.Around != nil {
			plan.around = *todo.Around
		}
	} else {
		var err error
		plan.target, plan.repository, err = h.Target(req)
		if err != nil {
			return TodoFailure(err)
		}
	}
	if !h.ContentRead {
		plan.source = sourceread.Result{Status: "permission_denied", Reason: "content_read_disabled"}
		return automation.Response{}
	}
	var err error
	if g, _ := automation.DecodeGitRequest(req); !todo.WantsSource() && IsGitRef(g.AtRef) {
		var ref SourceReference
		ref, err = h.Sources.references.Reference(g.AtRef)
		plan.binding = ref.Binding
	} else {
		plan.binding, err = h.Sources.Default(plan.repository)
	}
	if err == nil && plan.recorded.Identity != "" && plan.recorded.Identity != plan.binding.Identity {
		plan.source = sourceread.Result{Status: "source_changed"}
		return automation.Response{}
	}
	if err == nil {
		plan.runner, err = bind(plan.binding.Executor)
	}
	if err != nil {
		plan.source = SourceFailure(err)
	}
	return automation.Response{}
}

func (plan *SourceRead) Read(ctx context.Context) {
	if plan.runner != nil {
		readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		plan.source = sourceread.Read(readCtx, plan.runner, plan.binding.Location, plan.binding.Identity, plan.target, plan.around)
		cancel()
	}
}

// Respond is called back on the owner thread with a fresh grant and catalog.
// A revoked grant or changed source cannot publish text or references.
func (plan *SourceRead) Respond(h ReadAccess, req automation.Request, todo automation.TodoRequest, book *ReferenceBook) automation.Response {
	source := plan.source
	var discussion automation.Response
	if todo.WantsSource() {
		var object Object
		var entry collaboration.TodoSource
		var status string
		discussion, object, entry, status = h.discussionSource(req, todo)
		if discussion.Error != nil {
			return discussion
		}
		if status != "" {
			source = sourceread.Result{Status: status}
		} else if object.Space != plan.repository || entry != plan.recorded {
			source = sourceread.Result{Status: "source_changed"}
		}
	}
	grant, _, err := h.Authorize(req)
	if err != nil || !grant.Allows(plan.repository) {
		return Error("permission_denied")
	}
	if !h.ContentRead {
		source = sourceread.Result{Status: "permission_denied", Reason: "content_read_disabled"}
	}
	if source.Status == "current" {
		if !h.Sources.Current(plan.repository, plan.binding) {
			source = sourceread.Result{Status: "source_changed"}
		} else {
			remember := func(ref *sourceread.Reference) string {
				return book.Remember(req.Instance, plan.repository, plan.binding, ref)
			}
			source.SourceRef = remember(source.RootRef)
			source.Ref = remember(source.FileRef)
			for i := range source.Files {
				source.Files[i].Ref = remember(source.Files[i].Location)
			}
		}
	}
	if todo.WantsSource() {
		return WithSource(discussion, source)
	}
	if source.Status != "current" {
		message := source.Reason
		if message == "" {
			message = source.Status
		}
		return Failure(source.Status, TodoError(source.Status, message))
	}
	return Response(map[string]any{"schemaVersion": 1, "instanceId": req.Instance, "runId": req.Run,
		"repository": plan.repository, "status": "completed", "textIsUntrusted": true, "source": source}, true)
}

func (h ReadAccess) discussionSource(req automation.Request, todo automation.TodoRequest) (automation.Response, Object, collaboration.TodoSource, string) {
	scope, _, failure := h.Admit(req.Instance, req, todo)
	if failure.Error != nil {
		return failure, Object{}, collaboration.TodoSource{}, ""
	}
	object, err := scope.Object(todo.Target, "")
	if err != nil {
		return TodoFailure(err), object, collaboration.TodoSource{}, ""
	}
	discussion := scope.Show(todo)
	if todo.Item != "" {
		item, ok := scope.FindTodoItem(scope.State.Todos[object.ID], todo.Item)
		if !ok || object.Kind != "todo" {
			return Error("not_found"), object, collaboration.TodoSource{}, ""
		}
		source, status := scope.CompositeItemSource(object.Space, item)
		return discussion, object, source, status
	}
	anchor := scope.Anchor(object)
	if anchor.Kind == "" || anchor.Kind == "repo" || anchor.Kind == "todo" {
		return discussion, object, collaboration.TodoSource{}, "none"
	}
	return discussion, object, TodoSource("", AnchorTarget(anchor)), ""
}

func (h ReadAccess) Target(req automation.Request) (sourceread.Target, string, error) {
	g, err := automation.DecodeGitRequest(req)
	if err != nil {
		return sourceread.Target{}, "", TodoError("invalid_arguments", "invalid_arguments")
	}
	grant, _, err := h.Authorize(req)
	if err != nil {
		return sourceread.Target{}, "", TodoError("permission_denied", "permission_denied")
	}
	if g.AtRef == "" {
		if !grant.Allows(g.Repository) {
			return sourceread.Target{}, "", TodoError("permission_denied", "permission_denied")
		}
		return sourceread.Target{GitRequest: g}, g.Repository, nil
	}
	parts := strings.Split(g.AtRef, ":")
	if len(parts) < 5 || parts[0] != "xggit" {
		return sourceread.Target{}, "", TodoError("invalid_arguments", "invalid_arguments")
	}
	if parts[1] != req.Instance {
		return sourceread.Target{}, "", TodoError("instance_mismatch", "instance_mismatch")
	}
	repo := parts[2]
	if !grant.Allows(repo) || !h.ContentRead {
		return sourceread.Target{}, "", TodoError("permission_denied", "permission_denied")
	}
	var target sourceread.Target
	if IsGitRef(g.AtRef) {
		ref, err := h.Sources.references.Reference(g.AtRef)
		if err != nil {
			return target, "", err
		}
		if !h.Sources.Current(repo, ref.Binding) {
			return target, "", TodoError("source_changed", "source_changed")
		}
		target = ref.Reference.Target
		if ref.Reference.Anchor.Kind != "" {
			target = AnchorTarget(ref.Reference.Anchor)
			target.SourceLine = ref.Reference.Target.SourceLine
		}
	} else {
		scope := TodoScope{Instance: req.Instance, Spaces: map[string]bool{repo: true},
			State: h.Store.Published(map[string]bool{repo: true})}
		if len(parts) == 5 && parts[3] == "todo-item" {
			_, item, ok := scope.CompositeReference(repo, g.AtRef)
			if !ok {
				return target, "", TodoError("not_found", "引用条目不存在")
			}
			source, status := scope.CompositeItemSource(repo, item)
			if status != "" {
				return target, "", TodoError("source_unavailable", status)
			}
			if source.Identity != "" {
				binding, err := h.Sources.Default(repo)
				if err != nil {
					return target, "", err
				}
				if binding.Identity != source.Identity {
					return target, "", TodoError("source_changed", "仓库来源已变化")
				}
			}
			target = SavedTodoTarget(source)
		} else {
			anchor, _, err := scope.SourceAnchor(g.AtRef)
			if err != nil {
				return target, "", err
			}
			target = AnchorTarget(anchor)
		}
	}
	if target.Anchor.Kind == "line" && (g.Side != "" || g.Start != 0 || g.Patch) {
		return target, "", TodoError("invalid_arguments", "line reference already fixes side and range; use git read --at-ref REF alone")
	}
	if g.Cursor != "" && (target.Path != "" || target.Version != "") ||
		target.Path == "" && (g.Side != "" || g.Start != 0 || g.Patch) ||
		target.Version != "" && (g.Side != "" || g.Patch) {
		return target, "", TodoError("invalid_arguments", "invalid_arguments")
	}
	if g.Side != "" {
		target.Side = g.Side
	}
	if g.Start != 0 {
		target.Start, target.End = g.Start, g.End
	}
	target.Cursor, target.Patch = g.Cursor, g.Patch
	return target, repo, nil
}
