package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

// Compare the public object, native mark and CLI paths on the same
// isolated catalog. No shell, app instance or network is needed.
func TestMarkedItemRequiresAStableOwnerAndResolvableSource(t *testing.T) {
	c, repo := sourceCatalog(t)
	var book ReferenceBook
	s := book.Sources(c, gitread.Executor{})
	binding, err := s.Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	actor := collaboration.Actor{ClientID: "client", ID: "user"}
	group := MarkGroup{Actor: actor, Repository: repo, Items: []MarkItem{{Number: 3, Label: "pick", Target: ViewTarget{Kind: "file-body"}}}}
	page := MarkPage{Groups: []MarkGroup{group}, Selected: func() string { return "thread:target" }, HasSource: true, Path: "main.go", Revision: strings.Repeat("a", 40)}
	visible := func() MarkPage { return page }
	view := func() string { return "v" }
	req := collaboration.Request{ViewToken: "v", MarkNumber: 3}
	item, err := s.NativeMark("todo.update", req, view, visible)
	if err != nil || item.Source.FixedVersion != page.Revision || item.Note != "pick" || item.SourceMark != 3 || item.ProposedBy != actor {
		t.Fatal(item, err)
	}
	for _, v := range []struct {
		token  string
		number uint64
		code   string
	}{{"other", 3, "view_changed"}, {"v", 8, "target_changed"}} {
		req.ViewToken, req.MarkNumber = v.token, v.number
		if _, err := s.NativeMark("todo.update", req, view, visible); err == nil || err.(*feature.Rejection).Code != v.code {
			t.Fatal(v, err)
		}
	}
	mark := group.Items[0]
	check := func(canRead bool, code string) collaboration.TodoItem {
		t.Helper()
		v, err := page.item(s, group, mark, canRead)
		if (code == "") != (err == nil) || err != nil && TodoFailure(err).Error.Code != code {
			t.Fatal(code, err)
		}
		return v
	}
	check(false, "permission_denied")
	page.Revision = "unstable"
	check(true, "target_unavailable")
	page.Revision = "WORKTREE"
	page.Worktree = func() (string, string) { return "/a", "" }
	check(true, "source_changed")
	page.Worktree = func() (string, string) { return "/a", "dig" }
	if q := check(true, "").Source; q.SourceDigest != "dig" || q.Worktree != "/a" || q.Version != "worktree" {
		t.Fatal(q)
	}
	page.HasSource = false
	check(true, "target_unavailable")
	page.Old, page.New, page.CurrentPath = strings.Repeat("1", 40), strings.Repeat("2", 40), "data"
	if q := check(true, "").Source; q.Old != page.Old || q.New != page.New || q.Path != "data" {
		t.Fatal(q)
	}
	mark.Target.Ref = "xggit:i:" + repo + ":git:missing"
	check(true, "source_ref_expired")
	anchor := collaboration.Anchor{Kind: "commit", OID: page.New}
	mark.Target.Ref = book.Remember("i", repo, binding, &sourceread.Reference{Anchor: anchor})
	if v := check(true, ""); v.Source.Anchor.OID != anchor.OID || v.Source.Identity != binding.Identity {
		t.Fatal(v)
	}
	if _, err := s.gitItem("other", mark.Target.Ref); err == nil || TodoFailure(err).Error.Code != "source_changed" {
		t.Fatal(err)
	}
	mark.Target = ViewTarget{Kind: "todo-panel"}
	if item := check(false, ""); item.Kind != "thread" || item.Target != "target" {
		t.Fatal(item)
	}
	group.Repository = "missing"
	mark.Target = ViewTarget{Kind: "file-body"}
	check(true, "repository_unavailable")
	page.HasSource = true
	check(true, "repository_unavailable")
}

func TestCompositeReferencesStayInTheirOriginalRepository(t *testing.T) {
	c, repo := sourceCatalog(t)
	var book ReferenceBook
	src := book.Sources(c, gitread.Executor{})
	h := Todos{ReadAccess: ReadAccess{Sources: src}, Marks: func(string) MarkPage { return MarkPage{} }}
	scope := TodoScope{Instance: "i", Spaces: map[string]bool{repo: true, "other": true}, State: collaboration.NewState()}
	scope.State.Todos["item"] = collaboration.Todo{ID: "item", Space: "other", PublicNumber: 7}
	scope.State.Threads["thread"] = collaboration.Thread{ID: "thread", Space: "other", PublicNumber: 8}
	scope.State.Comments["comment"] = collaboration.Comment{ID: "comment", Thread: "thread", PublicNumber: 9}
	same := "xggit:i:" + repo + ":"
	for _, v := range []struct{ ref, code string }{
		{"not:a:ref", "invalid_arguments"}, {"xggit:other:r:git:key", "instance_mismatch"}, {"xggit:i:r:git:key", "permission_denied"}, {"xggit:i:other:todo:7", "different_repository"}, {same + "git:x", "permission_denied"}, {"7", "different_repository"}, {"9", "different_repository"}, {"11", "not_found"}, {same + "comment:9", "not_found"},
	} {
		if _, err := h.resolveItem(scope, collaboration.Actor{}, repo, v.ref); err == nil || TodoFailure(err).Error.Code != v.code {
			t.Fatal(v, err)
		}
	}
	scope.ContentRead = true
	if _, err := h.resolveItem(scope, collaboration.Actor{}, repo, same+"source:1:invalid"); err == nil {
		t.Fatal("unverified source accepted")
	}
	fixed := collaboration.Anchor{Kind: "commit", OID: strings.Repeat("c", 40)}
	scope.State.Todos["fixed"] = collaboration.Todo{ID: "fixed", Space: repo, Anchor: fixed, PublicNumber: 10}
	ref := scope.sourceRef(Object{"todo", repo, "fixed", 10}, fixed)
	item, err := h.resolveItem(scope, collaboration.Actor{}, repo, ref)
	if err != nil || item.Source.Anchor.OID != fixed.OID || item.Source.Identity != "/a/.git" {
		t.Fatal(item, err)
	}
	h.Sources = Sources{}
	if _, err := h.resolveItem(scope, collaboration.Actor{}, repo, ref); err == nil || TodoFailure(err).Error.Code != "repository_unavailable" {
		t.Fatal(err)
	}
}

func TestBoundSourcesValidateReferencesAndLineOverrides(t *testing.T) {
	c, repo := sourceCatalog(t)
	book := new(ReferenceBook)
	store := &accessStore{state: collaboration.NewState()}
	h := ReadAccess{Sources: book.Sources(c, gitread.Executor{}), ContentRead: true, Store: store, Authorize: func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) {
		return ForRepository(repo), nil, nil
	}}
	binding, err := h.Sources.Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Sources.At(repo, binding.Ref.SourceID, "/unlisted"); err == nil || TodoFailure(err).Error.Code != "worktree_unavailable" {
		t.Fatal(err)
	}
	check := func(g automation.GitRequest, code string) sourceread.Target {
		t.Helper()
		raw, _ := json.Marshal(g)
		v, id, err := h.Target(automation.Request{Instance: "i", Method: "cli.git.read", Arguments: raw})
		if (err == nil) != (code == "") || err != nil && TodoFailure(err).Error.Code != code || err == nil && id != repo {
			t.Fatalf("request %+v returned %s %v, want %q", g, id, err, code)
		}
		return v
	}
	key := "xggit:i:" + repo + ":"
	anchor := collaboration.Anchor{Kind: "commit", OID: strings.Repeat("c", 40)}
	store.state.Todos["fixed"] = collaboration.Todo{ID: "fixed", Space: repo, PublicNumber: 8, Anchor: anchor, Items: []collaboration.TodoItem{
		{PublicNumber: 10, Kind: "git", Source: collaboration.TodoSource{Identity: "changed"}},
		{PublicNumber: 11, Kind: "git", Source: collaboration.TodoSource{Identity: binding.Identity, Path: "a.go"}},
		{PublicNumber: 12, Kind: "todo", Target: "removed"},
	}}
	scope := TodoScope{Instance: "i", State: store.state}
	fromTodo := scope.sourceRef(Object{"todo", repo, "fixed", 8}, anchor)
	if got := check(automation.GitRequest{AtRef: fromTodo}, ""); got.Anchor.OID != anchor.OID {
		t.Fatal(got)
	}
	if got := check(automation.GitRequest{AtRef: key + "todo-item:11", Side: "old", Start: 2, End: 4}, ""); got.Path != "a.go" || got.Start != 2 || got.End != 4 || got.Side != "old" {
		t.Fatal(got)
	}
	bad := binding
	bad.Key = "different"
	for _, v := range []struct{ ref, code string }{
		{"broken", "invalid_arguments"}, {"xggit:elsewhere:r:git:k", "instance_mismatch"}, {"xggit:i:denied:git:k", "permission_denied"},
		{key + "git:missing", "source_ref_expired"}, {key + "todo-item:8", "not_found"}, {key + "todo-item:10", "source_changed"}, {key + "todo-item:12", "source_unavailable"},
		{key + "source:8:short", "invalid_arguments"}, {book.Remember("i", repo, bad, &sourceread.Reference{}), "source_changed"},
	} {
		check(automation.GitRequest{AtRef: v.ref}, v.code)
	}
	anchored := book.Remember("i", repo, binding, &sourceread.Reference{Anchor: collaboration.Anchor{Kind: "line", Path: "p", Side: "old", Line: 1, EndLine: 1}})
	check(automation.GitRequest{AtRef: anchored, Side: "new"}, "invalid_arguments")
	check(automation.GitRequest{AtRef: key + "todo-item:11", Cursor: "next"}, "invalid_arguments")
	check(automation.GitRequest{Path: "../bad"}, "invalid_arguments")
	h.Authorize = func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) {
		return Scope{}, nil, collaboration.ErrCLIClient
	}
	check(automation.GitRequest{AtRef: fromTodo}, "permission_denied")
}
