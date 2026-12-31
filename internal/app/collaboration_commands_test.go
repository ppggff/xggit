package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/repocatalog"
)

func collaborationFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	a, p, wait := readingFixture(t)
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	useCatalog(a, store)
	a.syncCatalog(p.repo)
	a.loadCollaboration()
	t.Cleanup(func() { a.collaboration.store.Close(); a.catalog.Store().Close() })
	if a.collaborationSpace(a.current()) == "" {
		t.Fatal("no space")
	}
	return a, p, wait
}
func collabRun(t *testing.T, a *App, p *page, cmd string, r collaboration.Request) cmdexec.Result {
	t.Helper()
	r.Repository = a.repositoryCommandKey(a.current())
	r.Page = p.ID()
	v := a.submitCollaboration(cmd, r)
	if v.Error != nil {
		t.Fatal(cmd, v.Error)
	}
	return v
}
func TestCollaborationCommandsDraftsAndIsolation(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("original search draft"))
	before := viewerFingerprint(t, p.repo.Path)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	space := a.collaborationSpace(a.current())
	r, cmd, e := discussion.DraftRequest(a.collaboration.store.Snapshot(), space, p.ID(), p.notes.Editing())
	if e != nil {
		t.Fatal(e)
	}
	r.Body = "整体评论中文草稿"
	collabRun(t, a, p, "collaboration.draft", r)
	saved := capturePage(p)
	q := newPage(p.repo, "restored", "history")
	applyPageInputs(q, saved)
	if !reflect.DeepEqual(q.notes.Panel(), p.notes.Panel()) {
		t.Fatal("view not restored")
	}
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todoPage := a.current().current()
	if todoPage.Kind() != "todo" || p.timeline.Draft().Text() != "original search draft" {
		t.Fatal("page creation altered original")
	}
	v := collabRun(t, a, p, cmd, r)
	var result collaboration.Result
	raw, _ := json.Marshal(v.Data)
	json.Unmarshal(raw, &result)
	if result.ID == "" {
		t.Fatal(v)
	}
	if len(a.collaboration.store.Snapshot().Drafts) != 0 {
		t.Fatal("published draft retained")
	}
	collabRun(t, a, todoPage, "todo.create-from-thread", collaboration.Request{Target: result.ID, ExpectedRevision: 1, Title: "跟进"})
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("git changed")
	}
	if len(a.collaboration.store.Snapshot().Todos) != 1 {
		t.Fatal("no todo")
	}
}
func TestCollaborationExternalAuthorization(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	a.prefs.AutomationEnabled = true
	raw, _ := json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Title: "AI task", RequestID: "retry"})
	req := automation.Request{Method: "collaboration", Run: a.commandRun(), Command: "todo.create", Grant: "invalid", Arguments: raw}
	if (cliService{window: a}).executeCollaborationAutomation(req).Error == nil {
		t.Fatal("missing grant accepted")
	}
	collabRun(t, a, p, "collaboration.grant", collaboration.Request{Title: "Test agent"})
	req.Grant = a.collaboration.local.Secret()
	service := cliService{window: a}
	for _, tc := range []struct{ run, page, want string }{{"stale", p.ID(), "stale_run"}, {req.Run, "expired", "unknown_repository"}} {
		bad := req
		bad.Run = tc.run
		bad.Arguments, _ = json.Marshal(collaboration.Request{Page: tc.page, Title: "blocked", RequestID: "retry"})
		if reply := service.executeCollaborationAutomation(bad); reply.Error == nil || reply.Error.Code != tc.want || len(a.collaboration.store.Snapshot().Todos) != 0 {
			t.Fatal(tc, reply.Error)
		}
	}
	v := (cliService{window: a}).executeCollaborationAutomation(req)
	if v.Error != nil {
		t.Fatal(v.Error)
	}
	v = (cliService{window: a}).executeCollaborationAutomation(req)
	if v.Error != nil {
		t.Fatal(v.Error)
	}
	s := a.collaboration.store.Snapshot()
	if len(s.Todos) != 1 {
		t.Fatal("retry duplicated")
	}
	for _, td := range s.Todos {
		if td.Actor.Kind != "agent" {
			t.Fatal("untrusted author")
		}
	}
	conflict := req
	conflict.Arguments, _ = json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Title: "different content", RequestID: "retry"})
	if reply := service.executeCollaborationAutomation(conflict); reply.Error == nil || a.collaboration.store.Snapshot().Revision != s.Revision {
		t.Fatal("request identity reused for different terms", reply.Error)
	}
	local := collabRun(t, a, p, "todo.create", collaboration.Request{Title: "local after failed external request"}).Data.(collaboration.Result)
	if td := a.collaboration.store.Snapshot().Todos[local.ID]; td.Actor.Kind != "user" || td.Actor.ClientID != "" {
		t.Fatal("authentication crossed request boundary", td.Actor.Kind)
	}
	req.Command = "repo.close"
	if (cliService{window: a}).executeCollaborationAutomation(req).Error == nil {
		t.Fatal("arbitrary execution")
	}
	for _, g := range s.Grants {
		collabRun(t, a, p, "collaboration.revoke", collaboration.Request{Target: g.ID})
	}
	req.Command = "todo.create"
	if (cliService{window: a}).executeCollaborationAutomation(req).Error == nil {
		t.Fatal("revoked allowed")
	}
}

func TestCollaborationAIKeepsUserDraftAndRetryView(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	r, _, _ := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(a.current()), p.ID(), p.notes.Editing())
	r.Title = "用户草稿"
	r.Body = "尚未发布"
	collabRun(t, a, p, "collaboration.draft", r)
	before := a.collaboration.store.Snapshot().Drafts
	view := p.notes.Panel()
	collabRun(t, a, p, "collaboration.grant", collaboration.Request{Title: "test"})
	raw, _ := json.Marshal(collaboration.Request{Repository: p.repo.Identity(), Page: p.ID(), Title: "AI created", RequestID: "ai-1"})
	req := automation.Request{Method: "collaboration", Run: a.commandRun(), Command: "todo.create", Grant: a.collaboration.local.Secret(), Arguments: raw}
	for range 2 {
		res := (cliService{window: a}).executeCollaborationAutomation(req)
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		if strings.Contains(string(res.Data), "originContext") {
			t.Fatal("unrelated context leaked")
		}
	}
	if !reflect.DeepEqual(p.notes.Panel(), view) || !reflect.DeepEqual(before, a.collaboration.store.Snapshot().Drafts) {
		t.Fatal("AI affected user draft/view")
	}
}
func TestCollaborationResumeCommitDraftFromClosedPage(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	space := a.collaborationSpace(a.current())
	edit := "thread:commit:" + p.CommitID()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: edit})
	r, _, _ := discussion.DraftRequest(a.collaboration.store.Snapshot(), space, p.ID(), edit)
	r.Body = "保留的评论"
	collabRun(t, a, p, "collaboration.draft", r)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "resume", Target: r.DraftID})
	r, cmd, e := discussion.DraftRequest(a.collaboration.store.Snapshot(), space, q.ID(), q.notes.Editing())
	if e != nil {
		t.Fatal(e)
	}
	collabRun(t, a, q, cmd, r)
	if len(a.collaboration.store.Snapshot().Threads) != 1 {
		t.Fatal("resumed publish failed")
	}
}
func TestCollaborationThreadQueryPagination(t *testing.T) {
	s := collaboration.NewState()
	s.Threads["thread"] = collaboration.Thread{ID: "thread", Space: "repo"}
	for i := range 110 {
		id := fmt.Sprintf("%03d", i)
		s.Comments[id] = collaboration.Comment{ID: id, Thread: "thread", Body: strings.Repeat("中", 10000)}
	}
	cursor := ""
	count := 0
	for {
		v, e := discussion.Query(s, "thread.get", collaboration.Request{Repository: "repo", Target: "thread", Cursor: cursor})
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(v)
		if len(b) > 300000 {
			t.Fatal("unbounded")
		}
		m := v.(map[string]any)
		count += len(m["comments"].([]collaboration.Comment))
		cursor = m["nextCursor"].(string)
		if cursor == "" {
			break
		}
	}
	if count != 110 {
		t.Fatal(count)
	}
}

func TestCollaborationFailedDraftSaveRetainsCandidate(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	r, _, _ := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(a.current()), p.ID(), p.notes.Editing())
	r.Title = "不得丢失"
	r.Body = "写盘失败时保留输入"
	dir := filepath.Dir(prefPath())
	moved := dir + "-moved"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	result := a.submitCollaboration("collaboration.draft", r)
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	if result.Error == nil || a.collaboration.local.Draft(r.DraftID).Body != r.Body {
		t.Fatal("failed save discarded input", result.Error)
	}
	if a.prepareApplicationClose() == nil {
		t.Fatal("allowed close with unsaved input")
	}
	collabRun(t, a, p, "collaboration.draft", r)
	if a.collaboration.local.Count() != 0 {
		t.Fatal("retry not cleared")
	}
}
func TestCollaborationReadCommandsArePureAndBodyPrivate(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "x", Body: "private published body"})
	before := a.collaboration.store.Snapshot()
	v := collabRun(t, a, p, "todo.list", collaboration.Request{})
	if len(v.Receipts) != 0 || !reflect.DeepEqual(before, a.collaboration.store.Snapshot()) {
		t.Fatal("query wrote state")
	}
	for _, entry := range a.operationStore().Snapshot() {
		if entry.Command != nil && strings.Contains(string(entry.Command.Arguments), "private published body") {
			t.Fatal("body leaked to operation history")
		}
	}
}

func TestCollaborationTodoSnapshotRestoresWithoutDetailOrReplay(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	original := a.current().current()
	original.restoreCollaborationView(collaborationView{Filter: "doing", Query: "独立筛选", Editing: "todo:new", Scroll: 24, ListScroll: 12})
	saved := capturePage(original)
	q := newPage(p.repo, "Todo", "todo")
	q.awaitRestore(&saved)
	s := a.current()
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	count := a.commands.Len()
	a.readRestoredPage(s, q)
	deadline := time.After(10 * time.Second)
	for q.restoring() || q.primaryJob.Busy {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("Todo restore timed out", q.primaryJob.Err)
		}
	}
	if q.primaryJob.Err != "" || q.parkedReading() != nil || !reflect.DeepEqual(q.collaborationValue(), original.collaborationValue()) || q.detailJob.Busy || q.fileJob.Busy || a.commands.Len() != count {
		t.Fatal("Todo restoration changed view, failed or replayed work", q.primaryJob.Err, q.notes.Panel())
	}
}

func TestCollaborationNestedDraftAndPageFoldIsolation(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.CommitID(), Body: "root"})
	state := a.collaboration.store.Snapshot()
	var th collaboration.Thread
	for _, item := range state.Threads {
		th = item
	}
	root := collaboration.RootComment(state, th.ID)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + root})
	r, cmd, e := discussion.DraftRequest(a.collaboration.store.Snapshot(), th.Space, p.ID(), p.notes.Editing())
	if e != nil || cmd != "comment.reply" || r.Parent != root {
		t.Fatal(r, cmd, e)
	}
	r.Body = "嵌套回复草稿"
	collabRun(t, a, p, "collaboration.draft", r)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "collapse", Target: root, Status: "true"})
	saved := capturePage(p)
	q := newPage(p.repo, "restored", "history")
	applyPageInputs(q, saved)
	if !q.notes.Collapsed()[root] {
		t.Fatal("fold not restored")
	}
	{
		v := q.collaborationValue()
		delete(v.Collapsed, root)
		q.installCollaborationView(v)
	}
	if !p.notes.Collapsed()[root] || !saved.Collaboration.Collapsed[root] {
		t.Fatal("snapshot map alias")
	}
	got, _, e := discussion.DraftRequest(a.collaboration.store.Snapshot(), th.Space, p.ID(), p.notes.Editing())
	if e != nil || got.Parent != root || got.Body != r.Body {
		t.Fatal("draft lost", got, e)
	}
}

func TestCollaborationLateDraftSaveKeepsCapturedTarget(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.CommitID(), Body: "root"})
	state := a.collaboration.store.Snapshot()
	var th collaboration.Thread
	for _, v := range state.Threads {
		th = v
	}
	oldKey := "reply:" + th.ID
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: oldKey})
	old, _, _ := discussion.DraftRequest(a.collaboration.store.Snapshot(), th.Space, p.ID(), oldKey)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + th.Root})
	old.Body = "此前编辑器的最后输入"
	collabRun(t, a, p, "collaboration.draft", old)
	saved := a.collaboration.store.Snapshot().Drafts[old.DraftID]
	if saved.Kind != oldKey || saved.Body != old.Body || saved.Parent != "" {
		t.Fatal("late save retargeted", saved)
	}
}
