package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/feature"
)

func (a *App) cliMentionAuthors(space string) []collaborationview.MentionAuthor {
	var mentions []collaborationview.MentionAuthor
	for _, author := range a.collaboration.store.MentionableAuthors(space) {
		mentions = append(mentions, collaborationview.MentionAuthor{Number: author.Number, Name: author.DisplayName})
	}
	return mentions
}

type cliTodoScope struct {
	instance        string
	state           collaboration.State
	spaces          map[string]bool
	author          *collaboration.CLIAuthorIdentity
	canPublish      bool
	aliases         map[string]string
	local, replayed bool
	contentRead     bool
	admittedSource  *cliSourceReference
}

type cliObject struct {
	kind, space, id string
	number          uint64
}

func (o cliObject) ref(instance string) string {
	return fmt.Sprintf("xggit:%s:%s:%s:%d", instance, o.space, o.kind, o.number)
}

func (a *App) executeCLITodo(instance string, req automation.Request) automation.Response {
	r, err := automation.DecodeTodoRequest(req)
	if err != nil {
		return automationError("invalid_arguments")
	}
	scope, grant, failure := a.cliTodoAccess(instance, req, r)
	if failure.Error != nil {
		return failure
	}
	switch req.Method {
	case "cli.todo.list":
		return scope.list(r)
	case "cli.todo.show":
		return scope.show(r)
	default:
		author := scope.author
		actor := collaboration.Actor{ID: author.ID, Name: author.DisplayName, Kind: "agent", ClientID: grant.ID, PublicNumber: author.Number}
		if req.Method == "cli.todo.update" || r.Kind == collaboration.TodoComposite {
			plan, existing, err := a.planCLIComposite(scope, actor, req.Method, r)
			if err != nil {
				return cliTodoFailure(err)
			}
			if existing != nil {
				scope.replayed = true
				return a.cliTodoReceipt(scope, plan.command, r.RequestKey, *existing)
			}
			if r.WantsExcerpt() {
				return automationError("excerpt_requires_read")
			}
			return a.submitCLITodo(scope, actor, plan.commandID, plan.command, r.RequestKey)
		}
		if req.Method == "cli.todo.create" && isCLIGitRef(r.AtRef) {
			repo := strings.Split(r.AtRef, ":")[2]
			ref, err := a.cliGitReference(r.AtRef)
			anchor, replay, receiptErr := a.collaboration.store.CLISourceReceipt(repo, r.RequestKey, r.AtRef, actor)
			if receiptErr != nil {
				return cliFailure("request_key_conflict", receiptErr)
			}
			if replay {
				ref.repository, ref.reference.Anchor = repo, anchor
			} else {
				if err != nil {
					return cliTodoFailure(err)
				}
				if !a.prefs.AutomationContentRead {
					return automationError("permission_denied")
				}
				if !a.cliSourceBindingCurrent(ref.repository, ref.binding) || !fixedCLISource(ref.reference.Anchor) {
					return automationError("source_changed")
				}
			}
			scope.admittedSource = &ref
		}
		return a.publishCLITodo(scope, actor, req.Method, r)
	}
}

func (a *App) cliTodoAccess(instance string, req automation.Request, r automation.TodoRequest) (cliTodoScope, cliScope, automation.Response) {
	store := a.collaboration.store
	grant, author, err := a.cliAccess(req)
	if err != nil {
		return cliTodoScope{}, grant, cliFailure("permission_denied", err)
	}
	write := req.Method == "cli.todo.create" || req.Method == "cli.todo.reply" || req.Method == "cli.todo.update"
	canPublish := grant.write && author != nil
	if write && !canPublish || r.MentionsMe && author == nil {
		return cliTodoScope{}, grant, automationError("permission_denied")
	}
	if a.catalog.Store() == nil {
		return cliTodoScope{}, grant, automationError("repository_unavailable")
	}
	spaces := map[string]bool{}
	for id, entry := range a.catalog.Store().Snapshot().Entries {
		if !entry.Archived && grant.Allows(id) && (r.Repository == "" || r.Repository == id) {
			spaces[id] = true
		}
	}
	if req.Local && r.Repository == "" && !strings.HasPrefix(r.Target, "xggit:") && !strings.HasPrefix(r.AtRef, "xggit:") {
		if a.current() == nil || !spaces[a.collaborationSpace(a.current())] {
			return cliTodoScope{}, grant, automationError("no_active_repo")
		}
		spaces = map[string]bool{a.collaborationSpace(a.current()): true}
	}
	if r.Repository != "" && !spaces[r.Repository] {
		return cliTodoScope{}, grant, automationError("permission_denied")
	}
	// A qualified reference gives a narrower read set even when another
	// authorized repository is selected in the window.
	for _, value := range []string{r.Target, r.AtRef} {
		if parts := strings.Split(value, ":"); len(parts) >= 3 && parts[0] == "xggit" {
			if parts[1] != instance {
				return cliTodoScope{}, grant, automationError("instance_mismatch")
			}
			if !spaces[parts[2]] {
				return cliTodoScope{}, grant, automationError("permission_denied")
			}
			spaces = map[string]bool{parts[2]: true}
		}
	}
	scope := cliTodoScope{local: req.Local, instance: instance, state: store.Published(spaces), spaces: spaces, author: author, canPublish: canPublish, contentRead: a.prefs.AutomationContentRead}
	if req.Local {
		scope.aliases = a.catalog.Store().Snapshot().CLINames()
	}
	return scope, grant, automation.Response{}
}

func (s cliTodoScope) object(value, kind string) (cliObject, error) {
	var space string
	if parts := strings.Split(value, ":"); len(parts) > 1 {
		if len(parts) != 5 || parts[0] != "xggit" || parts[3] == "" {
			return cliObject{}, cliTodoError("invalid_arguments", "无效的对象引用")
		}
		if parts[1] != s.instance {
			return cliObject{}, cliTodoError("instance_mismatch", "引用属于另一个实例")
		}
		if !s.spaces[parts[2]] {
			return cliObject{}, cliTodoError("permission_denied", "引用不在授权仓库范围内")
		}
		if kind != "" && kind != parts[3] || kind == "" && parts[3] != "todo" && parts[3] != "thread" {
			return cliObject{}, cliTodoError("invalid_arguments", "引用类型与请求不符")
		}
		space, kind, value = parts[2], parts[3], parts[4]
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 10, 64)
	if err != nil || n == 0 {
		return cliObject{}, cliTodoError("invalid_arguments", "请输入正整数编号或完整引用")
	}
	if kind == "" || kind == "todo" {
		for _, t := range s.state.Todos {
			if t.PublicNumber == n && (space == "" || t.Space == space) {
				return cliObject{"todo", t.Space, t.ID, n}, nil
			}
		}
	}
	if kind == "" || kind == "thread" {
		for _, t := range s.state.Threads {
			if t.PublicNumber == n && (space == "" || t.Space == space) {
				return cliObject{"thread", t.Space, t.ID, n}, nil
			}
		}
	}
	if kind == "comment" {
		for _, c := range s.state.Comments {
			t := s.state.Threads[c.Thread]
			if c.PublicNumber == n && (space == "" || t.Space == space) {
				return cliObject{"comment", t.Space, c.ID, n}, nil
			}
		}
	}
	return cliObject{}, cliTodoError("not_found", "授权范围内没有这一编号")
}

func cliTodoError(code, message string) *automation.Error {
	return &automation.Error{Code: code, Message: message}
}

func cliTodoFailure(err error) automation.Response {
	var failure *automation.Error
	if errors.As(err, &failure) {
		return automation.Response{Error: failure}
	}
	return cliFailure("execution_failed", err)
}

func (s cliTodoScope) discussionIDs(o cliObject) map[string]bool {
	if o.kind == "thread" {
		return map[string]bool{o.id: true}
	}
	todo := s.state.Todos[o.id]
	ids := map[string]bool{}
	for id, thread := range s.state.Threads {
		if thread.Space == todo.Space && (thread.Anchor.Kind == "todo" && thread.Anchor.Todo == todo.ID || slices.Contains(todo.ThreadIDs, id)) {
			ids[id] = true
		}
	}
	return ids
}

func (a *App) resolveCLIPublication(id string, r collaboration.Request, actor collaboration.Actor) (*collaborationIntent, error) {
	if actor.ClientID == "" || r.Page != "" || r.DraftID != "" || r.Repository == "" ||
		id != "todo.create" && id != "todo.update" && id != "thread.create" && id != "comment.reply" {
		return nil, &feature.Rejection{Code: "invalid_target", Message: "无效的后台协作请求"}
	}
	store := a.collaboration.store
	revision, _, _, _ := store.Summary()
	v := &collaborationIntent{store: store, before: collaboration.State{Revision: revision}, request: r, id: id}
	var err error
	v.next, v.result, v.changed, err = store.Prepare(revision, id, r, actor, false)
	switch {
	case errors.Is(err, collaboration.ErrConflict):
		return nil, &feature.Rejection{Code: "revision_conflict", Message: err.Error()}
	case errors.Is(err, collaboration.ErrRequestKey):
		return nil, &feature.Rejection{Code: "request_key_conflict", Message: err.Error()}
	case err != nil:
		return nil, &feature.Rejection{Code: "invalid_target", Message: err.Error()}
	}
	return v, nil
}

func (a *App) publishCLITodo(scope cliTodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) automation.Response {
	id, command, err := scope.publication(method, r)
	if err != nil {
		return cliTodoFailure(err)
	}
	if len(r.Mentions) != 0 {
		visible := map[uint64]bool{}
		for _, author := range a.collaboration.store.MentionableAuthors(command.Repository) {
			visible[author.Number] = true
		}
		present := collaboration.Mentions(command.Body)
		for _, number := range r.Mentions {
			if !visible[number] {
				return automationError("unknown_mention")
			}
			if !slices.Contains(present, number) {
				command.Body += fmt.Sprintf("\n@#%d", number)
				present = append(present, number)
			}
		}
	}
	if len(command.Body) > 32768 {
		return automationError("invalid_arguments")
	}
	return a.submitCLITodo(scope, actor, id, command, r.RequestKey)
}

func (a *App) submitCLITodo(scope cliTodoScope, actor collaboration.Actor, id string, command collaboration.Request, requestKey string) automation.Response {
	if scope.local {
		_, scope.replayed = a.collaboration.store.LocalReceipt(command.Repository, requestKey)
	}
	sourceRef, compositeKey := command.CLISourceRef, command.CLICompositeKey
	command.CLISourceRef, command.CLICompositeKey = "", ""
	raw, err := json.Marshal(command)
	if err != nil {
		return automationError("invalid_arguments")
	}
	a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = &actor, true, sourceRef, compositeKey
	defer func() {
		a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = nil, false, "", ""
	}()
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: raw})
	if result.Error != nil {
		return cliTodoFailure(cliTodoError(result.Error.Code, result.Error.Message))
	}
	committed, ok := result.Data.(collaboration.Result)
	if result.Status != "completed" || !ok {
		return automationError("publication_unavailable")
	}
	return a.cliTodoReceipt(scope, command, requestKey, committed)
}

func (a *App) cliTodoReceipt(scope cliTodoScope, command collaboration.Request, requestKey string, committed collaboration.Result) automation.Response {
	number := a.collaboration.store.PublicNumber(command.Repository, committed.Kind, committed.ID)
	obj := cliObject{committed.Kind, command.Repository, committed.ID, number}
	if number == 0 {
		return automationError("published_object_unavailable")
	}
	if scope.local {
		return objectOK(objectData{"instanceId": scope.instance, "requestKey": requestKey, "kind": obj.kind, "number": number, "ref": obj.ref(scope.instance), "revision": committed.Revision, "replayed": scope.replayed, "address": discussionAddress(obj, scope.instance, scope.aliases[obj.space])})
	}
	return automationResponse(map[string]any{"schemaVersion": 1, "status": "completed", "instanceId": scope.instance,
		"requestKey": requestKey, "kind": obj.kind, "number": number, "ref": obj.ref(scope.instance), "revision": committed.Revision}, true)
}

func (s cliTodoScope) publication(method string, r automation.TodoRequest) (string, collaboration.Request, error) {
	q := collaboration.Request{Repository: r.Repository, Body: r.Body, RequestID: r.RequestKey, ExpectedRevision: r.Revision}
	if method == "cli.todo.create" {
		if r.AtRef != "" {
			anchor, space, err := s.publicationAnchor(r.AtRef)
			if err != nil {
				return "", q, err
			}
			if r.Kind != "" && r.Kind != "thread" {
				return "", q, cliTodoError("invalid_arguments", "代码引用可创建话题")
			}
			q.Repository, q.Kind, q.Anchor, q.OID = space, anchor.Kind, anchor, anchor.OID
			if s.admittedSource != nil {
				q.CLISourceRef = r.AtRef
			}
		} else {
			if r.Repository == "" {
				return "", q, cliTodoError("invalid_arguments", "请指定 --repo")
			}
			if r.Kind == "" || r.Kind == "todo" {
				q.Title = r.Title
				return "todo.create", q, nil
			}
			if r.Kind != "thread" {
				return "", q, cliTodoError("invalid_arguments", "类型应为 todo 或 thread")
			}
			q.Kind = "repo"
		}
		if r.Title != "" {
			q.Body = strings.TrimSpace(r.Title + "\n\n" + q.Body)
		}
		return "thread.create", q, nil
	}
	target, err := s.object(r.Target, "")
	if err != nil {
		return "", q, err
	}
	q.Repository, q.Target = target.space, target.id
	if r.Parent == "" && target.kind == "todo" {
		q.Kind = "todo"
		return "thread.create", q, nil
	}
	if r.Parent != "" {
		parent, err := s.object(r.Parent, "comment")
		if err != nil {
			return "", q, err
		}
		thread := s.state.Comments[parent.id].Thread
		if !s.discussionIDs(target)[thread] {
			return "", q, cliTodoError("parent_mismatch", "父评论不属于此事项或话题")
		}
		q.Target, q.Parent = thread, parent.id
	}
	return "comment.reply", q, nil
}

func (s cliTodoScope) publicationAnchor(ref string) (collaboration.Anchor, string, error) {
	if s.admittedSource != nil {
		return s.admittedSource.reference.Anchor, s.admittedSource.repository, nil
	}
	return s.sourceAnchor(ref)
}
