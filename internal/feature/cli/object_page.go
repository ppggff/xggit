package cli

import (
	"slices"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/historyread"
)

type ObjectPage struct {
	ID, Worktree, EmptyTree                         string
	Instance                                        uint64
	Table, Source, Diff, HasFiles, Todo, Discussion bool
	Pending, Foreground, Hidden                     bool
}

type ObjectHistoryRows struct {
	Summary Data
	List    func(Data, string, int)
}

// All readers are synchronous. The history and file callbacks borrow the
// published row order rather than recomputing a selection from a raw index.
type PageReads[O any] struct {
	Displayed        func() ReadingAddress
	Selection, Focus func() string
	History          func() ObjectHistoryRows
	Files            func() ObjectFiles
	Comparison       func() O
	Groups           func() []MarkGroup
	Mark             func(MarkGroup) automation.Response
	Panel            func() bool
	Viewport         func(Data, address.Address) automation.Response
	Body             func(Data, address.Address, string, int) error
}

func (p ObjectPage) links(out Data, instance string, t address.Address, repo WindowRepository, displayed func() ReadingAddress, selection func() string) {
	out["repo"] = repo
	out["repoId"] = repo.ID
	out["sourceId"] = repo.Source
	out["worktree"] = p.Worktree
	out["address"] = t.String()
	base := t.Child("tabs/" + p.ID)
	regions := Data{}
	add := func(n string) { regions[n] = base.Child(base.Path + "/" + n).String() }
	if p.Table {
		add("list")
		add("query")
		add("summary")
	}
	if p.Diff || p.Source {
		add("viewer")
	}
	if p.Todo {
		add("discussion")
	}
	if p.HasFiles {
		add("files")
	}
	out["regions"] = regions
	links := Data{"page": base.String(), "tabs": t.Child("tabs").String(), "history": t.Child("history").String(), "latest": t.Child("history/latest").String()}
	if p.Table {
		links["selection"] = base.Child(base.Path + "/list/selection").String()
	}
	if current, ok := out["displayedTarget"].(map[string]any); ok {
		if ref, ok := current["ref"].(string); ok {
			fields := strings.Split(ref, ":")
			if len(fields) == 5 {
				links["displayed"] = address.Address{Repo: repo.Alias, Space: "collab", Path: fields[3] + "/" + fields[4]}.With("instance", instance).With("space", repo.ID).String()
			}
		} else if !p.Pending {
			target := displayed()
			if historyread.FixedRevision(target.Commit) {
				links["commit"] = GitAddress(repo.Repository, "commit/"+target.Commit).String()
			}
			if loc, ok := target.FixedAddress(repo.Repository, p.EmptyTree); ok {
				links["displayed"] = loc.String()
			}
		}
	}
	out["relations"] = links
	if p.Foreground {
		out["selectionToken"] = selection()
	}

}

func (h PageReads[O]) DescribePage(req automation.Request, r automation.ObjectRequest, t address.Address, repo WindowRepository, region string, p ObjectPage, u automation.Response) automation.Response {
	if u.Error != nil {
		return u
	}
	out := ObjectMap(u)
	p.links(out, req.Instance, t, repo, h.Displayed, h.Selection)
	var table ObjectHistoryRows
	if p.Table && (region == "query" || region == "list" || strings.HasPrefix(region, "list/") || slices.Contains(r.Include, "history")) {
		table = h.History()
		history := table.Summary
		if region == "query" {
			out["query"] = history
		}
		if slices.Contains(r.Include, "history") {
			out["historyWindow"] = history["window"]
		}
		if region != "query" || slices.Contains(r.Include, "history") {
			out["history"] = history
		}
	}

	var list ObjectFiles
	if region == "files" || region == "files/items" || region == "files/selection" || slices.Contains(r.Include, "files") {
		list = h.Files()
	}
	for _, field := range r.Include {
		switch field {
		case "focus":
			if out["focus"] == nil {
				out["focus"] = "unknown"
			}
		case "files":
			out["files"] = list.Summary()
		case "comparison":
			out["comparison"] = h.Comparison()
		case "diff":
			if p.Diff {
				out["diff"] = h.Displayed().ViewTarget
			}
		}
	}
	switch region {
	case "", "current", "summary", "viewer", "history":
	case "query", "list", "list/items", "list/selection", "list/current", "list/cursor":
		if !p.Table {
			return Error("unsupported_page")
		}
		if region != "query" {
			table.List(out, region, r.Limit)
		}
	case "files", "files/items", "files/selection":
		return list.Items(out, r, repo, req.Run, t.String(), p.ID, region, p.Instance)

	case "focus":
		out["focus"] = h.Focus()
	case "discussion":
		out["discussion"] = Data{"open": p.Discussion}
	case "comparison":
		out["comparison"] = h.Comparison()
	case "marks":
		items := []any{}
		for _, group := range h.Groups() {
			items = append(items, ObjectMap(h.Mark(group))["group"])
		}
		return ObjectOK(Data{"items": items, "markCount": out["markCount"], "viewToken": out["viewToken"], "address": t.String()})
	case "selection", "viewer/selection", "viewer/old/selection", "viewer/new/selection", "viewer/lines", "viewer/visible", "visible":
		if !p.Foreground {
			return Error("view_not_foreground")
		}
		if h.Panel() || p.Hidden || p.Pending {
			return Error("reading_pending")
		}
		if strings.HasSuffix(region, "visible") {
			return h.Viewport(out, t)
		}
		if err := h.Body(out, t, region, r.Around); err != nil {
			return Failure(err.Error(), err)
		}
	default:
		return Error("invalid_target")
	}
	return ObjectOK(out)
}
