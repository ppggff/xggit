package app

// Cross-feature coordination. Read a bound source off-thread and recheck access on return.

import (
	"context"
	"xggit/internal/feature/cli"

	"slices"
	"strings"
	"time"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"

	"xggit/internal/sourceaccess"
	"xggit/internal/sourceread"
)

type cliSourcePlan struct {
	repository string
	binding    cli.SourceBinding
	runner     *gitread.Binding
	target     sourceread.Target
	around     int
}

func (a *App) cliSourceBinding(repository string) (cli.SourceBinding, error) {
	return a.cliBindingForSource(repository, repository)
}
func (a *App) cliBindingForSource(repository, keyID string) (cli.SourceBinding, error) {
	if a.catalog.Store() == nil {
		return cli.SourceBinding{}, cli.TodoError("repository_unavailable", "repository_unavailable")
	}
	c := a.catalog.Store().Snapshot()
	ref, entry, source, err := c.Lookup(keyID)
	if err != nil || entry.ID != repository || entry.Archived {
		return cli.SourceBinding{}, cli.TodoError("repository_unavailable", "repository_unavailable")
	}
	executor, err := sourceaccess.Executor(c, ref, a.gitExecutor())
	key := sourceaccess.Key(c, ref)
	if err != nil || key == "" || source.CanonicalIdentity == "" {
		return cli.SourceBinding{}, cli.TodoError("capability_unavailable", "capability_unavailable")
	}
	return cli.SourceBinding{Ref: ref, Key: key, Location: sourceaccess.Location(c, source), Identity: source.CanonicalIdentity, Executor: executor}, nil
}

func (a *App) cliBindingAt(repo, source, location string) (cli.SourceBinding, error) {
	current, err := a.cliBindingForSource(repo, source)
	if err != nil || location == current.Location {
		return current, err
	}
	c := a.catalog.Store().Snapshot()
	if !slices.Contains(c.Entries[repo].Sources[source].WorktreeLocations, location) {
		return cli.SourceBinding{}, cli.TodoError("worktree_unavailable", "unregistered worktree")
	}
	current.Location = location
	return current, nil
}
func (a *App) cliSourceBindingCurrent(repo string, before cli.SourceBinding) bool {
	current, err := a.cliBindingAt(repo, before.Ref.SourceID, before.Location)
	return err == nil && current == before
}

func (a *App) cliGitReference(ref string) (cli.SourceReference, error) {
	if value, ok := a.automation.sourceRefs[ref]; ok {
		return value, nil
	}
	return cli.SourceReference{}, cli.TodoError("source_ref_expired", "source_ref_expired")
}

func (a *App) rememberCLISource(instance string, plan cliSourcePlan, source *sourceread.Reference) string {
	if source == nil {
		return ""
	}
	if a.automation.sourceRefs == nil {
		a.automation.sourceRefs = map[string]cli.SourceReference{}
	}
	ref := "xggit:" + instance + ":" + plan.repository + ":git:" + collaboration.ID()
	const maxSourceRefs = 1024
	if len(a.automation.sourceOrder) == maxSourceRefs {
		delete(a.automation.sourceRefs, a.automation.sourceOrder[0])
		a.automation.sourceOrder = a.automation.sourceOrder[1:]
	}
	a.automation.sourceOrder = append(a.automation.sourceOrder, ref)
	a.automation.sourceRefs[ref] = cli.SourceReference{Repository: plan.repository, Binding: plan.binding, Reference: *source}
	return ref
}

func (a *App) cliSourceIdentity(req automation.Request) automation.Response {
	instance, err := a.cliInstance()
	if err != nil {
		return cli.Error("instance_unavailable")
	}
	if req.Protocol != automation.CLIProtocol || req.Instance != instance || req.Run != a.commandRun() {
		return cli.Error("connection_changed")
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
			plan.repository = object.Space
			if status != "" {
				return cli.WithSource(discussion, sourceread.Result{Status: status})
			}
			recorded, plan.target = entry, cli.SavedTodoTarget(entry)
			if todo.Around != nil {
				plan.around = *todo.Around
			}
		} else {
			var err error
			plan.target, plan.repository, err = a.cliSourceTarget(req)
			if err != nil {
				return cli.TodoFailure(err)
			}
		}
		if !a.prefs.AutomationContentRead {
			source = sourceread.Result{Status: "permission_denied", Reason: "content_read_disabled"}
			return automation.Response{}
		}
		var err error
		if g, _ := automation.DecodeGitRequest(req); !todo.WantsSource() && cli.IsGitRef(g.AtRef) {
			var ref cli.SourceReference
			ref, err = a.cliGitReference(g.AtRef)
			plan.binding = ref.Binding
		} else {
			plan.binding, err = a.cliSourceBinding(plan.repository)
		}
		if err == nil && recorded.Identity != "" && recorded.Identity != plan.binding.Identity {
			source = sourceread.Result{Status: "source_changed"}
			return automation.Response{}
		}
		if err == nil {
			plan.runner, err = a.newExecutionBinding(plan.binding.Executor)
		}
		if err != nil {
			source = cli.SourceFailure(err)
		}
		return automation.Response{}
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	if plan.runner != nil {
		readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		source = sourceread.Read(readCtx, plan.runner, plan.binding.Location, plan.binding.Identity, plan.target, plan.around)
		cancel()
	}
	return a.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		var discussion automation.Response
		if todo.WantsSource() {
			var object cli.Object
			var entry collaboration.TodoSource
			var status string
			discussion, object, entry, status = a.cliSourceDiscussion(req, todo)
			if discussion.Error != nil {
				return discussion
			}
			if status != "" {
				source = sourceread.Result{Status: status}
			} else if object.Space != plan.repository || entry != recorded {
				source = sourceread.Result{Status: "source_changed"}
			}
		}
		grant, _, err := a.cliAccess(req)
		if err != nil || !grant.Allows(plan.repository) {
			return cli.Error("permission_denied")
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
			return cli.WithSource(discussion, source)
		}
		if source.Status != "current" {
			message := source.Reason
			if message == "" {
				message = source.Status
			}
			return cli.Failure(source.Status, cli.TodoError(source.Status, message))
		}
		return cli.Response(map[string]any{"schemaVersion": 1, "instanceId": req.Instance, "runId": req.Run,
			"repository": plan.repository, "status": "completed", "textIsUntrusted": true, "source": source}, true)
	})
}

func (a *App) cliSourceDiscussion(req automation.Request, todo automation.TodoRequest) (automation.Response, cli.Object, collaboration.TodoSource, string) {
	scope, _, failure := a.cliTodoAccess(req.Instance, req, todo)
	if failure.Error != nil {
		return failure, cli.Object{}, collaboration.TodoSource{}, ""
	}
	object, err := scope.Object(todo.Target, "")
	if err != nil {
		return cli.TodoFailure(err), object, collaboration.TodoSource{}, ""
	}
	discussion := scope.Show(todo)
	if todo.Item != "" {
		item, ok := scope.FindTodoItem(scope.State.Todos[object.ID], todo.Item)
		if !ok || object.Kind != "todo" {
			return cli.Error("not_found"), object, collaboration.TodoSource{}, ""
		}
		source, status := scope.CompositeItemSource(object.Space, item)
		return discussion, object, source, status
	}
	anchor := scope.Anchor(object)
	if anchor.Kind == "" || anchor.Kind == "repo" || anchor.Kind == "todo" {
		return discussion, object, collaboration.TodoSource{}, "none"
	}
	return discussion, object, cli.TodoSource("", cli.AnchorTarget(anchor)), ""
}

func (a *App) cliSourceTarget(req automation.Request) (sourceread.Target, string, error) {
	g, err := automation.DecodeGitRequest(req)
	if err != nil {
		return sourceread.Target{}, "", cli.TodoError("invalid_arguments", "invalid_arguments")
	}
	grant, _, err := a.cliAccess(req)
	if err != nil {
		return sourceread.Target{}, "", cli.TodoError("permission_denied", "permission_denied")
	}
	if g.AtRef == "" {
		if !grant.Allows(g.Repository) {
			return sourceread.Target{}, "", cli.TodoError("permission_denied", "permission_denied")
		}
		return sourceread.Target{GitRequest: g}, g.Repository, nil
	}
	parts := strings.Split(g.AtRef, ":")
	if len(parts) < 5 || parts[0] != "xggit" {
		return sourceread.Target{}, "", cli.TodoError("invalid_arguments", "invalid_arguments")
	}
	if parts[1] != req.Instance {
		return sourceread.Target{}, "", cli.TodoError("instance_mismatch", "instance_mismatch")
	}
	repo := parts[2]
	if !grant.Allows(repo) || !a.prefs.AutomationContentRead {
		return sourceread.Target{}, "", cli.TodoError("permission_denied", "permission_denied")
	}
	var target sourceread.Target
	if cli.IsGitRef(g.AtRef) {
		ref, err := a.cliGitReference(g.AtRef)
		if err != nil {
			return target, "", err
		}
		if !a.cliSourceBindingCurrent(repo, ref.Binding) {
			return target, "", cli.TodoError("source_changed", "source_changed")
		}
		target = ref.Reference.Target
		if ref.Reference.Anchor.Kind != "" {
			target = cli.AnchorTarget(ref.Reference.Anchor)
			target.SourceLine = ref.Reference.Target.SourceLine
		}
	} else {
		scope := cli.TodoScope{Instance: req.Instance, Spaces: map[string]bool{repo: true},
			State: a.collaboration.store.Published(map[string]bool{repo: true})}
		if len(parts) == 5 && parts[3] == "todo-item" {
			_, item, ok := scope.CompositeReference(repo, g.AtRef)
			if !ok {
				return target, "", cli.TodoError("not_found", "引用条目不存在")
			}
			source, status := scope.CompositeItemSource(repo, item)
			if status != "" {
				return target, "", cli.TodoError("source_unavailable", status)
			}
			if source.Identity != "" {
				binding, err := a.cliSourceBinding(repo)
				if err != nil {
					return target, "", err
				}
				if binding.Identity != source.Identity {
					return target, "", cli.TodoError("source_changed", "仓库来源已变化")
				}
			}
			target = cli.SavedTodoTarget(source)
		} else {
			anchor, _, err := scope.SourceAnchor(g.AtRef)
			if err != nil {
				return target, "", err
			}
			target = cli.AnchorTarget(anchor)
		}
	}
	if target.Anchor.Kind == "line" && (g.Side != "" || g.Start != 0 || g.Patch) {
		return target, "", cli.TodoError("invalid_arguments", "line reference already fixes side and range; use git read --at-ref REF alone")
	}
	if g.Cursor != "" && (target.Path != "" || target.Version != "") ||
		target.Path == "" && (g.Side != "" || g.Start != 0 || g.Patch) ||
		target.Version != "" && (g.Side != "" || g.Patch) {
		return target, "", cli.TodoError("invalid_arguments", "invalid_arguments")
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
