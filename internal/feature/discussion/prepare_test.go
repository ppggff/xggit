package discussion

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

func storeHost(t *testing.T) *testHost {
	t.Helper()
	store, err := collaboration.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	h := &testHost{page: discussionPage(), access: Environment{Store: store}}
	return h
}
func commitChange(t *testing.T, v *Change) {
	t.Helper()
	before := v.Target()
	effect, err := v.Commit(before)
	if err != nil {
		t.Fatal(err)
	}
	if effect.Kind != "collaboration.applied" || effect.Before.Path != before.Path || (effect.After.Revision != before.Revision) != v.changed {
		t.Fatal("incorrect effect revision")
	}
}
func resolve(t *testing.T, h *testHost, id string, r collaboration.Request) *Change {
	t.Helper()
	v, err := Resolve(h, id, r)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return v
}
func rejected(t *testing.T, h *testHost, id string, r collaboration.Request, contains string) {
	t.Helper()
	if _, err := Resolve(h, id, r); err == nil || !strings.Contains(err.Error(), contains) {
		t.Fatalf("%s accepted or wrong failure: %v (want %s)", id, err, contains)
	}
}
func TestResolveStoreRevisionAndDraftHandoff(t *testing.T) {
	h := storeHost(t)
	store := h.access.Store
	makeView := func(kind, target string) *Change {
		return resolve(t, h, "collaboration.view", collaboration.Request{Kind: kind, Target: target, Repository: "s", Page: "p"})
	}
	empty := makeView("toggle", "")
	if empty.Scope().Prepared || empty.Scope().Changed || len(h.handoffs) != 1 || !empty.SameStore(store) || empty.SameStore(nil) || empty.Target().Path != "s" || empty.CheckView() != nil {
		t.Fatal("pure view or store identity")
	}
	f := Feature()
	for _, c := range f.Commands {
		if c.Definition().ID == "todo.create" {
			if _, err := c.Prepare(h, []byte(`{"repository":"s","page":"p","title":"created","requestId":"new"}`)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(h.plans) != 1 || h.plans[0].Change == nil {
		t.Fatal("missing typed write")
	}
	v := h.plans[0].Change
	id := v.Data().(collaboration.Result).ID
	if len(store.Snapshot().Todos) != 0 || id == "" || !v.Scope().Changed || !v.Scope().Prepared {
		t.Fatal("preparation wrote before publication")
	}
	commitChange(t, v)
	if empty.CheckView() == nil || CheckOpen(store, "s", id) != nil || CheckOpen(store, "other", id) == nil {
		t.Fatal("stale view or wrong repository")
	}
	if _, err := v.Commit(v.Target()); !errors.Is(err, collaboration.ErrConflict) {
		t.Fatal("stale candidate", err)
	}
	if _, ok := v.unsaved(Local{}); ok {
		t.Fatal("ordinary write treated as draft")
	}
	published, p := Current(nil, store, "s", Local{})
	if p.Builds() != 1 || p.Generation() == 0 || p.HasPrivateRecords() || len(published.state.Todos) != 1 || p.HasEntries() {
		t.Fatal("wrong publication")
	}
	editor := makeView("edit", "todo:"+id)
	if !editor.changed || len(store.Snapshot().Drafts) != 0 {
		t.Fatal("editor published early")
	}
	commitChange(t, editor)
	h.page.Notes = editor.Applied("p", pagekind.Todo, h.page.Notes, Local{}).State
	r, _, err := DraftRequest(store.Snapshot(), "s", "p", "todo:"+id)
	if err != nil {
		t.Fatal(err)
	}
	r.Title = "my title"
	r.RequestID = "draft"
	for _, field := range []string{"kind", "commit", "type"} {
		proposal := r
		switch field {
		case "kind":
			proposal.Kind = "todo:other"
		case "commit":
			proposal.OID = "other"
		case "type":
			proposal.TodoType = collaboration.TodoComposite
		}
		rejected(t, h, "collaboration.draft", proposal, "草稿类型或提交")
	}
	draft := resolve(t, h, "collaboration.draft", r)
	pending, ok := draft.unsaved(Local{})
	if !ok || pending.Draft(r.DraftID).Title != "my title" {
		t.Fatal("save failure lost input")
	}
	if got, q := Current(p, store, "s", pending); q != p || q.Builds() != 1 || got.state.Drafts[r.DraftID].Title != "my title" || len(published.state.Drafts) != 0 {
		t.Fatal("local overlay was cached or lost")
	}
	commitChange(t, draft)
	invalid := r
	invalid.Kind = "unrelated"
	rejected(t, h, "todo.update", invalid, "引用说明草稿类型无效")
	if store.Snapshot().Drafts[r.DraftID].Title != "my title" {
		t.Fatal("rejection consumed a saved draft")
	}
	applied := draft.Applied("p", pagekind.Todo, h.page.Notes, pending)
	if applied.Local.Count() != 0 || applied.State.Editing() != r.Kind {
		t.Fatal("draft save closed editor")
	}
	h.page.Notes = applied.State
	if !reflect.DeepEqual(h.page.Notes.View(), editor.view.Clone()) {
		t.Fatal("input pose changed")
	}
	found := resolve(t, h, "todo.get", collaboration.Request{Repository: "s", Target: id})
	if found.Data().(map[string]any)["todo"].(collaboration.Todo).Title != "created" {
		t.Fatal("draft changed public record")
	}
	incoming := Input{Editing: r.Kind, Request: r, BeforeTitle: "my title"}
	incoming.Request.Body = "draft body"
	proposal, save, err := incoming.Handoff(store, Local{}, "s", "p", true)
	if err != nil || !save || proposal.Title != "my title" || proposal.Body != "draft body" {
		t.Fatal("did not preserve untouched title", err)
	}
	incoming.BeforeTitle = "old title"
	incoming.Request.Title = "different title"
	if _, _, err := incoming.Handoff(store, Local{}, "s", "p", true); err == nil {
		t.Fatal("overwrote newer title")
	}
	incoming.Queued = true
	h.editors = []Editor{{Target: true, Input: &incoming}}
	if _, err := Resolve(h, "collaboration.draft", r); err == nil || err.(*feature.Rejection).Code != "input_pending" {
		t.Fatal("queued input accepted")
	}
	incoming.Queued = false
	incoming.Composing = true
	if _, err := Resolve(h, "collaboration.draft", r); err == nil || err.(*feature.Rejection).Code != "input_in_progress" {
		t.Fatal("composition overwritten")
	}
	incoming.Composing = false
	h.editors = nil
	before := store.Snapshot().Revision
	h.handoff = func(active bool) error {
		h.handoff = nil
		final := proposal
		final.RequestID = "during-handoff"
		commitChange(t, resolve(t, h, "collaboration.draft", final))
		return nil
	}
	closeEditor := makeView("close", "")
	if closeEditor.before.Revision != before+1 || closeEditor.CheckView() != nil || store.Snapshot().Drafts[r.DraftID].Body != "draft body" {
		t.Fatal("handoff did not restart preparation at latest generation")
	}
	v.Release()
	if v.before.Version != 0 || v.next.Version != 0 || v.secret != "" {
		t.Fatal("candidate retained at end")
	}
	if summary := Summary(store, ""); summary["available"] != true || summary["revision"] != store.Snapshot().Revision {
		t.Fatal("wrong summary")
	}
}
func TestInputHandoffRejectsQueuesAndReconcilesOnlyUntouchedFields(t *testing.T) {
	h := storeHost(t)
	r := collaboration.Request{DraftID: "p/todo:new", Page: "p", Kind: "todo:new", Repository: "s"}
	for _, tc := range []struct {
		input Input
		code  string
	}{
		{Input{Queued: true}, "input_pending"}, {Input{Composing: true}, "input_in_progress"}, {Input{}, "input_save_failed"},
	} {
		if _, ok, err := tc.input.Handoff(nil, Local{}, "s", "p", false); ok || err == nil || err.(*feature.Rejection).Code != tc.code {
			t.Fatal(tc.code, err)
		}
	}
	input := Input{Request: r, Editing: r.Kind}
	local := Local{}.WithPending(collaboration.Draft{ID: r.DraftID, Title: "pending"})
	if _, _, err := input.Handoff(h.access.Store, local, "s", "p", false); err == nil {
		t.Fatal("pending draft lost")
	}
	if _, save, err := input.Handoff(h.access.Store, Local{}, "s", "p", false); save || err != nil {
		t.Fatal("unmodified input saved")
	}
	if _, save, err := input.Handoff(h.access.Store, Local{}, "s", "p", true); save || err != nil {
		t.Fatal("identical text saved")
	}
	if _, save, err := input.Handoff(h.access.Store, Local{}, "s", "other", true); save || err == nil {
		t.Fatal("wrong owner accepted")
	}
	current := r
	current.Title = "newer"
	draft := r
	draft.Body = "body"
	if !ReconcileInput(Local{}, r, current, "collaboration.draft", &draft) || draft.Title != "newer" || draft.Body != "body" {
		t.Fatal("lost independent update")
	}
	draft = r
	if ReconcileInput(Local{}, r, current, "composer.publish", &draft) {
		t.Fatal("unseen fields published")
	}
	draft.Title = "typed"
	if ReconcileInput(Local{}, r, current, "collaboration.draft", &draft) {
		t.Fatal("concurrent title overwritten")
	}
	draft = r
	if !ReconcileInput(local, r, current, "collaboration.draft", &draft) || draft.Title != "pending" {
		t.Fatal("pending title lost")
	}
	if input.Unfinished() {
		t.Fatal("clean input flagged")
	}
	for _, edit := range []func(*Input){func(v *Input) { v.Queued = true }, func(v *Input) { v.Composing = true }, func(v *Input) { v.Request.Title = "changed" }, func(v *Input) { v.Request.Body = "changed" }} {
		altered := input
		edit(&altered)
		if !altered.Unfinished() {
			t.Fatal("unsettled input accepted")
		}
	}
}
func TestResolveRejectsUnverifiedAndCrossSourceInputs(t *testing.T) {
	h := storeHost(t)
	r := collaboration.Request{RequestID: "private", Repository: "s", Page: "p"}
	h.Closes = true
	rejected(t, h, "todo.create", r, "关闭")
	h.Closes = false
	h.access.Actor = &collaboration.Actor{Kind: "agent", ID: "agent"}
	for _, id := range []string{"thread.delete", "collaboration.draft", "collaboration.view", "collaboration.grant", "collaboration.client", "collaboration.management"} {
		rejected(t, h, id, r, "外部客户端")
	}
	r.MarkNumber = 1
	rejected(t, h, "todo.update", r, "核验")
	h.access.Actor = nil
	r.MarkNumber = 0
	r.CLICompositeKey = "untrusted"
	rejected(t, h, "todo.create", r, "核验")
	r.CLICompositeKey = ""
	for _, item := range []collaboration.TodoItem{{Excerpt: "text"}, {SourceMark: 1}, {ProposedBy: collaboration.Actor{ID: "fake"}}, {Source: collaboration.TodoSource{Path: "a"}}} {
		r.ItemChanges = []collaboration.TodoItemChange{{Item: item}}
		rejected(t, h, "todo.create", r, "核验")
	}
	r.ItemChanges = nil
	h.pageErr = errors.New("no page")
	rejected(t, h, "todo.create", r, "no page")
	h.pageErr = nil
	h.page.Space = ""
	rejected(t, h, "todo.create", r, "登记")
	h.page = discussionPage()
	r.DraftID = "other/todo:new"
	rejected(t, h, "collaboration.draft", r, "不属于")
	r.DraftID = "p/todo:new"
	r.Target = "wrong"
	rejected(t, h, "collaboration.draft", r, "不匹配")
	r.Target, r.DraftID = "", ""
	r.Kind = "commit"
	r.OID = "unseen"
	rejected(t, h, "thread.create", r, "上下文")
	r.Anchor = collaboration.Anchor{Kind: "commit", OID: "unseen"}
	rejected(t, h, "thread.create", r, "内容已变化")
	h.access.publication = &verifiedPublication{"todo.create", r, r}
	rejected(t, h, "todo.create", r, "后台协作")
	h.access.publication = nil
	h.page.Kind, h.page.Notes = pagekind.History, State{}
	for _, kind := range []string{"split", "select", "filter", "tag", "branch", "new", "find-mode", "find-query", "find-move", "scroll"} {
		if _, err := Resolve(h, "collaboration.view", collaboration.Request{Kind: kind}); err == nil {
			t.Fatal(kind, "on history")
		}
	}
	rejected(t, h, "collaboration.view", collaboration.Request{Kind: "toggle", Reading: &collaboration.DiscussionAnchor{}}, "仅用于滚动")
}
func TestManagementChangesRequireCurrentTargetAndRevision(t *testing.T) {
	h := storeHost(t)
	r := collaboration.Request{Kind: "create", Title: " Client "}
	rejected(t, h, "collaboration.client", r, "目录不可用")
	catalog, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(catalog.Close)
	h.access.Catalog = catalog
	rejected(t, h, "collaboration.client", collaboration.Request{Kind: "create", Title: strings.Repeat("a", 129)}, "128")
	created := resolve(t, h, "collaboration.client", r)
	commitChange(t, created)
	id := created.result.ID
	if id == "" || created.secret == "" || h.access.Store.Snapshot().Grants[id].Name != "Client" {
		t.Fatal("incomplete creation")
	}
	h.access.Destination = "grants"
	rejected(t, h, "collaboration.management", collaboration.Request{Kind: "grants", Target: "missing"}, "客户端不存在")
	h.access.Destination = "unknown"
	rejected(t, h, "collaboration.management", collaboration.Request{Kind: "unknown", Target: id}, "无效协作管理页面")
	h.access.Destination = "grants"
	v := resolve(t, h, "collaboration.management", collaboration.Request{Kind: "grants", Target: id})
	if v.AppliedWithoutPage(Management{}, Local{}).Management.Client() != id {
		t.Fatal("client selection dropped")
	}
	rejected(t, h, "collaboration.management", collaboration.Request{Kind: "drafts"}, "已变化")
	h.access.Destination = "drafts"
	v = resolve(t, h, "collaboration.management", collaboration.Request{Kind: "drafts"})
	if space, explicit := v.AppliedWithoutPage(Management{}, Local{}).Management.Space(); space != "" || !explicit {
		t.Fatal("explicit all repositories lost")
	}
	rejected(t, h, "collaboration.management", collaboration.Request{Kind: "drafts", Target: "missing"}, "不存在")
	r = collaboration.Request{Kind: "scope", Target: id, Status: "selected", ExpectedRevision: created.result.Revision}
	r.Body = "missing"
	rejected(t, h, "collaboration.client", r, "仓库范围")
	r.Body, r.Source = "", "other"
	rejected(t, h, "collaboration.client", r, "CLI")
	r.Source = collaboration.CLICollaborate
	for _, kind := range []string{"scope", "disable", "enable", "delete"} {
		r.Kind = kind
		v := resolve(t, h, "collaboration.client", r)
		commitChange(t, v)
		rejected(t, h, "collaboration.client", r, "已变化")
		g, ok := h.access.Store.Snapshot().Grants[id]
		if ok != (kind != "delete") || ok && (g.Disabled != (kind == "disable") || g.CLIAccess != collaboration.CLICollaborate) {
			t.Fatal(kind)
		}
		r.ExpectedRevision = v.result.Revision
	}
	if got, err := Resolve(h, "collaboration.grant", collaboration.Request{Title: "agent", StatusWrite: true}); err != nil || got.secret == "" {
		t.Fatal("grant", err)
	} else {
		commitChange(t, got)
		next := resolve(t, h, "collaboration.revoke", collaboration.Request{Target: got.result.ID})
		commitChange(t, next)
		if !h.access.Store.Snapshot().Grants[got.result.ID].Revoked {
			t.Fatal("revocation lost")
		}
	}
	rejected(t, h, "collaboration.revoke", collaboration.Request{Target: "other"}, "不存在")
	rejected(t, h, "collaboration.grant", collaboration.Request{Title: " "}, "名称")
}
