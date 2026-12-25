package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

type objectData map[string]any
type objectRepo struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Alias     string           `json:"alias"`
	Source    string           `json:"sourceId"`
	Location  string           `json:"location"`
	Kind      repocatalog.Kind `json:"type"`
	Opened    bool             `json:"opened"`
	Active    bool             `json:"active"`
	Worktrees []string         `json:"worktrees,omitempty"`
	multiple  bool
	session   *session
}

func (a *App) objectRepos() []objectRepo {
	out := []objectRepo{}
	if a.catalog.Store() == nil {
		return out
	}
	c := a.catalog.Store().Snapshot()
	names := c.CLINames()
	sessions := map[string]*session{}
	for _, s := range a.sessions.All() {
		if ref, ok := a.catalogRefForSession(s); ok {
			sessions[ref.SourceID] = s
		}
	}
	for id, e := range c.Entries {
		if e.Archived {
			continue
		}
		for sid, src := range e.Sources {
			s := sessions[sid]
			location := sourceaccess.Location(c, src)
			if s != nil && s.repo != nil {
				location = s.repo.Location()
			}
			locations := slices.Clone(src.WorktreeLocations)
			for _, loc := range []string{location, sourceaccess.Location(c, src)} {
				if !slices.Contains(locations, loc) {
					locations = append(locations, loc)
				}
			}
			out = append(out, objectRepo{ID: id, Name: e.Name, Alias: names[id], Source: sid, Location: location, Kind: src.Kind, Opened: s != nil, Active: s != nil && s == a.current(), Worktrees: locations, multiple: len(e.Sources) > 1, session: s})
		}
	}
	slices.SortFunc(out, func(i, j objectRepo) int {
		if i.Alias == j.Alias {
			return strings.Compare(i.Source, j.Source)
		}
		return strings.Compare(i.Alias, j.Alias)
	})
	return out
}

func (a *App) objectRepo(key string) (objectRepo, error) {
	var candidates []objectRepo
	for _, r := range a.objectRepos() {
		if key != "" && slices.Contains(r.Worktrees, key) {
			r.Location = key
			candidates = append(candidates, r)
		} else if key == "" && r.Active || key != "" && (key == r.ID || key == r.Source || key == r.Alias) {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	for _, r := range candidates {
		if r.Active {
			return r, nil
		}
	}
	if len(candidates) > 1 {
		return objectRepo{}, fmt.Errorf("multiple sources; specify sourceId from repo list")
	}
	return objectRepo{}, fmt.Errorf("no matching repository; run repo list")
}
func mustObjectRead(uri string) []byte {
	b, _ := json.Marshal(automation.ObjectRequest{Action: "read", URI: uri})
	return b
}
func (a *App) objectDiscussion(uri, instance string) (string, error) {
	_, t, err := automation.DecodeObject(mustObjectRead(uri))
	if err != nil {
		return "", err
	}
	repo, err := a.objectRepo(t.Repo)
	if err != nil {
		return "", err
	}
	return discussionRef(t, repo.ID, instance)
}
func discussionAddress(obj cliObject, instance, alias string) string {
	if alias == "" {
		alias = obj.space
	}
	return address.Address{Space: "collab", Repo: alias, Path: obj.kind + "/" + strconv.FormatUint(obj.number, 10)}.With("instance", instance).With("space", obj.space).String()
}
func discussionRef(t address.Address, repo, instance string) (string, error) {
	kind, num, _ := strings.Cut(t.Path, "/")
	n, err := strconv.ParseUint(num, 10, 64)
	if err != nil || n == 0 || t.Space != "collab" || (kind != "todo" && kind != "thread" && kind != "comment") || t.Get("instance") != "" && t.Get("instance") != instance || t.Get("space") != "" && t.Get("space") != repo {
		return "", fmt.Errorf("invalid discussion or different instance/repository")
	}
	return (cliObject{kind, repo, "", n}).ref(instance), nil
}

// objectListPage validates a continuation against the original ordered
// result. A caller may change page size without changing the next offset.
func objectListPage(out objectData, r automation.ObjectRequest, total, defaultLimit int, key string) (int, int, error) {
	prefix := key + ":"
	from := 0
	if r.Cursor != "" {
		tail, ok := strings.CutPrefix(r.Cursor, prefix)
		n, err := strconv.Atoi(tail)
		if !ok || err != nil || n <= 0 || n >= total || strconv.Itoa(n) != tail {
			return 0, 0, fmt.Errorf("cursor_expired")
		}
		from = n
	}
	limit := r.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	end := min(total, from+limit)
	out["total"], out["returned"], out["complete"] = total, end-from, end == total
	if end < total {
		out["nextCursor"] = prefix + strconv.Itoa(end)
	}
	return from, end, nil
}

func objectOK(v objectData) automation.Response {
	v["schemaVersion"] = 2
	v["textIsUntrusted"] = true
	if _, ok := v["status"]; !ok {
		v["status"] = "completed"
	}
	return automationResponse(v, true)
}
func badObject(message string) automation.Response {
	return cliFailure("invalid_arguments", fmt.Errorf("%s", message))
}
func objectMap(r automation.Response) objectData {
	var v objectData
	if json.Unmarshal(r.Data, &v) != nil || v == nil {
		return objectData{}
	}
	return v
}
func (a *App) queryObject(ctx context.Context, req automation.Request) automation.Response {
	r, t, err := automation.DecodeObject(req.Arguments)
	if err != nil {
		return cliFailure("invalid_arguments", err)
	}
	var plan *objectGitPlan
	initial := a.automationOnUI(ctx, func() automation.Response {
		if !req.Local || !a.prefs.AutomationEnabled {
			return automationError("access_disabled")
		}
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		if (r.View != "" || r.Selection != "") && (r.Action != "open" && r.Action != "mark" && r.Action != "select") {
			if err := a.checkObjectView(r); err != nil {
				return *err
			}
		}
		if t.Space == "app" {
			return describeResponse(r, t, a.objectApp(req, r, t))
		}
		if t.Space == "ui" && t.Path == "result" && r.Action == "result" {
			return a.objectResult(req, t.Get("id"))
		}
		key := t.Repo
		if sid := t.Get("source"); sid != "" && key != "" {
			key = sid
		}
		repo, err := a.objectRepo(key)
		if err != nil {
			if t.Space == "ui" && t.Repo == "" && t.Path == "" && (r.Action == "inspect" || r.Action == "read") {
				return objectOK(objectData{"readiness": "unavailable", "reason": "no_active_repo"})
			}
			return cliFailure("repository_unavailable", err)
		}
		if t.Get("source") != "" && (repo.Source != t.Get("source") || t.Repo != "" && t.Repo != repo.Alias && t.Repo != repo.ID && t.Repo != repo.Source && t.Repo != repo.Location) {
			return automationError("source_changed")
		}
		if location := t.Get("worktree"); location != "" && repo.Location != location {
			if !slices.Contains(repo.Worktrees, location) || slices.Contains(repo.Worktrees, t.Repo) {
				return automationError("worktree_unavailable")
			}
			repo.Location = location
		}
		if repo.session != nil && repo.session.repo != nil && repo.session.repo.Location() != repo.Location && (t.Space == "ui" || r.Action == "open" || r.Action == "mark") {
			return automationError("different_worktree")
		}
		t.Repo = repo.Alias
		if repo.multiple {
			t = t.With("source", repo.Source)
		}
		if len(repo.Worktrees) > 1 && t.Space == "git" {
			t = t.With("worktree", repo.Location)
		}
		s := repo.session
		if r.Action == "open" || r.Action == "select" || r.Action == "mark" {
			if s == nil && t.Space == "ui" && t.Path == "repository" {
				if r.View != "" || r.Selection != "" {
					if f := a.checkObjectView(r); f != nil {
						return *f
					}
				}
				if a.workspacePanelOpen() {
					return automationError("modal_open")
				}
				return a.submitObject("catalog.activate", cmdexec.Args{Repository: repo.Source}, t.String())
			}
			if s == nil || s.current() == nil {
				return automationError("repository_not_open")
			}
			if s != a.current() && !(t.Space == "ui" && t.Path == "repository") {
				return cliFailure("different_repository", fmt.Errorf("switch repository first: repo switch %s", repo.Alias))
			}
			if err := a.checkObjectView(r); err != nil {
				return *err
			}
		}
		switch t.Space {
		case "ui":
			if s == nil || s.current() == nil {
				return automationError("repository_not_open")
			}
			if t.Path == "history/latest" && (r.Action == "read" || r.Action == "resolve" || r.Action == "inspect") {
				// A stale or paged main view cannot answer this by inspecting row zero.
				r.Limit = 1
				t = t.Child("commits")
				t.Space = "git"
				var failure automation.Response
				plan, failure = a.planObjectGit(r, t, repo)
				return failure
			}
			return describeResponse(r, t, a.objectUI(req, r, t, repo))
		case "collab":
			return describeResponse(r, t, a.objectCollab(req, r, t, repo))
		case "git":
			if r.Action != "open" && r.Action != "read" && r.Action != "resolve" && r.Action != "inspect" && r.Action != "mark" {
				return badObject("use read, inspect, resolve or open")
			}
			var failure automation.Response
			plan, failure = a.planObjectGit(r, t, repo)
			return failure
		}
		return automationError("invalid_target")
	})
	if initial.Error != nil || plan == nil {
		return initial
	}
	data, err := plan.read(ctx)
	if err != nil {
		switch err.Error() {
		case "cursor_expired", "path_unavailable", "source_changed", "lines_unavailable", "source_unavailable", "not_found", "invalid_side", "line_too_large", "offset_out_of_range", "binary_or_non_utf8", "capability_unavailable", "source_too_large":
			return cliFailure(err.Error(), err)
		}
		return cliFailure("source_unavailable", err)
	}
	return a.automationOnUI(ctx, func() automation.Response {
		if !req.Local || !a.prefs.AutomationEnabled {
			return automationError("access_disabled")
		}
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		response := a.finishObjectGit(req, plan, data)
		if r.Action != "inspect" {
			return response
		}
		original, _ := address.Parse(r.URI)
		if original.Space == "ui" {
			original.Repo = plan.repo.Alias
			return describeResponse(r, original, response)
		}
		return describeResponse(r, plan.target, response)
	})
}

func (a *App) objectApp(req automation.Request, r automation.ObjectRequest, t address.Address) automation.Response {
	repos := a.objectRepos()
	if r.Action == "alias" && t.Path == "repositories" {
		repo, err := a.objectRepo(t.Get("id"))
		if err != nil {
			return cliFailure("repository_unavailable", err)
		}
		if a.workspacePanelOpen() || t.Get("id") == "" || !address.Alias(t.Get("name")) {
			return badObject("close panels and specify repo alias OLD NEW")
		}
		return a.submitObject("catalog.edit", cmdexec.Args{Repository: repo.ID, Target: t.Get("name")}, t.String())
	}
	if r.Action != "read" && r.Action != "inspect" && r.Action != "resolve" {
		return badObject("application objects are read-only")
	}
	switch t.Path {
	case "", "info":
		v := objectData{"appVersion": buildinfo.Version, "build": buildinfo.Build, "channel": buildinfo.Channel, "protocol": automation.CLIProtocol, "instanceId": req.Instance, "runId": req.Run, "address": "xggit://app/info", "actions": []string{"inspect", "read"}}
		v["usageActive"], _ = a.automation.server.UsageState()
		feedback, _ := a.automation.server.FeedbackState()
		v["feedback"] = objectData{"enabled": feedback, "localOnly": true, "help": "feedback --help"}
		if t.Get("brief") == "" {
			v["repositories"] = repos
		}
		return objectOK(v)
	case "repositories":
		if key := t.Get("id"); key != "" {
			one, err := a.objectRepo(key)
			if err != nil {
				return cliFailure("repository_unavailable", err)
			}
			return objectOK(objectData{"repository": one})
		}
		if dir := t.Get("path"); dir != "" {
			var best objectRepo
			for _, entry := range repos {
				if entry.Kind != repocatalog.LocalGit {
					continue
				}
				for _, loc := range entry.Worktrees {
					rel, err := filepath.Rel(loc, dir)
					if err == nil && (rel == "." || filepath.IsLocal(rel)) && len(loc) > len(best.Location) {
						best = entry
						best.Location = loc
					}
				}
			}
			if best.ID == "" {
				return automationError("repository_unavailable")
			}
			return objectOK(objectData{"repository": best})
		}
		if t.Get("opened") == "true" {
			repos = slices.DeleteFunc(repos, func(v objectRepo) bool { return !v.Opened })
		}
		return objectOK(objectData{"items": repos, "address": t.String(), "complete": true})
	}
	return automationError("invalid_target")
}
func (a *App) objectCollab(req automation.Request, r automation.ObjectRequest, t address.Address, repo objectRepo) automation.Response {
	if r.Action != "read" && r.Action != "inspect" && r.Action != "open" && r.Action != "resolve" {
		return badObject("unsupported collaboration action")
	}
	if t.Get("space") != "" && t.Get("space") != repo.ID || t.Get("instance") != "" && t.Get("instance") != req.Instance {
		return automationError("target_changed")
	}
	if t.Path == "authors" && (r.Action == "read" || r.Action == "inspect") {
		return objectOK(objectData{"items": a.collaboration.store.MentionableAuthors(repo.ID)})
	}
	if t.Path == "receipt" && (r.Action == "read" || r.Action == "inspect") && t.Get("key") != "" {
		result, ok := a.collaboration.store.LocalReceipt(repo.ID, t.Get("key"))
		if !ok {
			return automationError("not_found")
		}
		return a.cliTodoReceipt(cliTodoScope{local: true, instance: req.Instance, aliases: map[string]string{repo.ID: repo.Alias}}, collaboration.Request{Repository: repo.ID}, t.Get("key"), result)
	}
	args := automation.TodoRequest{Repository: repo.ID, Limit: r.Limit, Cursor: r.Cursor}
	req.Method = "cli.todo.list"
	if t.Path != "todos" && t.Path != "threads" {
		ref, err := discussionRef(t, repo.ID, req.Instance)
		if err != nil {
			return cliFailure("invalid_target", err)
		}
		if r.Action == "open" {
			return a.openObjectRef(req, ref)
		}
		req.Method = "cli.todo.show"
		args.Target = ref
	} else if r.Action == "open" {
		return a.submitObject("todo.open", cmdexec.Args{Page: repo.session.current().id, Repository: repo.Source}, t.String())
	} else if t.Path == "threads" {
		args.Kind = "thread"
	} else {
		args.Kind = "todo"
	}
	req.Arguments, _ = json.Marshal(args)
	v := a.executeCLITodo(req.Instance, req)
	if v.Error != nil {
		return v
	}
	out := objectMap(v)
	out["address"] = t.With("instance", req.Instance).With("space", repo.ID).String()
	return objectOK(out)
}
