package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

// TodoStore exposes published data and idempotency receipts. The only write
// path is the command submission supplied by the window.
type TodoStore interface {
	Published(map[string]bool) collaboration.State
	CLISourceReceipt(string, string, string, collaboration.Actor) (collaboration.Anchor, bool, error)
	CLICompositeReceipt(string, string, string, collaboration.Actor) (collaboration.Result, bool, error)
	MentionableAuthors(string) []collaboration.CLIAuthorIdentity
	PublicNumber(string, string, string) uint64
	LocalReceipt(string, string) (collaboration.Result, bool)
}

// ReadAccess is borrowed only on the owner thread. Source queries can
// inspect published data, never submit a command.
type ReadAccess struct {
	Store       TodoStore
	ContentRead bool
	Authorize   func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error)
	Current     func() (string, bool)
	Sources     Sources
}

// Todos adds the current marks and the single submission port used by
// publications. Never retain it across an excerpt read.
type Todos struct {
	ReadAccess
	Marks  func(string) MarkPage
	Submit func(collaboration.Actor, string, string, string, json.RawMessage) cmdexec.Result
}

func MentionAuthors(authors []collaboration.CLIAuthorIdentity) []collaborationview.MentionAuthor {
	var mentions []collaborationview.MentionAuthor
	for _, author := range authors {
		mentions = append(mentions, collaborationview.MentionAuthor{Number: author.Number, Name: author.DisplayName})
	}
	return mentions
}

func (h Todos) Execute(instance string, req automation.Request) automation.Response {
	r, err := automation.DecodeTodoRequest(req)
	if err != nil {
		return Error("invalid_arguments")
	}
	scope, grant, failure := h.Admit(instance, req, r)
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
		actor := grant.Actor(author)
		if req.Method == "cli.todo.update" || r.Kind == collaboration.TodoComposite {
			plan, existing, err := h.planComposite(scope, actor, req.Method, r)
			if err != nil {
				return TodoFailure(err)
			}
			if existing != nil {
				scope.Replayed = true
				return h.Receipt(scope, plan.command, r.RequestKey, *existing)
			}
			if r.WantsExcerpt() {
				return Error("excerpt_requires_read")
			}
			return h.submit(scope, actor, plan.commandID, plan.command, r.RequestKey)
		}
		if req.Method == "cli.todo.create" && IsGitRef(r.AtRef) {
			repo := strings.Split(r.AtRef, ":")[2]
			ref, err := h.Sources.references.Reference(r.AtRef)
			anchor, replay, receiptErr := h.Store.CLISourceReceipt(repo, r.RequestKey, r.AtRef, actor)
			if receiptErr != nil {
				return Failure("request_key_conflict", receiptErr)
			}
			if replay {
				ref.Repository, ref.Reference.Anchor = repo, anchor
			} else {
				if err != nil {
					return TodoFailure(err)
				}
				if !h.ContentRead {
					return Error("permission_denied")
				}
				if !h.Sources.Current(ref.Repository, ref.Binding) || !FixedSource(ref.Reference.Anchor) {
					return Error("source_changed")
				}
			}
			scope.AdmittedSource = &ref
		}
		return h.publish(scope, actor, req.Method, r)
	}
}

func (h ReadAccess) Admit(instance string, req automation.Request, r automation.TodoRequest) (TodoScope, Scope, automation.Response) {
	store := h.Store
	grant, author, err := h.Authorize(req)
	if err != nil {
		return TodoScope{}, grant, Failure("permission_denied", err)
	}
	write := writesTodo(req.Method)
	canPublish := grant.CanWrite() && author != nil
	if write && !canPublish || r.MentionsMe && author == nil {
		return TodoScope{}, grant, Error("permission_denied")
	}
	if h.Sources.catalog == nil {
		return TodoScope{}, grant, Error("repository_unavailable")
	}
	spaces := map[string]bool{}
	for id, entry := range h.Sources.catalog.Snapshot().Entries {
		if !entry.Archived && grant.Allows(id) && (r.Repository == "" || r.Repository == id) {
			spaces[id] = true
		}
	}
	if req.Local && r.Repository == "" && !strings.HasPrefix(r.Target, "xggit:") && !strings.HasPrefix(r.AtRef, "xggit:") {
		current, ok := h.Current()
		if !ok || !spaces[current] {
			return TodoScope{}, grant, Error("no_active_repo")
		}
		spaces = map[string]bool{current: true}
	}
	if r.Repository != "" && !spaces[r.Repository] {
		return TodoScope{}, grant, Error("permission_denied")
	}
	// A qualified reference gives a narrower read set even when another
	// authorized repository is selected in the window.
	for _, value := range []string{r.Target, r.AtRef} {
		if parts := strings.Split(value, ":"); len(parts) >= 3 && parts[0] == "xggit" {
			if parts[1] != instance {
				return TodoScope{}, grant, Error("instance_mismatch")
			}
			if !spaces[parts[2]] {
				return TodoScope{}, grant, Error("permission_denied")
			}
			spaces = map[string]bool{parts[2]: true}
		}
	}
	scope := TodoScope{Local: req.Local, Instance: instance, State: store.Published(spaces), Spaces: spaces, Author: author, CanPublish: canPublish, ContentRead: h.ContentRead}
	if req.Local {
		scope.Aliases = h.Sources.catalog.Snapshot().CLINames()
	}
	return scope, grant, automation.Response{}
}

func (h Todos) publish(scope TodoScope, actor collaboration.Actor, method string, r automation.TodoRequest) automation.Response {
	id, command, err := scope.Publication(method, r)
	if err != nil {
		return TodoFailure(err)
	}
	if len(r.Mentions) != 0 {
		visible := map[uint64]bool{}
		for _, author := range h.Store.MentionableAuthors(command.Repository) {
			visible[author.Number] = true
		}
		present := collaboration.Mentions(command.Body)
		for _, number := range r.Mentions {
			if !visible[number] {
				return Error("unknown_mention")
			}
			if !slices.Contains(present, number) {
				command.Body += fmt.Sprintf("\n@#%d", number)
				present = append(present, number)
			}
		}
	}
	if len(command.Body) > 32768 {
		return Error("invalid_arguments")
	}
	return h.submit(scope, actor, id, command, r.RequestKey)
}

func (h Todos) submit(scope TodoScope, actor collaboration.Actor, id string, command collaboration.Request, requestKey string) automation.Response {
	if scope.Local {
		_, scope.Replayed = h.Store.LocalReceipt(command.Repository, requestKey)
	}
	sourceRef, compositeKey := command.CLISourceRef, command.CLICompositeKey
	command.CLISourceRef, command.CLICompositeKey = "", ""
	raw, err := json.Marshal(command)
	if err != nil {
		return Error("invalid_arguments")
	}
	result := h.Submit(actor, sourceRef, compositeKey, id, raw)
	if result.Error != nil {
		return TodoFailure(TodoError(result.Error.Code, result.Error.Message))
	}
	committed, ok := result.Data.(collaboration.Result)
	if result.Status != "completed" || !ok {
		return Error("publication_unavailable")
	}
	return h.Receipt(scope, command, requestKey, committed)
}

func (h ReadAccess) Receipt(scope TodoScope, command collaboration.Request, requestKey string, committed collaboration.Result) automation.Response {
	number := h.Store.PublicNumber(command.Repository, committed.Kind, committed.ID)
	obj := Object{Kind: committed.Kind, Space: command.Repository, ID: committed.ID, Number: number}
	if number == 0 {
		return Error("published_object_unavailable")
	}
	if scope.Local {
		return ObjectOK(Data{"instanceId": scope.Instance, "requestKey": requestKey, "kind": obj.Kind, "number": number, "ref": obj.Ref(scope.Instance), "revision": committed.Revision, "replayed": scope.Replayed, "address": DiscussionAddress(obj, scope.Instance, scope.Aliases[obj.Space])})
	}
	return Response(map[string]any{"schemaVersion": 1, "status": "completed", "instanceId": scope.Instance,
		"requestKey": requestKey, "kind": obj.Kind, "number": number, "ref": obj.Ref(scope.Instance), "revision": committed.Revision}, true)
}
