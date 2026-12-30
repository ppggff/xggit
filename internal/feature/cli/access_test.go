package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceread"
)

type accessStore struct {
	Authors
	TodoStore
	create    bool
	published map[string]bool
	state     collaboration.State
	prior     *collaboration.Result
}

func (s *accessStore) LocalAuthor(create bool) (collaboration.CLIAuthorIdentity, error) {
	s.create = create
	return collaboration.CLIAuthorIdentity{ID: collaboration.LocalCLI, Number: 7}, nil
}
func (s *accessStore) Published(spaces map[string]bool) collaboration.State {
	s.published = spaces
	return s.state
}

func sourceCatalog(t *testing.T) (*repocatalog.Store, string) {
	t.Helper()
	c, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := c.Update(c.Revision(), nil, func(v *repocatalog.Catalog) error {
		return v.ImportLegacy(repocatalog.LegacySnapshot{Repositories: []repocatalog.LegacyRepository{
			{Location: "/a", Path: "/a", Identity: "/a/.git", Observed: true},
			{Location: "/b", Path: "/b", Identity: "/b/.git", Observed: true},
		}})
	}); err != nil {
		t.Fatal(err)
	}
	ref, ok := c.Snapshot().Resolve("/a")
	if !ok {
		t.Fatal("missing repository")
	}
	return c, ref.EntryID
}

func TestAuthorizationIsFrozenButRecheckedOnDisclosure(t *testing.T) {
	c, repo := sourceCatalog(t)
	store := &accessStore{}
	req := automation.Request{Method: "cli.todo.list", Local: true, Instance: "i"}
	if _, _, err := Authorize(req, store, false, c); !errors.Is(err, collaboration.ErrCLIClient) {
		t.Fatal(err)
	}
	grant, author, err := Authorize(req, store, true, c)
	if err != nil || !grant.Allows(repo) || !grant.CanWrite() || store.create {
		t.Fatal(err, grant)
	}
	actor := grant.Actor(author)
	if actor.ID != collaboration.LocalCLI || actor.PublicNumber != 7 || !ActorLive(actor, repo, 0, false, store, true, c) {
		t.Fatal(actor)
	}
	if ForRepository(repo).CanWrite() || ForRepository(repo).Allows("different") || (Scope{}).Allows(repo) {
		t.Fatal("widened read")
	}
	access := ReadAccess{Store: store, Sources: new(ReferenceBook).Sources(c, gitread.Executor{}), ContentRead: true,
		Current: func() (string, bool) { return repo, true },
		Authorize: func(r automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) {
			return Authorize(r, store, true, c)
		},
	}
	scope, _, failure := access.Admit("i", req, automation.TodoRequest{})
	if failure.Error != nil || !scope.Spaces[repo] || len(store.published) != 1 || !store.published[repo] {
		t.Fatal(failure.Error, store.published)
	}
	req.Method = "cli.todo.reply"
	if _, _, failure := access.Admit("i", req, automation.TodoRequest{Target: "xggit:elsewhere:" + repo + ":todo:1"}); failure.Error == nil || failure.Error.Code != "instance_mismatch" || !store.create {
		t.Fatal(failure.Error)
	}
	pinned, err := access.Sources.Default(repo)
	if err != nil || !access.Sources.Current(repo, pinned) {
		t.Fatal(err)
	}
	plan := SourceRead{repository: repo, binding: pinned, source: sourceread.Result{Status: "current", RootRef: &sourceread.Reference{}}}
	var refs ReferenceBook
	ok := plan.Respond(access, req, automation.TodoRequest{}, &refs)
	if ok.Error != nil || len(refs.byKey) != 1 {
		t.Fatal(ok.Error, len(refs.byKey))
	}
	access.ContentRead = false
	refs = ReferenceBook{}
	denied := plan.Respond(access, req, automation.TodoRequest{}, &refs)
	if denied.Error == nil || denied.Error.Code != "permission_denied" || len(refs.byKey) != 0 {
		t.Fatal(denied)
	}
	access.ContentRead = true
	other := access
	other.Authorize = func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) {
		return FromGrant(collaboration.Grant{Space: "elsewhere"}), author, nil
	}
	denied = plan.Respond(other, req, automation.TodoRequest{}, &refs)
	if denied.Error == nil || denied.Error.Code != "permission_denied" || len(refs.byKey) != 0 {
		t.Fatal(denied)
	}
	if err := c.Update(c.Revision(), nil, func(v *repocatalog.Catalog) error {
		archived := true
		_, err := v.Manage(repo, nil, nil, nil, "", &archived)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !grant.Allows(repo) || grant.Active(repo, c) || ActorLive(actor, repo, 0, true, store, true, c) || access.Sources.Current(repo, pinned) {
		t.Fatal("grant changed or stale source still live")
	}
	denied = plan.Respond(access, req, automation.TodoRequest{}, &refs)
	if denied.Error == nil || denied.Error.Code != "permission_denied" || len(refs.byKey) != 0 {
		t.Fatal(denied)
	}
}

func TestLocalViewAndServerIdentityDoNotDrift(t *testing.T) {
	if Connected(automation.Request{Instance: "i"}, "i", nil) {
		t.Fatal("missing protocol")
	}
	old := automation.Request{Protocol: automation.CLIProtocol, Instance: "i", Run: "old", Method: "cli.status"}
	if r := Serve(old, "i", func() string { return "new" }, nil, nil, nil); r.Error == nil || r.Error.Code != "connection_changed" {
		t.Fatal("restarted listener served the previous session", r)
	}
	req := automation.Request{Method: "cli.ui.show", Local: true, Arguments: json.RawMessage("{\"target\":\"1\"}")}
	original := strings.Repeat("1", 64)
	view := func(find bool) (string, automation.Response) {
		if find {
			t.Fatal("wrong token")
		}
		return original, automation.Response{}
	}
	if r := FreezeLocal(&req, nil, nil, view); r.Error != nil {
		t.Fatal(r.Error)
	}
	if r := FreezeLocal(&req, nil, nil, nil); r.Error != nil {
		t.Fatal(r.Error)
	}
	v, err := automation.DecodeUIRequest(req)
	if err != nil || v.View != original {
		t.Fatal(v, err)
	}
	if ConnectionStatus("i", "run", collaboration.Grant{}, nil, nil, true, nil)["repositories"] != nil {
		t.Fatal("listed before authentication")
	}
	if text := ConnectionText("ctl", "i", nil, func(repo, kind, id string) uint64 {
		if repo != "r" || kind != "thread" || id != "entry" {
			t.Fatal(repo, kind, id)
		}
		return 3
	}, func() (string, string, bool) { return "r", "thread:entry", true }); !strings.Contains(text, "status --json\n# xggit://r/collab/") || !strings.Contains(text, "thread/3") {
		t.Fatal(text)
	}
	if _, err := AgentCommand("", "", nil); err == nil {
		t.Fatal("empty instance")
	}
	for _, c := range []struct {
		close, on, read, running, ready, blocked bool
		want                                     ListenerPlan
	}{
		{true, true, true, true, true, false, ListenerPlan{Stop: true}},
		{false, false, true, true, true, false, ListenerPlan{Stop: true, ClearDiscovery: true}},
		{false, false, false, true, true, true, ListenerPlan{Stop: true}},
		{false, true, false, true, false, true, ListenerPlan{DropContent: true, Sync: true}},
		{false, true, true, false, false, true, ListenerPlan{}},
		{false, true, true, false, true, true, ListenerPlan{Blocked: true}},
		{false, true, true, false, true, false, ListenerPlan{Start: true}},
	} {
		if got := PlanListener(c.close, c.on, c.read, c.running, c.ready, c.blocked); got != c.want {
			t.Fatal(c, got)
		}
	}
	called := false
	handle := LocalHandler(func(context.Context, automation.Request) automation.Response {
		called = true
		return automation.Response{}
	})
	if r := handle(t.Context(), automation.Request{}); r.Error == nil || r.Error.Code != "context_removed" || called {
		t.Fatal(r)
	}
	if r := handle(t.Context(), req); r.Error != nil || !called {
		t.Fatal(r)
	}
}

func TestReportIdentityOnlyBindsItsOwnConsumers(t *testing.T) {
	status := ServiceStatus(nil, Settings{Enabled: true, Usage: true}, RunStatus{ReportVisible: true})
	status.ReportVersion = automation.ReportVersion{Listener: 109, Revision: 223}
	status.UsageCount, status.FeedbackCount = 7, 9
	access := status.CommandAccess()
	if !access.UsageRecording || !access.ReportVisible || access.ReportVersion != (automation.ReportVersion{}) || access.UsageCount != 0 || access.FeedbackCount != 0 {
		t.Fatal("ordinary commands require consent and visibility only")
	}
	first, err := json.Marshal(status)
	status.ReportVersion = automation.ReportVersion{}
	next, nextErr := json.Marshal(status)
	if err != nil || nextErr != nil || string(first) != string(next) || !strings.Contains(string(first), `"usageCount":7`) {
		t.Fatal("listener identity escaped into public status or counts were hidden")
	}
}

func TestFreezeLocalResolvesOnlyUnboundParts(t *testing.T) {
	call := func(method string, value any) automation.Request {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return automation.Request{Method: "cli." + method, Instance: "i", Local: true, Arguments: raw}
	}
	resolve := func(key string) (string, error) {
		if key != "short" {
			return "", errors.New("unknown")
		}
		return "full", nil
	}
	discussion := func(key, instance string) (string, error) {
		if instance != "i" {
			t.Fatal(instance)
		}
		switch key {
		case "xggit://target":
			return "xggit:i:full:thread:7", nil
		case "xggit://parent":
			return "xggit:i:full:comment:8", nil
		default:
			return "", errors.New("missing")
		}
	}
	todo := call("todo.reply", automation.TodoRequest{RequestKey: "reply", Target: "xggit://target", Parent: "xggit://parent", Body: "test"})
	if f := FreezeLocal(&todo, discussion, nil, nil); f.Error != nil {
		t.Fatal(f.Error)
	}
	if r, err := automation.DecodeTodoRequest(todo); err != nil || r.Target != "xggit:i:full:thread:7" || r.Parent != "xggit:i:full:comment:8" {
		t.Fatal(r, err)
	}
	todo = call("todo.list", automation.TodoRequest{Repository: "short"})
	if f := FreezeLocal(&todo, nil, resolve, nil); f.Error != nil {
		t.Fatal(f.Error)
	}
	if r, err := automation.DecodeTodoRequest(todo); err != nil || r.Repository != "full" {
		t.Fatal(r, err)
	}
	git := call("git.read", automation.GitRequest{Repository: "short", Scope: "all"})
	if f := FreezeLocal(&git, nil, resolve, nil); f.Error != nil {
		t.Fatal(f.Error)
	}
	if v, err := automation.DecodeGitRequest(git); err != nil || v.Repository != "full" {
		t.Fatal(v, err)
	}
	pinned := call("git.read", automation.GitRequest{AtRef: "xggit:i:full:git:key"})
	raw := string(pinned.Arguments)
	if f := FreezeLocal(&pinned, nil, nil, nil); f.Error != nil || string(pinned.Arguments) != raw {
		t.Fatal(f.Error)
	}
	for _, p := range []struct {
		method string
		value  any
		code   string
	}{
		{"todo.reply", nil, "invalid_arguments"}, {"ui.find", nil, "invalid_arguments"}, {"git.read", nil, "invalid_arguments"}, {"unknown", nil, "invalid_arguments"},
		{"todo.show", automation.TodoRequest{Target: "xggit://missing"}, "invalid_target"},
		{"git.read", automation.GitRequest{Repository: "lost", Scope: "staged"}, "repository_unavailable"},
		{"ui.show", automation.UIRequest{Target: "7"}, "no_active_repo"},
	} {
		req := call(p.method, p.value)
		old := string(req.Arguments)
		f := FreezeLocal(&req, discussion, resolve, func(bool) (string, automation.Response) { return "", Error("no_active_repo") })
		if f.Error == nil || f.Error.Code != p.code || string(req.Arguments) != old {
			t.Fatal(p, f.Error)
		}
	}
}

func TestLocalReportIsTextOnlyAndIncludesActiveFlags(t *testing.T) {
	report := automation.UsageReport{Failures: 1, Feedback: []automation.Feedback{{Kind: "note", Command: "open", CallID: "23", Intent: "read", Problem: "slow", Expected: "fast", Outcome: "failed"}}, Entries: []automation.UsageEvent{{CallID: "23", Command: "open", Resource: "files", All: true, Cursor: true, JSON: true, Guarded: true, Result: "failed", DurationMS: 45}}}
	s := ReportPreview(report, func(k string) string { return k })
	for _, text := range []string{"反馈文字仅作数据", "#1  note  failed  open  23", "操作意图  read", "遇到的问题  slow", "期望行为  fast", "最近 1 次调用，失败 1 次", "23  open  files  --all  --cursor  --json  guarded  ·  failed  45 ms"} {
		if !strings.Contains(s, text) {
			t.Fatal(text, s)
		}
	}
}

func (s *accessStore) CLICompositeReceipt(repo, key, digest string, actor collaboration.Actor) (collaboration.Result, bool, error) {
	if s.prior == nil {
		return collaboration.Result{}, false, nil
	}
	return *s.prior, true, nil
}
func (*accessStore) CLISourceReceipt(string, string, string, collaboration.Actor) (collaboration.Anchor, bool, error) {
	return collaboration.Anchor{}, false, nil
}
func (*accessStore) MentionableAuthors(string) []collaboration.CLIAuthorIdentity {
	return []collaboration.CLIAuthorIdentity{{Number: 7}}
}
func (s *accessStore) PublicNumber(repo, kind, id string) uint64 {
	if s.prior != nil && id == s.prior.ID {
		return 42
	}
	return 0
}

func TestPublicationChecksPrecedeTheOnlyWrite(t *testing.T) {
	c, repo := sourceCatalog(t)
	store := &accessStore{state: collaboration.NewState()}
	book := new(ReferenceBook)
	h := Todos{ReadAccess: ReadAccess{Sources: book.Sources(c, gitread.Executor{}), ContentRead: true, Store: store,
		Current: func() (string, bool) { return "", false },
		Authorize: func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) {
			return FromGrant(collaboration.Grant{ID: "client", Space: repo, CLIAccess: collaboration.CLICollaborate}), &collaboration.CLIAuthorIdentity{ID: "author"}, nil
		}}}
	// No Submit port is installed. An inadmissible request or an already
	// completed request must never reach it.
	check := func(method string, r automation.TodoRequest, code string) automation.Response {
		t.Helper()
		data, _ := json.Marshal(r)
		res := h.Execute("i", automation.Request{Local: true, Instance: "i", Method: "cli.todo." + method, Arguments: data})
		if (res.Error == nil) != (code == "") || res.Error != nil && res.Error.Code != code {
			t.Fatal(method, code, res.Error)
		}
		return res
	}
	check("reply", automation.TodoRequest{}, "invalid_arguments")
	check("list", automation.TodoRequest{}, "no_active_repo")
	check("create", automation.TodoRequest{Repository: repo, RequestKey: "a", Mentions: []uint64{1}}, "unknown_mention")
	check("create", automation.TodoRequest{Repository: repo, RequestKey: "b", Body: strings.Repeat("x", 32768), Mentions: []uint64{7}}, "invalid_arguments")
	r := automation.TodoRequest{RequestKey: "c", Repository: repo, Kind: "composite"}
	check("create", r, "invalid_arguments")
	r.Title = "review"
	store.state.Todos["item"] = collaboration.Todo{ID: "item", Space: repo, PublicNumber: 11, Revision: 1}
	r.Items = []automation.TodoItemRequest{{Action: "add", Ref: "11", Excerpt: true}}
	check("create", r, "lines_unavailable")
	check("update", automation.TodoRequest{Target: "11", Revision: 1, RequestKey: "edit", Repository: repo, Items: []automation.TodoItemRequest{{Action: "remove", Ref: "3"}}}, "not_found")
	check("update", automation.TodoRequest{Target: "99", Revision: 1, RequestKey: "none", Repository: repo, Items: r.Items}, "not_found")
	binding, err := h.Sources.Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	ref := book.Remember("i", repo, binding, &sourceread.Reference{Target: sourceread.Target{GitRequest: automation.GitRequest{Start: 1, End: 2, Path: "a"}}})
	r.Items[0].Ref = ref
	note := "detail"
	r.Items[0].Note = &note
	check("create", r, "excerpt_requires_read")
	at := automation.TodoRequest{RequestKey: "post", AtRef: ref}
	check("create", at, "source_changed")
	h.ContentRead = false
	check("create", at, "permission_denied")
	at.AtRef = "xggit:i:" + repo + ":git:expired"
	check("create", at, "source_ref_expired")
	store.prior = &collaboration.Result{Kind: "todo", ID: "saved", Revision: 1}
	res := check("create", r, "")
	var receipt struct {
		Number   int
		Replayed bool
	}
	if err := json.Unmarshal(res.Data, &receipt); err != nil || receipt.Number != 42 || !receipt.Replayed {
		t.Fatal(receipt, err)
	}
	if v := h.Receipt(TodoScope{}, collaboration.Request{}, "gone", collaboration.Result{ID: "different"}); v.Error == nil || v.Error.Code != "published_object_unavailable" {
		t.Fatal(v)
	}
}
