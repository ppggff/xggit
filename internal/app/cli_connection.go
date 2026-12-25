package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"xggit/internal/agentguide"
	"xggit/internal/automation"
	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
)

func cliPath() string {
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

func (a *App) cliInstance() (string, error) {
	if a.collaboration.store == nil {
		return "", errors.New("协作存储不可用")
	}
	return a.collaboration.store.PublicIdentity()
}

func (a *App) executeCLI(req automation.Request) automation.Response {
	instance, err := a.cliInstance()
	if err != nil {
		return cliFailure("instance_unavailable", err)
	}
	if req.Protocol != automation.CLIProtocol || req.Instance != instance || req.Run != a.commandRun() {
		return automationError("connection_changed")
	}
	store := a.collaboration.store
	switch req.Method {
	case "cli.status":
		var grant collaboration.Grant
		var author *collaboration.CLIAuthorIdentity
		if req.Grant != "" {
			grant, author, err = store.AuthenticateCLI(req.Grant, req.Author)
			if err != nil {
				return cliFailure("permission_denied", err)
			}
		}
		return automationResponse(a.cliStatus(instance, grant, author), true)
	case "cli.ai.register":
		author, err := store.RegisterCLIAuthor(req.Grant, req.AuthorHash, req.Name)
		if err != nil {
			return cliAuthorError(err)
		}
		return automationResponse(author, true)
	case "cli.ai.rename":
		author, err := store.RenameCLIAuthor(req.Grant, req.Author, req.Name)
		if err != nil {
			return cliAuthorError(err)
		}
		return automationResponse(author, true)
	case "cli.todo.list", "cli.todo.show", "cli.todo.create", "cli.todo.reply", "cli.todo.update":
		return a.executeCLITodo(instance, req)
	}
	return automationError("invalid_arguments")
}

func cliFailure(code string, err error) automation.Response {
	return automation.Response{Error: &automation.Error{Code: code, Message: err.Error()}}
}

func cliAuthorError(err error) automation.Response {
	switch {
	case errors.Is(err, collaboration.ErrCLIClient), errors.Is(err, collaboration.ErrCLIAuthor):
		return cliFailure("permission_denied", err)
	case errors.Is(err, collaboration.ErrCLIName), errors.Is(err, collaboration.ErrCLIKey):
		return cliFailure("invalid_arguments", err)
	default:
		return automationError("author_save_failed")
	}
}

type cliRepository struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Opened bool   `json:"opened"`
}

func (a *App) cliStatus(instance string, grant collaboration.Grant, author *collaboration.CLIAuthorIdentity) map[string]any {
	v := map[string]any{"schemaVersion": 1, "status": "completed", "protocol": automation.CLIProtocol, "instanceId": instance, "runId": a.commandRun(),
		"appVersion": buildinfo.Version, "build": buildinfo.Build, "channel": buildinfo.Channel, "authenticated": grant.ID != ""}
	if grant.ID == "" {
		return v
	}
	opened := map[string]bool{}
	for _, s := range a.sessions.All() {
		opened[a.collaborationSpace(s)] = true
	}
	repos := []cliRepository{}
	if a.catalog.Store() != nil {
		for id, entry := range a.catalog.Store().Snapshot().Entries {
			if !entry.Archived && grant.Allows(id) {
				repos = append(repos, cliRepository{ID: id, Name: entry.Name, Opened: opened[id]})
			}
		}
	}
	slices.SortFunc(repos, func(a, b cliRepository) int { return strings.Compare(a.ID, b.ID) })
	v["client"] = map[string]string{"id": grant.ID, "displayName": grant.Name, "access": grant.CLIAccess}
	v["repositories"] = repos
	v["author"] = author
	v["contentRead"] = a.prefs.AutomationContentRead
	v["gitRead"] = true
	v["uiCollaboration"] = true
	return v
}

func (a *App) cliConnectionText() (string, error) {
	instance, err := a.cliInstance()
	if err != nil || instance == "" || cliPath() == "" {
		return "", errors.New("CLI 实例连接信息不可用")
	}
	command := agentguide.Command(cliPath(), automationDirectory(), instance)
	text := command + " status --json"
	if s := a.current(); s != nil && s.current() != nil {
		space, target := a.collaborationSpace(s), s.current().todoListValue().Selected
		kind, id := "todo", target
		if thread, ok := strings.CutPrefix(target, "thread:"); ok {
			kind, id = "thread", thread
		}
		if number := a.collaboration.store.PublicNumber(space, kind, id); number != 0 {
			alias := ""
			if a.catalog.Store() != nil {
				alias = a.catalog.Store().Snapshot().CLINames()[space]
			}
			text += "\n# " + discussionAddress(cliObject{kind: kind, space: space, number: number}, instance, alias)
		}
	}
	return text, nil
}

func (a *App) cliAgentCommand() (string, error) {
	instance, err := a.cliInstance()
	if err != nil || instance == "" || cliPath() == "" {
		return "", errors.New("CLI 实例连接信息不可用")
	}
	return agentguide.Command(cliPath(), automationDirectory(), instance), nil
}
