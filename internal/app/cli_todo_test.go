package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCLITodoRoundTripFromRealDiffAndConcurrentReplies(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	space := a.collaborationSpace(s)
	_, excluded := registerManagementRepo(t, a, p)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	panel := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: panel})
	store := a.collaboration.store
	draft, command, err := discussion.DraftRequest(store.Snapshot(), space, p.ID(), panel)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "Native question on a real Git line"
	collabRun(t, a, p, "collaboration.draft", draft)
	root := collabRun(t, a, p, command, draft).Data.(collaboration.Result)
	thread := store.NumberedSnapshot().Threads[root.ID]
	threadNumber := fmt.Sprint(thread.PublicNumber)
	rootNumber := fmt.Sprint(store.PublicNumber(space, "comment", thread.Root))
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + thread.Root})
	localDraft, _, err := discussion.DraftRequest(store.Snapshot(), space, p.ID(), "reply-to:"+thread.Root)
	if err != nil {
		t.Fatal(err)
	}
	localDraft.Body = "private draft stays here"
	collabRun(t, a, p, "collaboration.draft", localDraft)

	newGrant := func(mode string) string {
		t.Helper()
		managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "create", Title: mode})
		id, key := a.collaboration.local.Client(), a.collaboration.local.Secret()
		managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: id, Status: "selected", Body: space, Source: mode, ExpectedRevision: 1})
		return key
	}
	key, readerKey := newGrant("collaborate"), newGrant("read")
	const firstKey, secondKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	first, err := store.RegisterCLIAuthor(key, collaboration.Hash(firstKey), "First reviewer")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.RegisterCLIAuthor(key, collaboration.Hash(secondKey), "Second reviewer")
	if err != nil {
		t.Fatal(err)
	}
	instance, _ := a.cliInstance()
	makeRequest := func(method, grant, author string, r automation.TodoRequest) automation.Request {
		args, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return automation.Request{Method: "cli.todo." + method, Protocol: automation.CLIProtocol, Instance: instance, Run: a.commandRun(), Grant: grant, Author: author, Arguments: args}
	}
	call := func(method, grant, author string, r automation.TodoRequest, want string) automation.Response {
		t.Helper()
		resp := a.readAutomation(makeRequest(method, grant, author, r))
		if resp.Error == nil && want != "" || resp.Error != nil && resp.Error.Code != want {
			t.Fatal(method, resp.Error, want)
		}
		if strings.Contains(string(resp.Data), "private draft") {
			t.Fatal("draft leaked to the CLI")
		}
		return resp
	}
	type view struct {
		Item        cli.TodoItem
		Items       []cli.TodoItem
		Comments    []cli.TodoComment
		Revision    uint64
		Ref         string
		Number      uint64
		NextCursor  string
		ReplyTarget struct {
			Available, Authorized bool
		}
	}
	decode := func(resp automation.Response) view {
		t.Helper()
		var v view
		if err := json.Unmarshal(resp.Data, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	listed := decode(call("list", readerKey, "", automation.TodoRequest{}, ""))
	if len(listed.Items) != 1 || listed.Items[0].Number != thread.PublicNumber {
		t.Fatal(listed)
	}
	shown := decode(call("show", readerKey, "", automation.TodoRequest{Target: threadNumber}, ""))
	if len(shown.Comments) != 1 || shown.Comments[0].Body != draft.Body || shown.Item.SourceRef == "" || shown.Item.Source.Path != "other.txt" || shown.Item.Source.Context != "" {
		t.Fatal(shown)
	}
	if shown.ReplyTarget.Available || shown.ReplyTarget.Authorized {
		t.Fatal("read-only client was offered a writable reply target")
	}
	if allowed := decode(call("show", key, firstKey, automation.TodoRequest{Target: threadNumber}, "")); !allowed.ReplyTarget.Available || !allowed.ReplyTarget.Authorized {
		t.Fatal("collaborating author could not discover the reply target")
	}
	call("list", readerKey, "", automation.TodoRequest{Repository: excluded}, "permission_denied")
	call("reply", readerKey, "", automation.TodoRequest{Target: threadNumber, Body: "forbidden", RequestKey: "read-only"}, "permission_denied")
	call("show", readerKey, "", automation.TodoRequest{Target: strings.Replace(shown.Item.Ref, instance, "fe000000-0000-4000-8000-000000000000", 1)}, "instance_mismatch")

	tt := ui.NewTester(a.view, 1024, 800)
	tt.Frame()
	mount := func() string {
		for _, m := range a.inlineCommentMounts {
			if m.controls.Publish == "comment.reply" {
				return m.scene
			}
		}
		return ""
	}
	scene := mount()
	if scene == "" {
		t.Fatal("reply editor was not mounted")
	}
	queue := make(chan func(), 4)
	originalPost := a.uiPost
	a.uiPost = func(fn func()) { queue <- fn }
	a.prefs.AutomationEnabled = true
	directory := t.TempDir()
	server, err := automation.StartCLI(directory, instance, a.commandRun(), a.queryAutomation)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	rA := automation.TodoRequest{Target: shown.Item.Ref, Parent: rootNumber, Body: "First review", RequestKey: "same-key", Mentions: []uint64{second.Number}}
	rB := automation.TodoRequest{Target: threadNumber, Body: "Second review", RequestKey: "same-key"}
	errs := make(chan error, 2)
	for _, request := range []automation.Request{makeRequest("reply", key, firstKey, rA), makeRequest("reply", key, secondKey, rB)} {
		go func() {
			_, err := automation.CallCLI(context.Background(), directory, instance, request)
			errs <- err
		}()
	}
	for range 2 {
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("reply did not reach UI executor")
		}
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	a.uiPost = originalPost
	tt.Frame()
	if after := store.Snapshot().Drafts[localDraft.DraftID].Body; after != localDraft.Body || a.current() != s || s.current() != p || mount() != scene {
		t.Fatal("background replies displaced the original draft or mount", after, mount(), scene)
	}
	delta := decode(call("show", key, firstKey, automation.TodoRequest{Target: threadNumber, Since: &shown.Revision}, ""))
	if !deltaHasAuthors(delta.Comments, shown.Comments[0].Ref, first.ID, second.ID) {
		t.Fatal(delta.Comments)
	}
	if _, err := store.RenameCLIAuthor(key, firstKey, "First reviewer renamed"); err != nil {
		t.Fatal(err)
	}
	readBeforeRetry, _, _, _ := store.Summary()
	call("reply", key, firstKey, rA, "")
	if readAfterRetry, _, _, _ := store.Summary(); readBeforeRetry != readAfterRetry {
		t.Fatal("retry republished after rename")
	}
	rA.Body = "changed retry"
	call("reply", key, firstKey, rA, "request_key_conflict")
	call("reply", key, firstKey, automation.TodoRequest{Target: threadNumber, Body: "stale revision", Revision: thread.Revision, RequestKey: "stale"}, "revision_conflict")
	if values := decode(call("list", key, secondKey, automation.TodoRequest{MentionsMe: true}, "")); len(values.Items) != 1 || values.Items[0].Number != thread.PublicNumber {
		t.Fatal(values)
	}

	referred := decode(call("create", key, firstKey, automation.TodoRequest{AtRef: shown.Item.SourceRef, Body: "A second question on the same code", RequestKey: "ref"}, ""))
	referredView := decode(call("show", key, firstKey, automation.TodoRequest{Target: referred.Ref}, ""))
	if referredView.Item.Source != shown.Item.Source || referredView.Item.Number == shown.Item.Number || len(referredView.Comments) != 1 {
		t.Fatal(referredView)
	}
	call("reply", key, firstKey, automation.TodoRequest{Target: referred.Ref, Parent: rootNumber, Body: "wrong parent", RequestKey: "wrong"}, "parent_mismatch")
	plain := decode(call("create", key, secondKey, automation.TodoRequest{Repository: space, Title: "Question for the local user", RequestKey: "plain"}, ""))
	var todoID string
	for id, item := range store.NumberedSnapshot().Todos {
		if item.PublicNumber == plain.Number {
			todoID = id
		}
	}
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	page := s.current()
	collabRun(t, a, page, "collaboration.view", collaboration.Request{Kind: "select", Target: todoID})
	collabRun(t, a, page, "thread.create", collaboration.Request{Kind: "todo", Target: todoID, Body: "Local answer to the new question"})
	answer := decode(call("show", key, firstKey, automation.TodoRequest{Target: plain.Ref}, ""))
	if len(answer.Comments) != 1 || answer.Comments[0].Author.Kind != "user" || answer.Comments[0].Body != "Local answer to the new question" {
		t.Fatal(answer)
	}
}

func deltaHasAuthors(rows []cli.TodoComment, parent, first, second string) bool {
	if len(rows) != 2 {
		return false
	}
	authors := map[string]bool{}
	for _, c := range rows {
		if c.Parent != parent || c.Author.ClientID == "" || c.Author.PublicNumber == 0 {
			return false
		}
		authors[c.Author.ID] = true
	}
	return authors[first] && authors[second]
}

func TestCLITodoShowLegacyAndUnavailableRoots(t *testing.T) {
	const space = "repo"
	const instance = "instance"
	state := collaboration.NewState()
	state.Threads["legacy"] = collaboration.Thread{ID: "legacy", Space: space, PublicNumber: 1, Resolved: true, Anchor: collaboration.Anchor{Kind: "repo"}}
	state.Threads["orphan"] = collaboration.Thread{ID: "orphan", Space: space, PublicNumber: 2, Root: "missing"}
	state.Comments["old"] = collaboration.Comment{ID: "old", Thread: "legacy", PublicNumber: 3, Created: 1, Retracted: true,
		Actor: collaboration.Actor{Name: "Original author"}}
	state.Comments["new"] = collaboration.Comment{ID: "new", Thread: "legacy", PublicNumber: 4, Created: 2, Body: "New reply"}
	state.Comments["orphan-reply"] = collaboration.Comment{ID: "orphan-reply", Thread: "orphan", PublicNumber: 5, Body: "No parent record"}
	scope := cli.TodoScope{Instance: instance, State: state, Spaces: map[string]bool{space: true}, CanPublish: true}

	response := scope.Show(automation.TodoRequest{Target: "1"})
	if response.Error != nil {
		t.Fatal(response.Error)
	}
	var view struct {
		Item        cli.TodoItem
		Comments    []cli.TodoComment
		ReplyTarget struct {
			Available bool
			Parent    string
		}
	}
	if err := json.Unmarshal(response.Data, &view); err != nil {
		t.Fatal(err)
	}
	rootRef := "xggit:instance:repo:comment:3"
	if view.Item.Title != "评论已撤回" || view.Item.Body != "评论已撤回" || view.Item.Status != "done" || view.Item.Author.Name != "Original author" ||
		view.ReplyTarget.Available || view.ReplyTarget.Parent != rootRef || len(view.Comments) != 2 || view.Comments[1].Parent != rootRef {
		t.Fatalf("legacy thread projection changed: %+v", view)
	}
	if got := scope.Show(automation.TodoRequest{Target: "2"}); got.Error == nil || got.Error.Code != "not_found" {
		t.Fatalf("unexpected response for a thread without a root: %+v", got)
	}
}

func BenchmarkCLITodoMentionsList(b *testing.B) {
	s := cli.TodoScope{State: collaboration.NewState(), Spaces: map[string]bool{"repo": true}, Author: &collaboration.CLIAuthorIdentity{Number: 7}}
	for i := 0; i < 2000; i++ {
		id := fmt.Sprint(i)
		s.State.Todos[id] = collaboration.Todo{ID: id, Space: "repo", Status: "open", PublicNumber: uint64(i*2 + 1)}
		s.State.Threads[id] = collaboration.Thread{ID: id, Space: "repo", Root: id, Anchor: collaboration.Anchor{Kind: "todo", Todo: id}, PublicNumber: uint64(i*2 + 2)}
		body := "comment"
		if i%20 == 0 {
			body = "ping @#7"
		}
		s.State.Comments[id] = collaboration.Comment{ID: id, Thread: id, Body: body}
	}
	b.ReportAllocs()
	for b.Loop() {
		if result := s.List(automation.TodoRequest{MentionsMe: true}); result.Error != nil {
			b.Fatal(result.Error)
		}
	}
}

func TestCLITodoMentionsIncludeOnlyRelatedPublishedObjects(t *testing.T) {
	s := cli.TodoScope{State: collaboration.NewState(), Spaces: map[string]bool{"r": true, "other": true}, Author: &collaboration.CLIAuthorIdentity{Number: 7}}
	for i, id := range []string{"body", "anchored", "linked", "another-space", "no-mention"} {
		todo := collaboration.Todo{ID: id, Space: "r", Status: "open", PublicNumber: uint64(i + 1)}
		switch id {
		case "body":
			todo.Body = "ask @#7"
		case "linked":
			todo.ThreadIDs = []string{"discussion"}
		case "another-space":
			todo.Space = "other"
			todo.ThreadIDs = []string{"discussion"}
		case "no-mention":
			todo.Body = "@#71"
			todo.ThreadIDs = []string{"old"}
		}
		s.State.Todos[id] = todo
	}
	for i, id := range []string{"discussion", "old"} {
		s.State.Threads[id] = collaboration.Thread{ID: id, Root: id, Space: "r", PublicNumber: uint64(10 + i), Anchor: collaboration.Anchor{Kind: "todo", Todo: []string{"anchored", "no-mention"}[i]}}
		s.State.Comments[id] = collaboration.Comment{ID: id, Thread: id, Body: "root"}
	}
	s.State.Comments["reply"] = collaboration.Comment{ID: "reply", Thread: "discussion", Parent: "discussion", Body: "reply @#7"}
	s.State.Comments["old-reply"] = collaboration.Comment{ID: "old-reply", Thread: "old", Parent: "old", Body: "", Retracted: true}
	response := s.List(automation.TodoRequest{MentionsMe: true})
	var v struct{ Items []cli.TodoItem }
	if response.Error != nil {
		t.Fatal(response.Error)
	}
	if err := json.Unmarshal(response.Data, &v); err != nil {
		t.Fatal(err)
	}
	want := map[uint64]bool{1: true, 2: true, 3: true, 10: true}
	for _, item := range v.Items {
		if !want[item.Number] {
			t.Fatalf("unexpected item: %+v", item)
		}
		delete(want, item.Number)
	}
	if len(want) > 0 {
		t.Fatalf("missing mentioned objects: %v", want)
	}
}
