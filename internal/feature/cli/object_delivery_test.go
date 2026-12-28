package cli

import (
	"encoding/json"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

type receiptStore struct{ *accessStore }

func (s receiptStore) LocalReceipt(repo, key string) (collaboration.Result, bool) {
	return *s.prior, repo == "r" && key == "found"
}

func TestObjectCollaborationRespectsSpaceAndLocalReceipts(t *testing.T) {
	h := ReadAccess{Store: receiptStore{&accessStore{prior: &collaboration.Result{ID: "t", Kind: "todo"}}}}
	repo := WindowRepository{Repository: Repository{ID: "r", Alias: "demo", Source: "src"}, tab: OpenSource{Page: "p"}}
	a := address.Address{Space: "collab", Repo: "demo"}
	call := func(action string, target address.Address, code string) Data {
		t.Helper()
		result := h.Collaboration(automation.Request{Instance: "i"}, automation.ObjectRequest{Action: action}, target, repo,
			func(id string, args ObjectInput, uri string) automation.Response {
				return ObjectOK(Data{"command": id, "page": args.Page})
			},
			func(req automation.Request, ref string) automation.Response { return ObjectOK(Data{"ref": ref}) },
			func(instance string, req automation.Request) automation.Response {
				var args automation.TodoRequest
				if json.Unmarshal(req.Arguments, &args) != nil || args.Repository != "r" || instance != "i" {
					t.Fatal(args)
				}
				if args.Target == "xggit:i:r:todo:8" {
					return Error("not_found")
				}
				return ObjectOK(Data{"method": req.Method, "kind": args.Kind})
			})
		if (result.Error != nil) != (code != "") || result.Error != nil && result.Error.Code != code {
			t.Fatal(action, target, result.Error)
		}
		return ObjectMap(result)
	}
	call("clear", a, "invalid_arguments")
	call("read", a.With("space", "other"), "target_changed")
	call("read", a.Child("authors"), "")
	call("read", a.Child("receipt").With("key", "expired"), "not_found")
	if got := call("read", a.Child("receipt").With("key", "found"), ""); got["ref"] != "xggit:i:r:todo:42" {
		t.Fatal(got)
	}
	if got := call("open", a.Child("todos"), ""); got["command"] != "todo.open" || got["page"] != "p" {
		t.Fatal(got)
	}
	if got := call("open", a.Child("todo/5"), ""); got["ref"] != "xggit:i:r:todo:5" {
		t.Fatal(got)
	}
	if got := call("read", a.Child("todo/5"), ""); got["method"] != "cli.todo.show" {
		t.Fatal(got)
	}
	for _, kind := range []string{"todo", "thread"} {
		if got := call("read", a.Child(kind+"s"), ""); got["kind"] != kind {
			t.Fatal(got)
		}
	}
	call("read", a.Child("todo/8"), "not_found")
	call("read", a.Child("other/8"), "invalid_target")
}

func TestGitDeliveryRequiresTheOriginalSourceAndView(t *testing.T) {
	store, id := sourceCatalog(t)
	var book ReferenceBook
	s := book.Sources(store, gitread.Executor{})
	b, err := s.Default(id)
	if err != nil {
		t.Fatal(err)
	}
	repo := WindowRepository{Repository: Repository{ID: id, Location: b.Location, Source: b.Ref.SourceID, Opened: true}, tab: OpenSource{HasPage: true}}
	bind := func(ex gitread.Executor) (*gitread.Binding, error) { return gitread.NewBinding(ex), nil }
	base := address.Address{Space: "git", Path: "commits"}
	view := func() string { return "v" }
	r := automation.ObjectRequest{Action: "open"}
	if _, res := (Sources{}).PlanGit(r, base, repo, nil, nil, nil, nil); res.Error == nil {
		t.Fatal("missing binding")
	}
	if _, res := s.PlanGit(r, base, repo, nil, func(gitread.Executor) (*gitread.Binding, error) { return nil, errors.New("offline") }, nil, nil); res.Error.Code != "source_unavailable" {
		t.Fatal(res)
	}
	plan, response := s.PlanGit(r, base, repo, nil, bind, view, func(applied bool) Traversal {
		if !applied {
			t.Fatal("unfiltered")
		}
		return nil
	})
	if response.Error != nil || plan.View != "v" {
		t.Fatal(response.Error)
	}
	req := automation.Request{Instance: "i"}
	h := GitDelivery{Sources: s, Check: func(automation.ObjectRequest) *automation.Response { return nil }, Current: func() (string, string, string) { return "v", id, "p" },
		Submit: func(id string, args ObjectInput, uri string) automation.Response {
			return ObjectOK(Data{"command": id, "target": args.Target, "path": args.Path})
		},
		Open: func(r automation.Request, ref string) automation.Response { return ObjectOK(Data{"source": ref}) },
		UI: func(r automation.Request, v automation.UIRequest) automation.Response {
			return ObjectOK(Data{"method": r.Method, "at": v.Items[0].At})
		},
	}
	run := func(code string) Data {
		t.Helper()
		res := book.FinishGit(req, plan, Data{}, h)
		if (res.Error != nil) != (code != "") || res.Error != nil && res.Error.Code != code {
			t.Fatal(res.Error, code)
		}
		return ObjectMap(res)
	}
	plan.Binding.Identity = "changed"
	run("source_changed")
	plan.Binding = b
	plan.View = "changed"
	run("view_changed")
	plan.View = "v"
	h.Check = func(automation.ObjectRequest) *automation.Response { x := Error("modal_open"); return &x }
	run("modal_open")
	h.Check = func(automation.ObjectRequest) *automation.Response { return nil }
	plan.Target.Path = "commit/oid"
	if run("")["target"] != "oid" {
		t.Fatal("locate")
	}
	plan.Target.Path = "blame/main"
	if run("")["path"] != "main" {
		t.Fatal("blame")
	}
	plan.Target.Path = "blob/path"
	run("target_unavailable")
	plan.Source = &sourceread.Reference{}
	if !IsGitRef(run("")["source"].(string)) {
		t.Fatal("source")
	}
	plan.Request.Action = "mark"
	run("target_unavailable")
	plan.Root = plan.Source
	if got := run(""); got["method"] != "cli.ui.mark.set" || !IsGitRef(got["at"].(string)) {
		t.Fatal(got)
	}
	plan.Request.Action = "read"
	if got := run(""); got["sourceRef"] == nil {
		t.Fatal(got)
	}
}

func TestObjectPageSharesWindowAndReturnsOnlyCurrentHighlights(t *testing.T) {
	files := []gitread.File{{Path: "one"}, {Path: "two"}}
	list := ObjectFiles{HighlightedPath: "two", Count: 2, InOrder: func() iter.Seq[gitread.File] { return slices.Values(files) }, Highlighted: func() iter.Seq[gitread.File] { return slices.Values(files[1:]) }, Row: func(f gitread.File) gitread.File { return f }, Address: func(f gitread.File) (address.Address, bool) { return address.Address{}, false }}
	v := ObjectPage{ID: "p", Worktree: "work", Table: true, Diff: true, HasFiles: true, Foreground: true}
	oid := strings.Repeat("a", 40)
	reading := ReadingAddress{ViewTarget: ViewTarget{Kind: "source", Commit: oid, Version: oid, Path: "src"}}
	done := func() string { return "loaded" }
	h := PageReads[string]{Displayed: func() ReadingAddress { return reading }, Selection: done, Focus: done, Comparison: done, Files: func() ObjectFiles { return list },
		History: func() ObjectHistoryRows {
			summary := ObjectHistory("", false, new(int), 1, oid, 2, func() (gitread.Query, string, string) { return gitread.Query{}, "scope", "order" }, nil)
			return ObjectHistoryRows{Summary: summary, List: func(out Data, region string, limit int) {
				HistoryList(out, Repository{}, region, limit, 2, oid, func(i int) gitread.Commit { return gitread.Commit{OID: []string{"other", oid}[i]} }, func(id string) bool { return id == oid })
			}}
		},
		Groups: func() []MarkGroup { return []MarkGroup{{Number: 1}} }, Mark: func(m MarkGroup) automation.Response { return ObjectOK(Data{"group": m.Number}) },
		Panel: func() bool { return false }, Viewport: func(out Data, a address.Address) automation.Response { return ObjectOK(out) },
		Body: func(out Data, a address.Address, region string, around int) error { return errors.New("no_selection") },
	}
	req := automation.Request{Instance: "instance"}
	r := automation.ObjectRequest{Include: []string{"history", "comparison", "diff", "files", "focus"}, Limit: 1}
	state := ObjectOK(Data{"displayedTarget": Data{"kind": "source"}})
	call := func(region, code string) Data {
		t.Helper()
		res := h.DescribePage(req, r, address.Address{Space: "ui"}, WindowRepository{}, region, v, state)
		if (res.Error != nil) != (code != "") || res.Error != nil && res.Error.Code != code {
			t.Fatal(region, res.Error, code)
		}
		return ObjectMap(res)
	}
	if got := call("list", ""); got["complete"] != false || got["focus"] != "unknown" || got["historyWindow"] == nil {
		t.Fatal(got)
	}
	if got := call("list/selection", ""); got["items"].([]any)[0].(map[string]any)["oid"] != oid {
		t.Fatal(got)
	}
	if got := call("query", ""); got["query"] == nil {
		t.Fatal(got)
	}
	call("visible", "")
	call("viewer/lines", "no_selection")
	call("other", "invalid_target")
	call("discussion", "")
	call("focus", "")
	call("comparison", "")
	call("marks", "")
	if got := call("files/selection", ""); got["items"].([]any)[0].(map[string]any)["path"] != "two" {
		t.Fatal(got)
	}
	r.Cursor = call("files", "")["nextCursor"].(string)
	list.HighlightedPath = "one"
	call("files", "cursor_expired")
	v.Foreground = false
	call("visible", "view_not_foreground")
	v.Foreground, v.Pending = true, true
	call("visible", "reading_pending")
	v.Table = false
	call("list", "unsupported_page")
	state = Error("expired")
	call("summary", "expired")
	if got := ObjectHistory[int, string]("compare:x", false, nil, 0, "", 0, nil, done); got["view"] != "compare" || got["filter"] != "loaded" {
		t.Fatal(got)
	}
}
