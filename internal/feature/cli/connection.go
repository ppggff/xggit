package cli

import (
	"errors"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"xggit/internal/agentguide"
	"xggit/internal/automation"
	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
)

func Path() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "xggitctl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(executable), name)
}

// Clients is the synchronous author service. No UI request keeps these
// methods beyond the current call.
type Clients interface {
	AuthenticateCLI(string, string) (collaboration.Grant, *collaboration.CLIAuthorIdentity, error)
	RegisterCLIAuthor(string, string, string) (collaboration.CLIAuthorIdentity, error)
	RenameCLIAuthor(string, string, string) (collaboration.CLIAuthorIdentity, error)
}

func Connected(req automation.Request, instance string, run func() string) bool {
	return req.Protocol == automation.CLIProtocol && req.Instance == instance && req.Run == run()
}

func Serve(req automation.Request, instance string, run func() string, store Clients, todo func(string, automation.Request) automation.Response, status func(collaboration.Grant, *collaboration.CLIAuthorIdentity) map[string]any) automation.Response {
	if !Connected(req, instance, run) {
		return Error("connection_changed")
	}
	switch req.Method {
	case "cli.status":
		var err error
		var grant collaboration.Grant
		var author *collaboration.CLIAuthorIdentity
		if req.Grant != "" {
			grant, author, err = store.AuthenticateCLI(req.Grant, req.Author)
			if err != nil {
				return Failure("permission_denied", err)
			}
		}
		return Response(status(grant, author), true)
	case "cli.ai.register":
		author, err := store.RegisterCLIAuthor(req.Grant, req.AuthorHash, req.Name)
		if err != nil {
			return AuthorError(err)
		}
		return Response(author, true)
	case "cli.ai.rename":
		author, err := store.RenameCLIAuthor(req.Grant, req.Author, req.Name)
		if err != nil {
			return AuthorError(err)
		}
		return Response(author, true)
	case "cli.todo.list", "cli.todo.show", "cli.todo.create", "cli.todo.reply", "cli.todo.update":
		return todo(instance, req)
	}
	return Error("invalid_arguments")
}

type cliRepository struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Opened bool   `json:"opened"`
}

func ConnectionStatus(instance, run string, grant collaboration.Grant, author *collaboration.CLIAuthorIdentity, catalog *repocatalog.Store, contentRead bool, sessions iter.Seq[string]) map[string]any {
	v := map[string]any{"schemaVersion": 1, "status": "completed", "protocol": automation.CLIProtocol, "instanceId": instance, "runId": run,
		"appVersion": buildinfo.Version, "build": buildinfo.Build, "channel": buildinfo.Channel, "authenticated": grant.ID != ""}
	if grant.ID == "" {
		return v
	}
	opened := map[string]bool{}
	for id := range sessions {
		opened[id] = true
	}
	repos := []cliRepository{}
	if catalog != nil {
		for id, entry := range catalog.Snapshot().Entries {
			if !entry.Archived && grant.Allows(id) {
				repos = append(repos, cliRepository{ID: id, Name: entry.Name, Opened: opened[id]})
			}
		}
	}
	slices.SortFunc(repos, func(a, b cliRepository) int { return strings.Compare(a.ID, b.ID) })
	v["client"] = map[string]string{"id": grant.ID, "displayName": grant.Name, "access": grant.CLIAccess}
	v["repositories"] = repos
	v["author"] = author
	v["contentRead"] = contentRead
	v["gitRead"] = true
	v["uiCollaboration"] = true
	return v
}

func ConnectionText(command, instance string, catalog *repocatalog.Store, numberFor func(string, string, string) uint64, selection func() (string, string, bool)) string {
	text := command + " status --json"
	if space, target, ok := selection(); ok {
		kind, id := "todo", target
		if thread, ok := strings.CutPrefix(target, "thread:"); ok {
			kind, id = "thread", thread
		}
		if number := numberFor(space, kind, id); number != 0 {
			alias := ""
			if catalog != nil {
				alias = catalog.Snapshot().CLINames()[space]
			}
			text += "\n# " + DiscussionAddress(Object{Kind: kind, Space: space, Number: number}, instance, alias)
		}
	}
	return text
}

func AgentCommand(instance, directory string, err error) (string, error) {
	path := Path()
	if err != nil || instance == "" || path == "" {
		return "", errors.New("CLI 实例连接信息不可用")
	}
	return agentguide.Command(path, directory, instance), nil
}

// SourceIdentity checks the local instance before probing the current
// run. Keep an unavailable instance distinct from a replaced connection.
func SourceIdentity(req automation.Request, instance func() (string, error), run func() string) automation.Response {
	id, err := instance()
	if err != nil {
		return Error("instance_unavailable")
	}
	if !Connected(req, id, run) {
		return Error("connection_changed")
	}
	return automation.Response{}
}
