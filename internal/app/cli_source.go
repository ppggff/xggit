package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
	"xggit/internal/sourceread"
)

type cliSourceBinding struct {
	ref                     repocatalog.Reference
	key, location, identity string
	executor                gitread.Executor
}

type cliSourceReference struct {
	repository        string
	binding           cliSourceBinding
	reference         sourceread.Reference
	selectionDocument string
	selectionPose     int
	selectionTarget   cliUIViewTarget
}

type cliSourcePlan struct {
	repository string
	binding    cliSourceBinding
	runner     *gitread.Binding
	target     sourceread.Target
	around     int
}

func (a *App) cliSourceBinding(repository string) (cliSourceBinding, error) {
	return a.cliBindingForSource(repository, repository)
}
func (a *App) cliBindingForSource(repository, keyID string) (cliSourceBinding, error) {
	if a.catalog.Store() == nil {
		return cliSourceBinding{}, cliTodoError("repository_unavailable", "repository_unavailable")
	}
	c := a.catalog.Store().Snapshot()
	ref, entry, source, err := c.Lookup(keyID)
	if err != nil || entry.ID != repository || entry.Archived {
		return cliSourceBinding{}, cliTodoError("repository_unavailable", "repository_unavailable")
	}
	executor, err := sourceaccess.Executor(c, ref, a.gitExecutor())
	key := sourceaccess.Key(c, ref)
	if err != nil || key == "" || source.CanonicalIdentity == "" {
		return cliSourceBinding{}, cliTodoError("capability_unavailable", "capability_unavailable")
	}
	return cliSourceBinding{ref: ref, key: key, location: sourceaccess.Location(c, source), identity: source.CanonicalIdentity, executor: executor}, nil
}

func (a *App) cliBindingAt(repo, source, location string) (cliSourceBinding, error) {
	current, err := a.cliBindingForSource(repo, source)
	if err != nil || location == current.location {
		return current, err
	}
	c := a.catalog.Store().Snapshot()
	if !slices.Contains(c.Entries[repo].Sources[source].WorktreeLocations, location) {
		return cliSourceBinding{}, cliTodoError("worktree_unavailable", "unregistered worktree")
	}
	current.location = location
	return current, nil
}
func (a *App) cliSourceBindingCurrent(repo string, before cliSourceBinding) bool {
	current, err := a.cliBindingAt(repo, before.ref.SourceID, before.location)
	return err == nil && current == before
}

func isCLIGitRef(ref string) bool {
	parts := strings.Split(ref, ":")
	return len(parts) == 5 && parts[0] == "xggit" && parts[3] == "git"
}

func (a *App) cliGitReference(ref string) (cliSourceReference, error) {
	if value, ok := a.automation.sourceRefs[ref]; ok {
		return value, nil
	}
	return cliSourceReference{}, cliTodoError("source_ref_expired", "source_ref_expired")
}

func (a *App) rememberCLISource(instance string, plan cliSourcePlan, source *sourceread.Reference) string {
	if source == nil {
		return ""
	}
	if a.automation.sourceRefs == nil {
		a.automation.sourceRefs = map[string]cliSourceReference{}
	}
	ref := "xggit:" + instance + ":" + plan.repository + ":git:" + collaboration.ID()
	const maxSourceRefs = 1024
	if len(a.automation.sourceOrder) == maxSourceRefs {
		delete(a.automation.sourceRefs, a.automation.sourceOrder[0])
		a.automation.sourceOrder = a.automation.sourceOrder[1:]
	}
	a.automation.sourceOrder = append(a.automation.sourceOrder, ref)
	a.automation.sourceRefs[ref] = cliSourceReference{repository: plan.repository, binding: plan.binding, reference: *source}
	return ref
}

func (a *App) cliSourceIdentity(req automation.Request) automation.Response {
	instance, err := a.cliInstance()
	if err != nil {
		return automationError("instance_unavailable")
	}
	if req.Protocol != automation.CLIProtocol || req.Instance != instance || req.Run != a.commandRun() {
		return automationError("connection_changed")
	}
	return automation.Response{}
}

// Preparation and disclosure are owner-thread queries; Git I/O owns only the
// admitted immutable binding. A disabled connection cancels the HTTP request.
func (a *App) queryCLISource(ctx context.Context, req automation.Request, todo automation.TodoRequest) automation.Response {
	var plan cliSourcePlan
	var source sourceread.Result
	var recorded collaboration.TodoSource
	prepared := a.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		if todo.WantsSource() {
			discussion, object, entry, status := a.cliSourceDiscussion(req, todo)
			if discussion.Error != nil {
				return discussion
			}
			plan.repository = object.space
			if status != "" {
				return withCLISource(discussion, sourceread.Result{Status: status})
			}
			recorded, plan.target = entry, savedTodoTarget(entry)
			if todo.Around != nil {
				plan.around = *todo.Around
			}
		} else {
			var err error
			plan.target, plan.repository, err = a.cliSourceTarget(req)
			if err != nil {
				return cliTodoFailure(err)
			}
		}
		if !a.prefs.AutomationContentRead {
			source = sourceread.Result{Status: "permission_denied", Reason: "content_read_disabled"}
			return automation.Response{}
		}
		var err error
		if g, _ := automation.DecodeGitRequest(req); !todo.WantsSource() && isCLIGitRef(g.AtRef) {
			var ref cliSourceReference
			ref, err = a.cliGitReference(g.AtRef)
			plan.binding = ref.binding
		} else {
			plan.binding, err = a.cliSourceBinding(plan.repository)
		}
		if err == nil && recorded.Identity != "" && recorded.Identity != plan.binding.identity {
			source = sourceread.Result{Status: "source_changed"}
			return automation.Response{}
		}
		if err == nil {
			plan.runner, err = a.newExecutionBinding(plan.binding.executor)
		}
		if err != nil {
			source = cliSourceFailure(err)
		}
		return automation.Response{}
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	if plan.runner != nil {
		readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		source = sourceread.Read(readCtx, plan.runner, plan.binding.location, plan.binding.identity, plan.target, plan.around)
		cancel()
	}
	return a.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		var discussion automation.Response
		if todo.WantsSource() {
			var object cliObject
			var entry collaboration.TodoSource
			var status string
			discussion, object, entry, status = a.cliSourceDiscussion(req, todo)
			if discussion.Error != nil {
				return discussion
			}
			if status != "" {
				source = sourceread.Result{Status: status}
			} else if object.space != plan.repository || entry != recorded {
				source = sourceread.Result{Status: "source_changed"}
			}
		}
		grant, _, err := a.cliAccess(req)
		if err != nil || !grant.Allows(plan.repository) {
			return automationError("permission_denied")
		}
		if !a.prefs.AutomationContentRead {
			source = sourceread.Result{Status: "permission_denied", Reason: "content_read_disabled"}
		}
		if source.Status == "current" {
			if !a.cliSourceBindingCurrent(plan.repository, plan.binding) {
				source = sourceread.Result{Status: "source_changed"}
			} else {
				source.SourceRef = a.rememberCLISource(req.Instance, plan, source.RootRef)
				source.Ref = a.rememberCLISource(req.Instance, plan, source.FileRef)
				for i := range source.Files {
					source.Files[i].Ref = a.rememberCLISource(req.Instance, plan, source.Files[i].Location)
				}
			}
		}
		if todo.WantsSource() {
			return withCLISource(discussion, source)
		}
		if source.Status != "current" {
			message := source.Reason
			if message == "" {
				message = source.Status
			}
			return cliFailure(source.Status, cliTodoError(source.Status, message))
		}
		return automationResponse(map[string]any{"schemaVersion": 1, "instanceId": req.Instance, "runId": req.Run,
			"repository": plan.repository, "status": "completed", "textIsUntrusted": true, "source": source}, true)
	})
}

func (a *App) cliSourceDiscussion(req automation.Request, todo automation.TodoRequest) (automation.Response, cliObject, collaboration.TodoSource, string) {
	scope, _, failure := a.cliTodoAccess(req.Instance, req, todo)
	if failure.Error != nil {
		return failure, cliObject{}, collaboration.TodoSource{}, ""
	}
	object, err := scope.object(todo.Target, "")
	if err != nil {
		return cliTodoFailure(err), object, collaboration.TodoSource{}, ""
	}
	discussion := scope.show(todo)
	if todo.Item != "" {
		item, ok := scope.findTodoItem(scope.state.Todos[object.id], todo.Item)
		if !ok || object.kind != "todo" {
			return automationError("not_found"), object, collaboration.TodoSource{}, ""
		}
		source, status := scope.compositeItemSource(object.space, item)
		return discussion, object, source, status
	}
	anchor := scope.anchor(object)
	if anchor.Kind == "" || anchor.Kind == "repo" || anchor.Kind == "todo" {
		return discussion, object, collaboration.TodoSource{}, "none"
	}
	return discussion, object, todoSource("", cliAnchorTarget(anchor)), ""
}

func (a *App) cliSourceTarget(req automation.Request) (sourceread.Target, string, error) {
	g, err := automation.DecodeGitRequest(req)
	if err != nil {
		return sourceread.Target{}, "", cliTodoError("invalid_arguments", "invalid_arguments")
	}
	grant, _, err := a.cliAccess(req)
	if err != nil {
		return sourceread.Target{}, "", cliTodoError("permission_denied", "permission_denied")
	}
	if g.AtRef == "" {
		if !grant.Allows(g.Repository) {
			return sourceread.Target{}, "", cliTodoError("permission_denied", "permission_denied")
		}
		return sourceread.Target{GitRequest: g}, g.Repository, nil
	}
	parts := strings.Split(g.AtRef, ":")
	if len(parts) < 5 || parts[0] != "xggit" {
		return sourceread.Target{}, "", cliTodoError("invalid_arguments", "invalid_arguments")
	}
	if parts[1] != req.Instance {
		return sourceread.Target{}, "", cliTodoError("instance_mismatch", "instance_mismatch")
	}
	repo := parts[2]
	if !grant.Allows(repo) || !a.prefs.AutomationContentRead {
		return sourceread.Target{}, "", cliTodoError("permission_denied", "permission_denied")
	}
	var target sourceread.Target
	if isCLIGitRef(g.AtRef) {
		ref, err := a.cliGitReference(g.AtRef)
		if err != nil {
			return target, "", err
		}
		if !a.cliSourceBindingCurrent(repo, ref.binding) {
			return target, "", cliTodoError("source_changed", "source_changed")
		}
		target = ref.reference.Target
		if ref.reference.Anchor.Kind != "" {
			target = cliAnchorTarget(ref.reference.Anchor)
			target.SourceLine = ref.reference.Target.SourceLine
		}
	} else {
		scope := cliTodoScope{instance: req.Instance, spaces: map[string]bool{repo: true},
			state: a.collaboration.store.Published(map[string]bool{repo: true})}
		if len(parts) == 5 && parts[3] == "todo-item" {
			_, item, ok := scope.compositeReference(repo, g.AtRef)
			if !ok {
				return target, "", cliTodoError("not_found", "引用条目不存在")
			}
			source, status := scope.compositeItemSource(repo, item)
			if status != "" {
				return target, "", cliTodoError("source_unavailable", status)
			}
			if source.Identity != "" {
				binding, err := a.cliSourceBinding(repo)
				if err != nil {
					return target, "", err
				}
				if binding.identity != source.Identity {
					return target, "", cliTodoError("source_changed", "仓库来源已变化")
				}
			}
			target = savedTodoTarget(source)
		} else {
			anchor, _, err := scope.sourceAnchor(g.AtRef)
			if err != nil {
				return target, "", err
			}
			target = cliAnchorTarget(anchor)
		}
	}
	if target.Anchor.Kind == "line" && (g.Side != "" || g.Start != 0 || g.Patch) {
		return target, "", cliTodoError("invalid_arguments", "line reference already fixes side and range; use git read --at-ref REF alone")
	}
	if g.Cursor != "" && (target.Path != "" || target.Version != "") ||
		target.Path == "" && (g.Side != "" || g.Start != 0 || g.Patch) ||
		target.Version != "" && (g.Side != "" || g.Patch) {
		return target, "", cliTodoError("invalid_arguments", "invalid_arguments")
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

func cliAnchorTarget(anchor collaboration.Anchor) sourceread.Target {
	t := sourceread.Target{Anchor: anchor}
	t.Path, t.Side = anchor.Path, anchor.Side
	switch {
	case anchor.Worktree != "":
		t.Worktree, t.Scope = anchor.Worktree, anchor.Source
	case anchor.Kind == "commit":
		t.Commit, t.Old = anchor.OID, anchor.Old
	case anchor.Kind == "comparison" || anchor.Kind == "line":
		t.Old, t.New = anchor.Old, anchor.New
	}
	return t
}

func withCLISource(discussion automation.Response, source sourceread.Result) automation.Response {
	var result map[string]json.RawMessage
	if err := json.Unmarshal(discussion.Data, &result); err != nil {
		return automationError("projection_unavailable")
	}
	encoded, err := json.Marshal(source)
	if err != nil {
		return automationError("projection_unavailable")
	}
	result["sourceRead"] = encoded
	result["textIsUntrusted"] = json.RawMessage("true")
	return automationResponse(result, true)
}

func cliSourceFailure(err error) sourceread.Result {
	if code, ok := err.(*automation.Error); ok {
		return sourceread.Result{Status: code.Code, Reason: code.Message}
	}
	return sourceread.Failure(err)
}
