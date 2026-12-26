package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

func TestObjectContinuationAndUntrustedDescriptions(t *testing.T) {
	data := Data{}
	from, end, err := ObjectListPage(data, automation.ObjectRequest{}, 7, 2, "first")
	if err != nil || from != 0 || end != 2 || data["nextCursor"] != "first:2" || data["returned"] != 2 || data["total"] != 7 || data["complete"] != false {
		t.Fatal(data, err)
	}
	for _, cursor := range []string{"first:0", "first:00", "first:-1", "first:7", "first:02", "wrong:2", "invalid"} {
		if _, _, err := ObjectListPage(Data{}, automation.ObjectRequest{Cursor: cursor}, 7, 1, "first"); err == nil {
			t.Fatal(cursor)
		}
	}
	data = Data{"id": json.Number("9007199254740993")}
	from, end, err = ObjectListPage(data, automation.ObjectRequest{Cursor: "first:2", Limit: 10}, 7, 1, "first")
	if err != nil || from != 2 || end != 7 || data["complete"] != true || data["nextCursor"] != nil {
		t.Fatal(data, err)
	}
	a := address.Address{Space: "app", Path: "info"}
	req := automation.ObjectRequest{Action: "inspect"}
	reply := DescribeResponse(req, a, ObjectOK(data))
	view := ObjectMap(reply)
	if !reply.Ready || !bytes.Contains(reply.Data, []byte("9007199254740993")) || view["schemaVersion"] != 2.0 || view["status"] != "completed" || view["textIsUntrusted"] != true || view["relations"].(map[string]any)["current"] != "xggit://ui/current" {
		t.Fatal(string(reply.Data))
	}
	if got := DescribeResponse(req, a, Error("hidden")); got.Error == nil || got.Error.Code != "hidden" {
		t.Fatal(got)
	}
	if got := DescribeResponse(req, a, Response(nil, true)); got.Error == nil || got.Error.Code != "invalid_response" {
		t.Fatal(got)
	}
	if got := DescribeResponse(automation.ObjectRequest{Action: "read"}, a, Response("same", false)); got.Ready || string(got.Data) != `"same"` {
		t.Fatal(got)
	}
}

func TestObjectSourceIdentityAndByteOffsets(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	repo := Repository{Alias: "name", Multiple: true, Location: "wt", Source: "one", Worktrees: []string{"wt", "two"}}
	fixed, ok := FixedDiffAddress(repo, "empty", a, b, "renamed")
	if !ok || fixed.Path != "diff/renamed" || fixed.Get("old") != a || fixed.Get("new") != b || fixed.Get("source") != "one" || fixed.Get("worktree") != "wt" {
		t.Fatal(fixed)
	}
	single, ok := FixedDiffAddress(Repository{}, "empty", "empty", b, "path")
	if !ok || single.Get("commit") != b || single.Get("source") != "" || single.Get("worktree") != "" {
		t.Fatal(single)
	}
	for _, pair := range [][3]string{{"moving", b, "f"}, {a, "moving", "f"}, {a, a, "f"}, {a, b, ""}, {a, "empty", "f"}} {
		if _, ok := FixedDiffAddress(repo, "empty", pair[0], pair[1], pair[2]); ok {
			t.Fatal(pair)
		}
	}
	for _, bad := range []string{"page", "x:-1", "x:0", "x:1000000001", "x:0:0", "x:1:-1", "x:0:nope", "x:1:1:1"} {
		if _, _, err := textPosition(bad); err == nil {
			t.Fatal(bad)
		}
	}
	p := GitPlan{Repo: repo}
	data := Data{}
	source := sourceread.Result{TotalLines: 3}
	source.NextPage.ByteOffset = 2
	if err := p.publishTextPage(data, fixed, source, "same", 0); err != nil {
		t.Fatal(err)
	}
	p.Request.Cursor = data["nextCursor"].(string)
	if n, i, err := textPosition(p.Request.Cursor); n != 0 || i != 2 || err != nil || data["complete"] != false || data["returned"] != 0 {
		t.Fatal(n, i, err, data)
	}
	if err := p.publishTextPage(Data{}, fixed, source, "different", 0); err == nil {
		t.Fatal("content change retained the cursor")
	}
	if err := p.publishTextPage(Data{}, single, source, "same", 0); err == nil {
		t.Fatal("address change retained the cursor")
	}
	data = Data{}
	source.NextPage.Line, source.NextPage.ByteOffset = 3, 0
	if err := p.publishTextPage(data, fixed, source, "same", 1); err != nil || data["complete"] != true || data["nextCursor"] != nil || data["returned"] != 2 {
		t.Fatal(data, err)
	}
}

func TestTodoScopeChecksInstanceParentAndPublicIDs(t *testing.T) {
	s := TodoScope{Instance: "local", State: collaboration.NewState(), Spaces: map[string]bool{"repo": true}, CanPublish: true}
	todo := collaboration.Todo{ID: "t", PublicNumber: 3, Space: "repo", Title: "draft", Status: "open", Items: []collaboration.TodoItem{{ID: "part", PublicNumber: 12}}, Anchor: collaboration.Anchor{Kind: "commit", OID: strings.Repeat("a", 40), Patch: "private", Context: "private"}}
	s.State.Todos["t"] = todo
	s.State.Threads["yes"] = collaboration.Thread{ID: "yes", Space: "repo", PublicNumber: 4, Root: "x", Anchor: collaboration.Anchor{Kind: "todo", Todo: "t"}}
	s.State.Threads["no"] = collaboration.Thread{ID: "no", Space: "repo", PublicNumber: 5}
	s.State.Comments["x"] = collaboration.Comment{ID: "x", Thread: "yes", PublicNumber: 6, Body: "visible"}
	s.State.Comments["y"] = collaboration.Comment{ID: "y", Thread: "no", PublicNumber: 7, Body: "hidden"}
	o, err := s.Object("#3", "todo")
	if err != nil || o.ID != "t" || o.Ref(s.Instance) != "xggit:local:repo:todo:3" {
		t.Fatal(o, err)
	}
	for ref, code := range map[string]string{"0": "invalid_arguments", "xggit:bad:repo:todo:3": "instance_mismatch", "xggit:local:other:todo:3": "permission_denied", "xggit:local:repo:comment:6": "invalid_arguments", "foo:a": "invalid_arguments", "33": "not_found"} {
		if _, err := s.Object(ref, ""); err == nil || err.(*automation.Error).Code != code {
			t.Fatal(ref, err)
		}
	}
	for _, id := range []string{"12", "xggit:local:repo:todo-item:12"} {
		if item, ok := s.FindTodoItem(todo, id); !ok || item.ID != "part" {
			t.Fatal(id)
		}
	}
	for _, id := range []string{"0", "xggit:local:other:todo-item:12", "xggit:other:repo:todo-item:12", "3"} {
		if _, ok := s.FindTodoItem(todo, id); ok {
			t.Fatal(id)
		}
	}
	summary := s.item(o, collaboration.Entry{Body: "private"}, false)
	wire, _ := json.Marshal(summary)
	if summary.SourceRef == "" || bytes.Contains(wire, []byte("private")) {
		t.Fatal(string(wire))
	}
	anchor, space, err := s.SourceAnchor(summary.SourceRef)
	if err != nil || space != "repo" || anchor.OID != todo.Anchor.OID || anchor.Patch != "" {
		t.Fatal(anchor, err)
	}
	if _, _, err := s.SourceAnchor(strings.Replace(summary.SourceRef, "local", "other", 1)); err == nil {
		t.Fatal("foreign source")
	}
	req := automation.TodoRequest{Target: "3", Parent: "7", Body: "response"}
	if _, _, err := s.Publication("cli.todo.reply", req); err == nil || err.(*automation.Error).Code != "parent_mismatch" {
		t.Fatal(err)
	}
	req.Parent = "6"
	id, publication, err := s.Publication("cli.todo.reply", req)
	if err != nil || id != "comment.reply" || publication.Target != "yes" || publication.Repository != "repo" || publication.Parent != "x" {
		t.Fatal(id, publication, err)
	}
	reply := s.Show(automation.TodoRequest{Target: "3"})
	if reply.Error != nil || !bytes.Contains(reply.Data, []byte("visible")) || bytes.Contains(reply.Data, []byte("hidden")) || bytes.Contains(reply.Data, []byte("private")) {
		t.Fatal(reply.Error, string(reply.Data))
	}
	req = automation.TodoRequest{Repository: "repo", Body: "message", Title: "technical", RequestKey: "rk"}
	if id, v, err := s.Publication("cli.todo.create", req); err != nil || id != "todo.create" || v.Title != "technical" || v.RequestID != "rk" {
		t.Fatal(id, v, err)
	}
	req.Kind = "thread"
	if id, v, err := s.Publication("cli.todo.create", req); err != nil || id != "thread.create" || v.Body != "technical\n\nmessage" {
		t.Fatal(id, v, err)
	}
	for _, bad := range []automation.TodoRequest{{Kind: "stale"}, {Status: "invalid"}} {
		if v := s.List(bad); v.Error == nil || v.Error.Code != "invalid_arguments" {
			t.Fatal(bad, v)
		}
	}
	_, prefix, err := s.cursor("list", automation.TodoRequest{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	r := automation.TodoRequest{Cursor: prefix + "1"}
	if n, _, err := s.cursor("list", r, 2); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	s.State.Revision++
	if _, _, err := s.cursor("list", r, 2); err == nil {
		t.Fatal("expired cursor")
	}
}
