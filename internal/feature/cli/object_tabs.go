package cli

import (
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
)

// Tab positions remain valid only for this synchronous dispatch. A tab
// caption and its reading are requested separately so that command planning
// does not need to render every page.
type ObjectTabs struct {
	Count, Selected int
	ID              func(int) string
	Caption         func(int) (kind, title string)
}

func (tabs ObjectTabs) position(id string) int {
	for i := tabs.Count - 1; i >= 0; i-- {
		if tabs.ID(i) == id {
			return i
		}
	}
	return -1
}

type ObjectNavigation struct {
	Page    string
	Table   bool
	Commit  func(prev bool) (oid string, comparison bool)
	File    func(prev bool) (path, code string)
	Pending func() bool
}

func (tabs ObjectTabs) Route(r automation.ObjectRequest, t address.Address, repo WindowRepository,
	n ObjectNavigation, submit SubmitObject, read func(index int, region string) automation.Response) automation.Response {
	if r.Action == "open" || r.Action == "select" {
		id, args, failure := n.commandFor(t, repo, tabs)
		if failure.Error != nil {
			return failure
		}
		return submit(id, args, t.String())
	}
	if r.Action != "inspect" && r.Action != "read" && r.Action != "resolve" {
		return BadObject("unsupported UI action")
	}
	region := t.Path
	if region == "tabs" {
		pages := make([]Data, 0, tabs.Count)
		for i := range tabs.Count {
			id := tabs.ID(i)
			kind, title := tabs.Caption(i)
			pages = append(pages, Data{"id": id, "kind": kind, "title": title, "active": tabs.Selected == i, "address": t.Child("tabs/" + id).String()})
		}
		return ObjectOK(Data{"items": pages, "complete": true, "repository": repo})
	}
	index := tabs.Selected
	if slug, ok := strings.CutPrefix(region, "tabs/"); ok {
		key, rest, _ := strings.Cut(slug, "/")
		index, region = tabs.position(key), rest
	} else if region == "history" || region == "history/latest" {
		index = 0
	} else {
		region = strings.TrimPrefix(region, "current/")
	}
	if index < 0 || index >= tabs.Count {
		return Error("not_found")
	}
	return read(index, region)
}
func (n ObjectNavigation) commandFor(t address.Address, repo WindowRepository, tabs ObjectTabs) (string, ObjectInput, automation.Response) {
	args := ObjectInput{Repository: repo.Source, Page: n.Page}
	id := ""
	switch t.Path {
	case "repository":
		id = "repo.activate"
		args.Page = ""
	case "history":
		id = "history.main"
		args = ObjectInput{}
	case "history/latest":
		id = "history.latest"
	case "history/next", "history/prev":
		if !n.Table {
			return "", ObjectInput{}, Error("unsupported_page")
		}
		oid, comparison := n.Commit(t.Path == "history/prev")
		if oid == "" {
			return "", ObjectInput{}, Error("end_of_window")
		}
		if comparison {
			id, args.Target = "comparison.inspect", oid
		} else {
			id, args.Mode, args.Cursor = "history.select", "replace", oid
			args.Commits = []string{oid}
		}
	case "back", "forward":
		id = "navigation." + t.Path
		args = ObjectInput{}
	case "current/top":
		id = "page.top"
	case "current/refresh":
		id = "page.refresh"
	case "workspace":
		id = "workspace.open"
	case "current/files", "current/files/next", "current/files/prev":
		id = "file.select"
		args.Path = t.Get("path")
		if t.Path != "current/files" {
			path, code := n.File(strings.HasSuffix(t.Path, "/prev"))
			if code != "" {
				return "", ObjectInput{}, Error(code)
			}
			args.Path = path
		}
		if args.Path == "" || n.Pending() {
			return "", ObjectInput{}, Error("target_unavailable")
		}
	default:
		if !strings.HasPrefix(t.Path, "tabs/") {
			return "", ObjectInput{}, BadObject("use ui/history/latest or ui/tabs/ID")
		}
		key := strings.TrimPrefix(t.Path, "tabs/")
		if tabs.position(key) < 0 {
			return "", ObjectInput{}, Error("not_found")
		}
		id = "page.activate"
		args = ObjectInput{Page: key}
	}
	return id, args, automation.Response{}
}
