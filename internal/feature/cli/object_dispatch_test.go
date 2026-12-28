package cli

import (
	"errors"
	"slices"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestObjectRepositoriesResolveRegisteredAndLiveWorktrees(t *testing.T) {
	c, id := sourceCatalog(t)
	if got := CatalogRepositories(nil, nil); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
	repos := CatalogRepositories(c, func(add func(string, OpenSource)) {
		ref, ok := c.Snapshot().Resolve("/a")
		if !ok {
			t.Fatal("missing source")
		}
		add(ref.SourceID, OpenSource{Index: 1, HasRepo: true, Active: true, Location: "/a/work", HasPage: true, Page: "p"})
	})
	live, err := repos.Resolve("")
	if i, ok := live.Tab(); err != nil || !ok || i != 1 || live.ID != id || live.Location != "/a/work" || !slices.Contains(live.Worktrees, "/a") {
		t.Fatal(live, err)
	}
	if r, e := repos.Resolve("/a"); e != nil || r.Location != "/a" || r.ID != id {
		t.Fatal(r, e)
	}
	if _, err := repos.Resolve("missing"); err == nil {
		t.Fatal("unknown repository")
	}
	ambiguous := Repositories{{Repository: Repository{ID: id}}, {Repository: Repository{ID: id}}}
	if _, err := ambiguous.Resolve(id); err == nil {
		t.Fatal("ambiguous source")
	}
	ambiguous[1] = live
	if r, err := ambiguous.Resolve(id); err != nil || r.Location != live.Location {
		t.Fatal(r, err)
	}
	if _, err := DiscussionTarget("no uri", "i", repos.Resolve); err == nil {
		t.Fatal("invalid URI")
	}
	if _, err := DiscussionTarget("xggit://missing/collab/todo/1", "i", repos.Resolve); err == nil {
		t.Fatal("unknown repo")
	}
	a := address.Address{Space: "app", Path: "repositories"}
	call := func(action string, a address.Address) automation.Response {
		return repos.Application(automation.Request{Instance: "i"}, automation.ObjectRequest{Action: action}, a, Build{}, func() bool { return false }, func() (bool, bool) { return true, false }, func(id string, v ObjectInput, uri string) automation.Response {
			return ObjectOK(Data{"action": id, "name": v.Target})
		})
	}
	if res := call("alias", a.With("id", id).With("name", "fresh")); ObjectMap(res)["action"] != "catalog.edit" {
		t.Fatal(res.Error)
	}
	for _, v := range []address.Address{a.With("id", "missing"), a.With("id", id).With("name", "!")} {
		if res := call("alias", v); res.Error == nil {
			t.Fatal(v)
		}
	}
	if res := call("read", a.With("path", "/a/work/dir")); ObjectMap(res)["repository"].(map[string]any)["location"] != "/a/work" {
		t.Fatal(string(res.Data))
	}
	if res := call("read", a.With("opened", "true")); len(ObjectMap(res)["items"].([]any)) != 1 || len(repos) != 2 {
		t.Fatal(string(res.Data))
	}
	if call("read", a.With("path", "/unrelated")).Error == nil || call("read", a.With("id", "missing")).Error == nil || call("open", a).Error == nil || call("read", a.Child("other")).Error == nil {
		t.Fatal("invalid repository operation")
	}
	if call("read", a.With("id", id)).Error != nil || ObjectMap(call("read", a.Child("info")))["usageActive"] != true {
		t.Fatal("repository projection")
	}
}

func TestObjectAddressRejectsStaleSourcesBeforeAnyCommand(t *testing.T) {
	v := WindowRepository{Repository: Repository{ID: "r", Source: "s", Alias: "demo", Location: "/one", Worktrees: []string{"/one", "/two"}, Multiple: true, Active: true, Opened: true}, tab: OpenSource{Location: "/one", HasRepo: true, HasPage: true}}
	req := automation.Request{Local: true}
	d := ObjectDispatch{Enabled: true, Identity: func(automation.Request) automation.Response { return automation.Response{} }, Repository: func(id string) (WindowRepository, error) {
		if id == "missing" {
			return WindowRepository{}, errors.New("missing")
		}
		return v, nil
	}, Check: func(automation.ObjectRequest) *automation.Response { return nil }, Panel: func() bool { return false }}
	call := func(a address.Address, action, code string) Data {
		t.Helper()
		res := d.Dispatch(req, automation.ObjectRequest{View: "v", Action: action}, a)
		if (res.Error != nil) != (code != "") || res.Error != nil && res.Error.Code != code {
			t.Fatal(a, action, code, res.Error)
		}
		return ObjectMap(res)
	}
	base := address.Address{Space: "ui", Repo: "demo", Path: "current"}
	req.Local = false
	call(base, "read", "access_disabled")
	req.Local = true
	call(base.With("source", "other"), "read", "source_changed")
	call(base.With("worktree", "/missing"), "read", "worktree_unavailable")
	call(base.With("worktree", "/two"), "open", "different_worktree")
	call(address.Address{Space: "git", Repo: "missing"}, "read", "repository_unavailable")
	call(address.Address{Space: "git", Repo: "demo"}, "select", "invalid_arguments")
	call(address.Address{Space: "bad", Repo: "demo"}, "read", "invalid_target")
	d.Git = func(r automation.ObjectRequest, a address.Address, repo WindowRepository) automation.Response {
		return ObjectOK(Data{"limit": r.Limit, "path": a.Path, "key": a.Get("source")})
	}
	if data := call(base.Child("history/latest"), "read", ""); data["path"] != "commits" || data["limit"] != float64(1) || data["key"] != "s" {
		t.Fatal(data)
	}
	v.Active = false
	call(base, "open", "different_repository")
	v.Opened = false
	call(base, "read", "repository_not_open")
	call(base, "select", "repository_not_open")
	d.Submit = func(id string, args ObjectInput, uri string) automation.Response { return ObjectOK(Data{"cmd": id}) }
	if call(base.Child("repository"), "open", "")["cmd"] != "catalog.activate" {
		t.Fatal("catalog")
	}
	d.Panel = func() bool { return true }
	call(base.Child("repository"), "open", "modal_open")
	d.Check = func(automation.ObjectRequest) *automation.Response { x := Error("selection_changed"); return &x }
	call(base, "read", "selection_changed")
	call(base.Child("repository"), "open", "selection_changed")
	v.Opened = true
	v.Active = true
	call(base, "select", "selection_changed")
	if ObjectReadFailure(errors.New("unexpected")).Error.Code != "source_unavailable" || ObjectReadFailure(errors.New("cursor_expired")).Error.Code != "cursor_expired" {
		t.Fatal("failure mapping")
	}
	if res := (&GitPlan{Request: automation.ObjectRequest{Action: "inspect", URI: "xggit://demo/ui/history/latest"}}).Describe(Error("read")); res.Error == nil {
		t.Fatal(res)
	}
}

func TestObjectCommandReceiptTracksTheOriginalArrival(t *testing.T) {
	var log ObjectLog
	if _, bad := log.Record(cmdexec.Result{}, "", nil); bad.Error == nil {
		t.Fatal("no id")
	}
	failure := cmdexec.Result{Error: &cmdkernel.Error{Code: "failed", Message: "failed"}}
	if _, bad := log.Record(failure, "", nil); bad.Error == nil {
		t.Fatal("failed command")
	}
	log, _ = log.Record(cmdexec.Result{RequestID: "old"}, "old", nil)
	next, _ := log.Record(cmdexec.Result{RequestID: "r"}, "address", func(string) bool { return false })
	if log.addresses["old"] != "old" || len(next.addresses) != 1 {
		t.Fatal("shared log")
	}
	var show ShowLog
	lookup := func(string) (cmdexec.Result, bool) { return failure, true }
	check := func(id, why string) {
		t.Helper()
		r := next.Result(automation.Request{}, id, show, nil, lookup, nil, nil)
		if r.Error == nil || r.Error.Code != why {
			t.Fatal(id, why, r.Error)
		}
	}
	check("r", "failed")
	lookup = func(string) (cmdexec.Result, bool) { return cmdexec.Result{}, false }
	check("r", "operation_expired")
	check("other", "not_found")
	show, _ = show.Record(cmdexec.Result{RequestID: "show"})
	ui := func(r automation.Request, v automation.UIRequest) automation.Response {
		return ObjectOK(Data{"method": r.Method, "op": v.Operation, "target": v.Target})
	}
	if got := ObjectMap(next.Result(automation.Request{}, "show", show, ui, nil, nil, nil)); got["method"] != "cli.ui.result" || got["op"] != "show" {
		t.Fatal(got)
	}
	if got := ObjectMap(OpenReference(automation.Request{}, "ref", "v", ui)); got["method"] != "cli.ui.show" || got["target"] != "ref" {
		t.Fatal(got)
	}
	effect := cmdkernel.Effect{Kind: "history.location.applied", After: cmdkernel.Target{ObjectIDs: []string{"old"}, DestinationPageID: "a"}}
	lookup = func(string) (cmdexec.Result, bool) {
		return cmdexec.Result{Status: "completed", Receipts: []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{effect}}}}, true
	}
	got := ObjectMap(next.Result(automation.Request{}, "r", show, nil, lookup, func() Data { return Data{"page": "b"} }, func(page, oid string) bool { return page == "b" }))
	if got["address"] != "address" || got["stillCurrent"] != false || got["arrivedTarget"].(map[string]any)["commit"] != "old" {
		t.Fatal(got)
	}
	v := automation.ObjectRequest{View: "current", Selection: "s"}
	current := func() string { return "current" }
	if CheckObjectView(v, true, true, nil, nil) == nil || CheckObjectView(v, false, false, nil, nil) == nil || CheckObjectView(v, false, true, current, current).Error.Code != "selection_changed" || CheckObjectView(v, false, true, current, func() string { return "s" }) != nil {
		t.Fatal("selection guard")
	}
}

func TestTabNavigationUsesDisplayedNeighborsAndValidAddresses(t *testing.T) {
	tabs := ObjectTabs{Count: 2, Selected: 1, ID: func(i int) string { return []string{"main", "p"}[i] }, Caption: func(i int) (string, string) { return "history", "title" }}
	n := ObjectNavigation{Page: "p", Table: true, Commit: func(prev bool) (string, bool) { return "oid", prev }, File: func(prev bool) (string, string) {
		if prev {
			return "", "end_of_window"
		}
		return "next", ""
	}, Pending: func() bool { return false }}
	repo := WindowRepository{Repository: Repository{Source: "src"}}
	for path, want := range map[string]string{"repository": "repo.activate", "history": "history.main", "history/latest": "history.latest", "history/next": "history.select", "history/prev": "comparison.inspect", "back": "navigation.back", "forward": "navigation.forward", "current/top": "page.top", "current/refresh": "page.refresh", "workspace": "workspace.open", "current/files/next": "file.select", "tabs/p": "page.activate"} {
		id, args, err := n.commandFor(address.Address{Path: path}, repo, tabs)
		if err.Error != nil || id != want || path == "current/files/next" && args.Path != "next" {
			t.Fatal(path, id, args, err.Error)
		}
	}
	reject := func(path string) {
		t.Helper()
		if res := tabs.Route(automation.ObjectRequest{Action: "open"}, address.Address{Path: path}, repo, n, nil, nil); res.Error == nil {
			t.Fatal(path)
		}
	}
	reject("tabs/missing")
	reject("current/files/prev")
	reject("current/files")
	reject("unknown")
	n.Commit = func(bool) (string, bool) { return "", false }
	reject("history/next")
	n.Table = false
	reject("history/prev")
	for path, want := range map[string]string{"history": "history", "tabs/p/list": "list", "current/files": "files"} {
		res := tabs.Route(automation.ObjectRequest{Action: "read"}, address.Address{Path: path}, repo, n, nil, func(i int, region string) automation.Response {
			if region != want || (i == 0) != (path == "history") {
				t.Fatal(path, i, region)
			}
			return ObjectOK(Data{})
		})
		if res.Error != nil {
			t.Fatal(path, res.Error)
		}
	}
	if tabs.Route(automation.ObjectRequest{Action: "read"}, address.Address{Path: "tabs/missing"}, repo, n, nil, nil).Error == nil || tabs.Route(automation.ObjectRequest{Action: "bad"}, address.Address{}, repo, n, nil, nil).Error == nil {
		t.Fatal("invalid address")
	}
}
