// Cross-feature coordination. Bind the published discussion snapshot to the caller and command route.
package app

import (
	"encoding/json"
	"xggit/internal/feature/cli"

	"fmt"
	"slices"

	"strings"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func (a *App) cliMentionAuthors(space string) []collaborationview.MentionAuthor {
	var mentions []collaborationview.MentionAuthor
	for _, author := range a.collaboration.store.MentionableAuthors(space) {
		mentions = append(mentions, collaborationview.MentionAuthor{Number: author.Number, Name: author.DisplayName})
	}
	return mentions
}

func (a *App) executeCLITodo(instance string, req automation.Request) automation.Response {
	r, err := automation.DecodeTodoRequest(req)
	if err != nil {
		return cli.Error("invalid_arguments")
	}
	scope, grant, failure := a.cliTodoAccess(instance, req, r)
	if failure.Error != nil {
		return failure
	}
	switch req.Method {
	case "cli.todo.list":
		return scope.List(r)
	case "cli.todo.show":
		return scope.Show(r)
	default:
		author := scope.Author
		actor := collaboration.Actor{ID: author.ID, Name: author.DisplayName, Kind: "agent", ClientID: grant.ID, PublicNumber: author.Number}
		if req.Method == "cli.todo.update" || r.Kind == collaboration.TodoComposite {
			plan, existing, err := a.planCLIComposite(scope, actor, req.Method, r)
			if err != nil {
				return cli.TodoFailure(err)
			}
			if existing != nil {
				scope.Replayed = true
				return a.cliTodoReceipt(scope, plan.command, r.RequestKey, *existing)
			}
			if r.WantsExcerpt() {
				return cli.Error("excerpt_requires_read")
			}
			return a.submitCLITodo(scope, actor, plan.commandID, plan.command, r.RequestKey)
		}
		if req.Method == "cli.todo.create" && cli.IsGitRef(r.AtRef) {
			repo := strings.Split(r.AtRef, ":")[2]
			ref, err := a.cliGitReference(r.AtRef)
			anchor, replay, receiptErr := a.collaboration.store.CLISourceReceipt(repo, r.RequestKey, r.AtRef, actor)
			if receiptErr != nil {
				return cli.Failure("request_key_conflict", receiptErr)
			}
			if replay {
				ref.Repository, ref.Reference.Anchor = repo, anchor
			} else {
				if err != nil {
					return cli.TodoFailure(err)
				}
				if !a.prefs.AutomationContentRead {
					return cli.Error("permission_denied")
				}
				if !a.cliSourceBindingCurrent(ref.Repository, ref.Binding) || !cli.FixedSource(ref.Reference.Anchor) {
					return cli.Error("source_changed")
				}
			}
			scope.AdmittedSource = &ref
		}
		return a.publishCLITodo(scope, actor, req.Method, r)
	}
}

func (a *App) cliTodoAccess(instance string, req automation.Request, r automation.TodoRequest) (cli.TodoScope, cliScope, automation.Response) {
	store := a.collaboration.store
	grant, author, err := a.cliAccess(req)
	if err != nil {
		return cli.TodoScope{}, grant, cli.Failure("permission_denied", err)
	}
	write := req.Method == "cli.todo.create" || req.Method == "cli.todo.reply" || req.Method == "cli.todo.update"
	canPublish := grant.write && author != nil
	if write && !canPublish || r.MentionsMe && author == nil {
		return cli.TodoScope{}, grant, cli.Error("permission_denied")
	}
	if a.catalog.Store() == nil {
		return cli.TodoScope{}, grant, cli.Error("repository_unavailable")
	}
	spaces := map[string]bool{}
	for id, entry := range a.catalog.Store().Snapshot().Entries {
		if !entry.Archived && grant.Allows(id) && (r.Repository == "" || r.Repository == id) {
			spaces[id] = true
		}
	}
	if req.Local && r.Repository == "" && !strings.HasPrefix(r.Target, "xggit:") && !strings.HasPrefix(r.AtRef, "xggit:") {
		if a.current() == nil || !spaces[a.collaborationSpace(a.current())] {
			return cli.TodoScope{}, grant, cli.Error("no_active_repo")
		}
		spaces = map[string]bool{a.collaborationSpace(a.current()): true}
	}
	if r.Repository != "" && !spaces[r.Repository] {
		return cli.TodoScope{}, grant, cli.Error("permission_denied")
	}
	// A qualified reference gives a narrower read set even when another
	// authorized repository is selected in the window.
	for _, value := range []string{r.Target, r.AtRef} {
		if parts := strings.Split(value, ":"); len(parts) >= 3 && parts[0] == "xggit" {
			if parts[1] != instance {
				return cli.TodoScope{}, grant, cli.Error("instance_mismatch")
			}
			if !spaces[parts[2]] {
				return cli.TodoScope{}, grant, cli.Error("permission_denied")
			}
			spaces = map[string]bool{parts[2]: true}
		}
	}
	scope := cli.TodoScope{Local: req.Local, Instance: instance, State: store.Published(spaces), Spaces: spaces, Author: author, CanPublish: canPublish, ContentRead: a.prefs.AutomationContentRead}
	if req.Local {
		scope.Aliases = a.catalog.Store().Snapshot().CLINames()
	}
	return scope, grant, automation.Response{}
}

func (a *App) publishCLITodo(scope cli.TodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) automation.Response {
	id, command, err := scope.Publication(method, r)
	if err != nil {
		return cli.TodoFailure(err)
	}
	if len(r.Mentions) != 0 {
		visible := map[uint64]bool{}
		for _, author := range a.collaboration.store.MentionableAuthors(command.Repository) {
			visible[author.Number] = true
		}
		present := collaboration.Mentions(command.Body)
		for _, number := range r.Mentions {
			if !visible[number] {
				return cli.Error("unknown_mention")
			}
			if !slices.Contains(present, number) {
				command.Body += fmt.Sprintf("\n@#%d", number)
				present = append(present, number)
			}
		}
	}
	if len(command.Body) > 32768 {
		return cli.Error("invalid_arguments")
	}
	return a.submitCLITodo(scope, actor, id, command, r.RequestKey)
}

func (a *App) submitCLITodo(scope cli.TodoScope, actor collaboration.Actor, id string, command collaboration.Request, requestKey string) automation.Response {
	if scope.Local {
		_, scope.Replayed = a.collaboration.store.LocalReceipt(command.Repository, requestKey)
	}
	sourceRef, compositeKey := command.CLISourceRef, command.CLICompositeKey
	command.CLISourceRef, command.CLICompositeKey = "", ""
	raw, err := json.Marshal(command)
	if err != nil {
		return cli.Error("invalid_arguments")
	}
	a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = &actor, true, sourceRef, compositeKey
	defer func() {
		a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = nil, false, "", ""
	}()
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: raw})
	if result.Error != nil {
		return cli.TodoFailure(cli.TodoError(result.Error.Code, result.Error.Message))
	}
	committed, ok := result.Data.(collaboration.Result)
	if result.Status != "completed" || !ok {
		return cli.Error("publication_unavailable")
	}
	return a.cliTodoReceipt(scope, command, requestKey, committed)
}

func (a *App) cliTodoReceipt(scope cli.TodoScope, command collaboration.Request, requestKey string, committed collaboration.Result) automation.Response {
	number := a.collaboration.store.PublicNumber(command.Repository, committed.Kind, committed.ID)
	obj := cli.Object{Kind: committed.Kind, Space: command.Repository, ID: committed.ID, Number: number}
	if number == 0 {
		return cli.Error("published_object_unavailable")
	}
	if scope.Local {
		return cli.ObjectOK(cli.Data{"instanceId": scope.Instance, "requestKey": requestKey, "kind": obj.Kind, "number": number, "ref": obj.Ref(scope.Instance), "revision": committed.Revision, "replayed": scope.Replayed, "address": cli.DiscussionAddress(obj, scope.Instance, scope.Aliases[obj.Space])})
	}
	return cli.Response(map[string]any{"schemaVersion": 1, "status": "completed", "instanceId": scope.Instance,
		"requestKey": requestKey, "kind": obj.Kind, "number": number, "ref": obj.Ref(scope.Instance), "revision": committed.Revision}, true)
}
