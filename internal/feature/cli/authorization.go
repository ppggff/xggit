package cli

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
)

// Scope is a snapshot of the grant at admission. ActorLive still checks
// the live authority before each late disclosure or navigation.
type Scope struct {
	id       string
	revision uint64
	write    bool
	allows   func(string) bool
}

func (g Scope) CanWrite() bool          { return g.write }
func (g Scope) Revision() uint64        { return g.revision }
func (g Scope) Allows(repo string) bool { return g.allows != nil && g.allows(repo) }
func (g Scope) Actor(author *collaboration.CLIAuthorIdentity) collaboration.Actor {
	if author == nil {
		return collaboration.Actor{}
	}
	return collaboration.Actor{ID: author.ID, ClientID: g.id, PublicNumber: author.Number, Name: author.DisplayName, Kind: "agent"}
}
func (g Scope) Active(repo string, catalog *repocatalog.Store) bool {
	return catalog != nil && g.Allows(repo) && active(catalog.Snapshot(), repo)
}
func active(c repocatalog.Catalog, id string) bool {
	e, ok := c.Entries[id]
	return ok && !e.Archived
}

// ForRepository permits only a read of the already admitted object.
func ForRepository(repo string) Scope {
	return Scope{allows: func(id string) bool { return id == repo }}
}

func FromGrant(g collaboration.Grant) Scope {
	return Scope{g.ID, g.Revision, g.CLIAccess == collaboration.CLICollaborate, g.Allows}
}

func writesTodo(method string) bool {
	return method == "cli.todo.create" || method == "cli.todo.reply" || method == "cli.todo.update"
}

type Authors interface {
	AuthenticateCLI(string, string) (collaboration.Grant, *collaboration.CLIAuthorIdentity, error)
	LocalAuthor(bool) (collaboration.CLIAuthorIdentity, error)
	CLIAuthorAllowed(string, string, string, uint64) bool
	CLIAuthorMayNavigate(string, string, string, uint64) bool
}

func Authorize(req automation.Request, store Authors, enabled bool, catalog *repocatalog.Store) (Scope, *collaboration.CLIAuthorIdentity, error) {
	if !req.Local {
		g, author, err := store.AuthenticateCLI(req.Grant, req.Author)
		return FromGrant(g), author, err
	}
	if !enabled || catalog == nil {
		return Scope{}, nil, collaboration.ErrCLIClient
	}
	snapshot := catalog.Snapshot()
	scope := Scope{id: collaboration.LocalCLI, write: true, allows: func(id string) bool { return active(snapshot, id) }}
	author, err := store.LocalAuthor(writesTodo(req.Method))
	return scope, &author, err
}

func ActorLive(actor collaboration.Actor, repo string, revision uint64, navigationRequired bool, store Authors, enabled bool, catalog *repocatalog.Store) bool {
	if actor.ClientID == collaboration.LocalCLI {
		return catalog != nil && enabled && actor.ID == collaboration.LocalCLI && active(catalog.Snapshot(), repo)
	}
	if navigationRequired {
		return store.CLIAuthorMayNavigate(actor.ClientID, actor.ID, repo, revision)
	}
	return store.CLIAuthorAllowed(actor.ClientID, actor.ID, repo, revision)
}

// FreezeLocal resolves shorthand once, on the owner thread. A caller's
// pinned view or source is never replaced with the current selection.
func FreezeLocal(req *automation.Request, discussion func(string, string) (string, error), repository func(string) (string, error), view func(bool) (string, automation.Response)) automation.Response {
	var value any
	var repo *string
	switch {
	case strings.HasPrefix(req.Method, "cli.todo."):
		r, err := automation.DecodeTodoRequest(*req)
		if err != nil {
			return Error("invalid_arguments")
		}
		for _, field := range []*string{&r.Target, &r.Parent} {
			if !strings.HasPrefix(*field, "xggit://") {
				continue
			}
			ref, err := discussion(*field, req.Instance)
			if err != nil {
				return Failure("invalid_target", err)
			}
			*field = ref
		}
		if r.Repository == "" && (strings.HasPrefix(r.Target, "xggit:") || strings.HasPrefix(r.AtRef, "xggit:")) {
			req.Arguments, _ = json.Marshal(r)
			return automation.Response{}
		}
		value, repo = &r, &r.Repository
	case req.Method == "cli.git.read":
		r, err := automation.DecodeGitRequest(*req)
		if err != nil {
			return Error("invalid_arguments")
		}
		if r.AtRef != "" {
			return automation.Response{}
		}
		value, repo = &r, &r.Repository
	case strings.HasPrefix(req.Method, "cli.ui."):
		r, err := automation.DecodeUIRequest(*req)
		if err != nil {
			return Error("invalid_arguments")
		}
		if r.View == "" && (req.Method == "cli.ui.show" || req.Method == "cli.ui.mark.set" || req.Method == "cli.ui.find") {
			token, failure := view(r.Find != nil)
			if failure.Error != nil {
				return failure
			}
			r.View = token
			req.Arguments, _ = json.Marshal(r)
		}
		return automation.Response{}
	default:
		return Error("invalid_arguments")
	}
	target, err := repository(*repo)
	if err != nil {
		return Failure("repository_unavailable", err)
	}
	*repo = target
	req.Arguments, _ = json.Marshal(value)
	return automation.Response{}
}
