package cli

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
)

type Build struct{ Version, Build, Channel string }

func (repos Repositories) Application(req automation.Request, r automation.ObjectRequest, t address.Address, build Build, panel func() bool, reports func() (bool, bool), submit SubmitObject) automation.Response {

	if r.Action == "alias" && t.Path == "repositories" {
		repo, err := repos.Resolve(t.Get("id"))
		if err != nil {
			return Failure("repository_unavailable", err)
		}
		if panel() || t.Get("id") == "" || !address.Alias(t.Get("name")) {
			return BadObject("close panels and specify repo alias OLD NEW")
		}
		return submit("catalog.edit", ObjectInput{Repository: repo.ID, Target: t.Get("name")}, t.String())
	}
	if r.Action != "read" && r.Action != "inspect" && r.Action != "resolve" {
		return BadObject("application objects are read-only")
	}
	switch t.Path {
	case "", "info":
		v := Data{"appVersion": build.Version, "build": build.Build, "channel": build.Channel, "protocol": automation.CLIProtocol, "instanceId": req.Instance, "runId": req.Run, "address": "xggit://app/info", "actions": []string{"inspect", "read"}}
		usage, feedback := reports()
		v["usageActive"] = usage
		v["feedback"] = Data{"enabled": feedback, "localOnly": true, "help": "feedback --help"}
		if t.Get("brief") == "" {
			v["repositories"] = repos
		}
		return ObjectOK(v)
	case "repositories":
		if key := t.Get("id"); key != "" {
			one, err := repos.Resolve(key)
			if err != nil {
				return Failure("repository_unavailable", err)
			}
			return ObjectOK(Data{"repository": one})
		}
		if dir := t.Get("path"); dir != "" {
			var best WindowRepository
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
				return Error("repository_unavailable")
			}
			return ObjectOK(Data{"repository": best})
		}
		if t.Get("opened") == "true" {
			repos = slices.DeleteFunc(slices.Clone(repos), func(v WindowRepository) bool { return !v.Opened })
		}
		return ObjectOK(Data{"items": repos, "address": t.String(), "complete": true})
	}
	return Error("invalid_target")
}

func (h ReadAccess) Collaboration(req automation.Request, r automation.ObjectRequest, t address.Address, repo WindowRepository,
	submit SubmitObject, open func(automation.Request, string) automation.Response, execute func(string, automation.Request) automation.Response) automation.Response {
	if r.Action != "read" && r.Action != "inspect" && r.Action != "open" && r.Action != "resolve" {
		return BadObject("unsupported collaboration action")
	}
	if t.Get("space") != "" && t.Get("space") != repo.ID || t.Get("instance") != "" && t.Get("instance") != req.Instance {
		return Error("target_changed")
	}
	if t.Path == "authors" && (r.Action == "read" || r.Action == "inspect") {
		return ObjectOK(Data{"items": h.Store.MentionableAuthors(repo.ID)})
	}
	if t.Path == "receipt" && (r.Action == "read" || r.Action == "inspect") && t.Get("key") != "" {
		result, ok := h.Store.LocalReceipt(repo.ID, t.Get("key"))
		if !ok {
			return Error("not_found")
		}
		return h.Receipt(TodoScope{Local: true, Instance: req.Instance, Aliases: map[string]string{repo.ID: repo.Alias}}, collaboration.Request{Repository: repo.ID}, t.Get("key"), result)
	}
	args := automation.TodoRequest{Repository: repo.ID, Limit: r.Limit, Cursor: r.Cursor}
	req.Method = "cli.todo.list"
	if t.Path != "todos" && t.Path != "threads" {
		ref, err := DiscussionRef(t, repo.ID, req.Instance)
		if err != nil {
			return Failure("invalid_target", err)
		}
		if r.Action == "open" {
			return open(req, ref)
		}
		req.Method = "cli.todo.show"
		args.Target = ref
	} else if r.Action == "open" {
		return submit("todo.open", ObjectInput{Page: repo.tab.Page, Repository: repo.Source}, t.String())
	} else if t.Path == "threads" {
		args.Kind = "thread"
	} else {
		args.Kind = "todo"
	}
	req.Arguments, _ = json.Marshal(args)
	v := execute(req.Instance, req)
	if v.Error != nil {
		return v
	}
	out := ObjectMap(v)
	out["address"] = t.With("instance", req.Instance).With("space", repo.ID).String()
	return ObjectOK(out)
}
