package cli

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func TestRequestTableChecksAdmissionBeforeReading(t *testing.T) {
	var calls []string
	var deny bool
	post := func(h int, ctx context.Context, work func() automation.Response) automation.Response {
		calls = append(calls, "post")
		return work()
	}
	local := func(h int, r *automation.Request) automation.Response {
		calls = append(calls, "local")
		if deny {
			return Error("disabled")
		}
		r.Page = "captured"
		return automation.Response{}
	}
	reader := func(name string) Reader[int] {
		return func(h int, r automation.Request) automation.Response {
			calls = append(calls, name)
			return Response(h, true)
		}
	}
	p := Ports[int]{OnUI: post, Local: local, CLI: reader("cli"), Collaboration: reader("collab"), Commands: reader("commands"), Context: reader("context"), State: reader("state"), Result: reader("result"),
		Object: func(h int, _ context.Context, r automation.Request) automation.Response {
			return reader("object")(h, r)
		},
		UI: func(h int, _ context.Context, r automation.Request) automation.Response {
			return reader("ui "+r.Page)(h, r)
		},
		Source: func(h int, _ context.Context, r automation.Request, todo automation.TodoRequest) automation.Response {
			return reader("source")(h, r)
		},
		Excerpt: func(h int, _ context.Context, r automation.Request, todo automation.TodoRequest) automation.Response {
			return reader("excerpt")(h, r)
		},
	}
	mustPanic(t, func() { NewDispatcher(Ports[int]{}) })
	missing := p
	missing.Result = nil
	mustPanic(t, func() { NewDispatcher(missing) })
	for i := range 6 {
		missing := p
		switch i {
		case 0:
			missing.Local = nil
		case 1:
			missing.OnUI = nil
		case 2:
			missing.UI = nil
		case 3:
			missing.Source = nil
		case 4:
			missing.Excerpt = nil
		case 5:
			missing.Object = nil
		}
		mustPanic(t, func() { NewDispatcher(missing) })
	}
	dispatcher := NewDispatcher(p)
	for method, want := range map[string]string{"state": "state", "commands": "commands", "context": "context", "result": "result", "wait": "result", "collaboration": "collab", "cli.status": "cli", "cli.ai.register": "cli", "cli.ai.rename": "cli", "cli.todo.show": "cli", "cli.todo.list": "cli", "cli.todo.update": "cli", "cli.todo.create": "cli", "cli.todo.reply": "cli"} {
		calls = nil
		r := dispatcher.Read(1, automation.Request{Method: method})
		if !r.Ready || !slices.Equal(calls, []string{want}) {
			t.Fatal(method, calls)
		}
	}
	if r := dispatcher.Read(1, automation.Request{Method: "ui.commands"}); r.Error == nil || r.Error.Code != "read_only" {
		t.Fatal("exposed internal command list")
	}
	req := automation.Request{Local: true, Protocol: automation.CLIProtocol, Instance: "aaaaaaa1-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Run: "startup"}
	check := func(r automation.Request, code string, want ...string) {
		t.Helper()
		calls = nil
		reply := dispatcher.Query(context.Background(), 1, r)
		if !slices.Equal(calls, want) || code != "" && (reply.Error == nil || reply.Error.Code != code) || code == "" && !reply.Ready {
			t.Fatal(r.Method, calls, reply.Error)
		}
	}
	check(automation.Request{Method: "state"}, "", "post", "state")
	check(automation.Request{Method: "state", Query: "forbidden"}, "invalid_arguments")
	req.Method = "cli.object"
	req.Arguments = json.RawMessage(`{"uri":"xggit://app/info","action":"read"}`)
	check(req, "", "object")
	req.Method = "cli.ui.state"
	req.Arguments = json.RawMessage(`{}`)
	check(req, "", "post", "local", "ui captured")
	for _, v := range []struct{ method, raw, route string }{
		{"git.read", `{"repository":"r","version":"worktree","path":"f","start":1,"end":1}`, "source"},
		{"todo.show", `{"target":"7","source":true}`, "source"},
		{"todo.show", `{"target":"7"}`, "cli"},
		{"todo.create", `{"requestKey":"item","kind":"composite","repository":"r","title":"t","items":[{"action":"add","ref":"src","excerpt":true}]}`, "excerpt"},
		{"todo.update", `{"requestKey":"item","target":"7","revision":1,"items":[{"action":"add","ref":"src","excerpt":true}]}`, "excerpt"},
		{"todo.update", `{"requestKey":"item","target":"7","revision":1,"items":[{"action":"add","ref":"src"}]}`, "cli"},
	} {
		task := req
		task.Method = "cli." + v.method
		task.Arguments = json.RawMessage(v.raw)
		if v.route == "cli" {
			check(task, "", "post", "local", "post", "cli")
		} else {
			check(task, "", "post", "local", v.route)
		}
	}
	deny = true
	check(req, "disabled", "post", "local")
	req.Local = false
	req.Grant = strings.Repeat("a", 64)
	check(req, "", "ui ")
}

func TestUIRoutesSeparateRegistrationAndWriteAccess(t *testing.T) {
	dispatch := func(name string) automation.Response { return Response(name, true) }
	mark := func(h int, r automation.Request, v automation.UIRequest, g string, a collaboration.Actor) automation.Response {
		if h != 2 || g != "grant" || a.ID != "actor" {
			t.Fatal(h, g, a)
		}
		return dispatch("mark")
	}
	ports := UIHandlers[int, string]{
		State: func(_ int, _ automation.Request, _ automation.UIRequest, _ string, registered bool) automation.Response {
			return Response(registered, true)
		},
		Find: func(int, automation.Request, automation.UIRequest, string) automation.Response {
			return dispatch("find")
		},
		FindResult: func(_ int, _ automation.Request, id, g string) automation.Response { return dispatch("find " + id) },
		Show: func(int, automation.Request, automation.UIRequest, string, collaboration.Actor) automation.Response {
			return dispatch("show")
		},
		Result: func(_ int, id, g string, _ collaboration.Actor) automation.Response { return dispatch("result " + id) },
		Mark:   mark,
	}
	mustPanic(t, func() { RegisterUI(UIHandlers[int, string]{}) })
	for i := range 6 {
		missing := ports
		switch i {
		case 0:
			missing.State = nil
		case 1:
			missing.Find = nil
		case 2:
			missing.FindResult = nil
		case 3:
			missing.Show = nil
		case 4:
			missing.Mark = nil
		case 5:
			missing.Result = nil
		}
		mustPanic(t, func() { RegisterUI(missing) })
	}
	routes := RegisterUI(ports)
	r := UIRequest[int, string]{Host: 2, Grant: "grant", Actor: collaboration.Actor{ID: "actor"}, View: automation.UIRequest{Operation: "op"}}
	check := func(method, want string) {
		t.Helper()
		r.Request.Method = "cli.ui." + method
		got := routes.Execute(r)
		if got.Error != nil {
			if got.Error.Code != want {
				t.Fatal(method, got.Error, want)
			}
		} else if string(got.Data) != want {
			t.Fatal(method, string(got.Data), want)
		}
	}
	check("state", "false")
	check("find", "permission_denied")
	r.Registered = true
	check("state", "true")
	check("show", "permission_denied")
	check("unknown", "invalid_arguments")
	r.Write = true
	for method, want := range map[string]string{"find": "find", "find.result": "find op", "show": "show", "result": "result op", "mark.set": "mark", "mark.get": "mark", "mark.clear": "mark"} {
		check(method, `"`+want+`"`)
	}
}

func TestPollingOnlyObservesAcceptedGesture(t *testing.T) {
	for _, v := range []struct{ method, body, next string }{
		{"find", `{"find":{"action":"next"}}`, "find.result"},
		{"show", `{"target":"here"}`, "result"},
		{"state", `{}`, "state"},
		{"state", `{"page":"original"}`, "state"},
	} {
		calls := 0
		id := ""
		req := automation.Request{Local: true, Method: "cli.ui." + v.method, Arguments: json.RawMessage(v.body), WaitMillis: 4000}
		reply := Poll[int](context.Background(), req, func(_ context.Context, f func() automation.Response) automation.Response { return f() }, func(req automation.Request, r automation.UIRequest) automation.Response {
			calls++
			if calls == 1 {
				id = r.Operation
				if v.method == "find" && (id == "" || r.Find == nil) {
					t.Fatal("missing gesture")
				}
				if v.method == "show" {
					return Response(ShowProjection{Operation: "receipt"}, false)
				}
				return Response(View[int]{Page: "p"}, false)
			}
			if req.Method != "cli.ui."+v.next {
				t.Fatal("repeated initial request", req.Method)
			}
			switch v.method {
			case "find":
				if r.Operation != id || r.Find != nil {
					t.Fatal("repeated find")
				}
			case "show":
				if r.Operation != "receipt" {
					t.Fatal("lost receipt")
				}
			case "state":
				if v.body == "{}" && r.Page != "p" || v.body != "{}" && r.Page != "original" {
					t.Fatal(r.Page)
				}
			}
			return Response("done", true)
		})
		if !reply.Ready || reply.Error != nil || calls != 2 {
			t.Fatal(v, calls, reply.Error)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := automation.Request{Local: true, Method: "cli.ui.state", Arguments: json.RawMessage(`{}`), WaitMillis: 2000}
	post := func(_ context.Context, f func() automation.Response) automation.Response { return f() }
	wait := func(automation.Request, automation.UIRequest) automation.Response { return Response("pending", false) }
	if v := Poll[int](ctx, req, post, wait); v.Error == nil || v.Error.Code != "query_canceled" {
		t.Fatal(v)
	}
	req.Arguments = nil
	if v := Poll[int](ctx, req, nil, nil); v.Error == nil || v.Error.Code != "invalid_arguments" {
		t.Fatal(v)
	}
}

func TestMarkNumbersReservedAfterEveryTargetIsVerified(t *testing.T) {
	actor := collaboration.Actor{ID: "author", ClientID: "client"}
	existing := MarkGroup{Actor: actor, Number: 17, Items: []MarkItem{{Number: 31, Target: ViewTarget{Path: "same"}}}}
	next := MarkGroup{Actor: actor}
	active := func() []MarkGroup { return []MarkGroup{existing} }
	resolve := func(ref string) (ViewTarget, bool) { return ViewTarget{Path: ref}, ref != "" }
	calls := 0
	reserve := func(n int) ([]uint64, error) {
		calls++
		if n != 3 {
			t.Fatal(n)
		}
		return []uint64{32, 33, 34}, nil
	}
	items := []automation.UIMarkItem{{At: "a"}, {At: "b", Label: "two"}}
	if _, code := BuildGroup(next, existing, false, false, items, active, resolve, reserve); code != "group_exists" {
		t.Fatal(code)
	}
	full := func() []MarkGroup { return make([]MarkGroup, 32) }
	if _, code := BuildGroup(next, existing, false, true, items, full, resolve, reserve); code != "mark_limit_reached" {
		t.Fatal(code)
	}
	group, code := BuildGroup(next, existing, false, true, items, active, resolve, reserve)
	if code != "" || group.Number != 32 || len(group.Items) != 2 || group.Items[0].Number != 33 || group.Items[1].Number != 34 || group.Items[1].Label != "two" || calls != 1 {
		t.Fatal(group, code, calls)
	}
	if _, code := BuildGroup(next, existing, false, true, items, active, resolve, func(int) ([]uint64, error) { return nil, errors.New("disk") }); code != "number_unavailable" {
		t.Fatal(code)
	}
	next.Number = 17
	reused := automation.UIMarkItem{At: "same", Number: 31}
	for _, input := range [][]automation.UIMarkItem{{reused, reused}, {reused, {}}, {{At: "stale", Number: 31}}, {{At: "same", Number: 30}}} {
		if _, code := BuildGroup(next, existing, true, false, input, active, resolve, nil); code != "target_changed" {
			t.Fatal(input, code)
		}
	}
	group, code = BuildGroup(next, existing, true, false, []automation.UIMarkItem{reused}, active, resolve, nil)
	if code != "" || group.Number != 17 || group.Items[0].Number != 31 {
		t.Fatal(group, code)
	}
}

func TestMarkReplacementKeepsNumbersAndOtherAuthors(t *testing.T) {
	actor := collaboration.Actor{ID: "a", ClientID: "one"}
	extra := MarkGroup{Actor: collaboration.Actor{ID: "b", ClientID: "one"}, Number: 19}
	next := MarkGroup{Number: 1, Actor: actor}
	original := MarkGroup{Number: 1, Actor: actor, Items: []MarkItem{{Number: 3, Target: ViewTarget{Path: "old"}}}}
	active := func() []MarkGroup { return []MarkGroup{original, extra} }
	resolve := func(at string) (ViewTarget, bool) { return ViewTarget{Path: at}, true }
	reserve := func(n int) ([]uint64, error) {
		if n != 1 {
			t.Fatal(n)
		}
		return []uint64{9}, nil
	}
	r, code := BuildGroup(next, original, true, false, []automation.UIMarkItem{{At: "new"}, {At: "old", Number: 3}}, active, resolve, reserve)
	if code != "" || r.Number != 1 || len(r.Items) != 2 || r.Items[0].Number != 9 || r.Items[1].Number != 3 {
		t.Fatal(code, r)
	}
	seed := make([]MarkItem, 1, 3)
	seed[0].Number = 42
	next.Items = seed
	r, code = BuildGroup(next, original, true, false, []automation.UIMarkItem{{At: "new"}}, active, resolve, reserve)
	r.Items[0].Number = 7
	if code != "" || seed[0].Number != 42 || seed[:2][1].Number != 0 {
		t.Fatal("mutated group")
	}
}
