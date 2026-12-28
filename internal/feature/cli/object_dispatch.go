package cli

import (
	"fmt"
	"slices"
	"xggit/internal/address"
	"xggit/internal/automation"
)

// These ports are borrowed for a single owner-thread dispatch. Only the
// detached Git plan passes to a background reader.
type ObjectDispatch struct {
	Enabled    bool
	Identity   func(automation.Request) automation.Response
	Check      func(automation.ObjectRequest) *automation.Response
	App        func(automation.Request, automation.ObjectRequest, address.Address) automation.Response
	Result     func(automation.Request, string) automation.Response
	Repository func(string) (WindowRepository, error)
	Panel      func() bool
	Submit     SubmitObject
	UI, Collab func(automation.Request, automation.ObjectRequest, address.Address, WindowRepository) automation.Response
	Git        func(automation.ObjectRequest, address.Address, WindowRepository) automation.Response
}

func ObjectAccess(req automation.Request, enabled bool, identity func(automation.Request) automation.Response) automation.Response {
	if !req.Local || !enabled {
		return Error("access_disabled")
	}
	return identity(req)
}

func objectAddress(r automation.ObjectRequest, t address.Address, lookup func(string) (WindowRepository, error)) (WindowRepository, address.Address, automation.Response) {
	key := t.Repo
	if sid := t.Get("source"); sid != "" && key != "" {
		key = sid
	}
	repo, err := lookup(key)
	if err != nil {
		if t.Space == "ui" && t.Repo == "" && t.Path == "" && (r.Action == "inspect" || r.Action == "read") {
			return WindowRepository{}, t, ObjectOK(Data{"readiness": "unavailable", "reason": "no_active_repo"})
		}
		return WindowRepository{}, t, Failure("repository_unavailable", err)
	}
	if t.Get("source") != "" && (repo.Source != t.Get("source") || t.Repo != "" && t.Repo != repo.Alias && t.Repo != repo.ID && t.Repo != repo.Source && t.Repo != repo.Location) {
		return WindowRepository{}, t, Error("source_changed")
	}
	if location := t.Get("worktree"); location != "" && repo.Location != location {
		if !slices.Contains(repo.Worktrees, location) || slices.Contains(repo.Worktrees, t.Repo) {
			return WindowRepository{}, t, Error("worktree_unavailable")
		}
		repo.Location = location
	}
	if repo.Opened && repo.tab.HasRepo && repo.tab.Location != repo.Location && (t.Space == "ui" || r.Action == "open" || r.Action == "mark") {
		return WindowRepository{}, t, Error("different_worktree")
	}
	t.Repo = repo.Alias
	if repo.Multiple {
		t = t.With("source", repo.Source)
	}
	if len(repo.Worktrees) > 1 && t.Space == "git" {
		t = t.With("worktree", repo.Location)
	}

	return repo, t, automation.Response{}
}

func (h ObjectDispatch) Dispatch(req automation.Request, r automation.ObjectRequest, t address.Address) automation.Response {
	if failure := ObjectAccess(req, h.Enabled, h.Identity); failure.Error != nil {
		return failure
	}
	if (r.View != "" || r.Selection != "") && (r.Action != "open" && r.Action != "mark" && r.Action != "select") {
		if err := h.Check(r); err != nil {
			return *err
		}
	}
	if t.Space == "app" {
		return DescribeResponse(r, t, h.App(req, r, t))
	}
	if t.Space == "ui" && t.Path == "result" && r.Action == "result" {
		return h.Result(req, t.Get("id"))
	}
	repo, t, failed := objectAddress(r, t, h.Repository)
	if failed.Error != nil || len(failed.Data) != 0 {
		return failed
	}
	if r.Action == "open" || r.Action == "select" || r.Action == "mark" {
		if !repo.Opened && t.Space == "ui" && t.Path == "repository" {
			if r.View != "" || r.Selection != "" {
				if f := h.Check(r); f != nil {
					return *f
				}
			}
			if h.Panel() {
				return Error("modal_open")
			}
			return h.Submit("catalog.activate", ObjectInput{Repository: repo.Source}, t.String())
		}
		if !repo.Opened || !repo.tab.HasPage {
			return Error("repository_not_open")
		}
		if !repo.Active && !(t.Space == "ui" && t.Path == "repository") {
			return Failure("different_repository", fmt.Errorf("switch repository first: repo switch %s", repo.Alias))
		}
		if err := h.Check(r); err != nil {
			return *err
		}
	}
	switch t.Space {
	case "ui":
		if !repo.Opened || !repo.tab.HasPage {
			return Error("repository_not_open")
		}
		if t.Path == "history/latest" && (r.Action == "read" || r.Action == "resolve" || r.Action == "inspect") {
			// A stale or paged main view cannot answer this by inspecting row zero.
			r.Limit = 1
			t = t.Child("commits")
			t.Space = "git"
			return h.Git(r, t, repo)
		}
		return DescribeResponse(r, t, h.UI(req, r, t, repo))
	case "collab":
		return DescribeResponse(r, t, h.Collab(req, r, t, repo))
	case "git":
		if r.Action != "open" && r.Action != "read" && r.Action != "resolve" && r.Action != "inspect" && r.Action != "mark" {
			return BadObject("use read, inspect, resolve or open")
		}
		return h.Git(r, t, repo)
	}
	return Error("invalid_target")

}

func ObjectReadFailure(err error) automation.Response {
	switch err.Error() {
	case "cursor_expired", "path_unavailable", "source_changed", "lines_unavailable", "source_unavailable", "not_found", "invalid_side", "line_too_large", "offset_out_of_range", "binary_or_non_utf8", "capability_unavailable", "source_too_large":
		return Failure(err.Error(), err)
	}
	return Failure("source_unavailable", err)
}

func (plan *GitPlan) Describe(response automation.Response) automation.Response {
	r := plan.Request
	if r.Action != "inspect" {
		return response
	}
	original, _ := address.Parse(r.URI)
	if original.Space == "ui" {
		original.Repo = plan.Repo.Alias
		return DescribeResponse(r, original, response)
	}
	return DescribeResponse(r, plan.Target, response)
}
