package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

type compositeTestView struct {
	Ref          string
	Number       uint64
	Revision     uint64
	Item         cli.TodoItem
	Items        []cli.CompositeItem
	SelectedItem cli.CompositeItem
	Comments     []cli.TodoComment
	SourceRead   sourceread.Result
	Source       sourceread.Result
}

func compositeAPICall(t *testing.T, a *App, req automation.Request, method string, input any, want string) compositeTestView {
	t.Helper()
	req.Method = method
	req.Arguments, _ = json.Marshal(input)
	post := a.uiPost
	a.uiPost = func(fn func()) { fn() }
	reply := a.queryAutomation(t.Context(), req)
	a.uiPost = post
	if reply.Error != nil && reply.Error.Code != want || reply.Error == nil && want != "" {
		t.Fatalf("%s failed: %v, expected %q", method, reply.Error, want)
	}
	var result compositeTestView
	if reply.Error == nil {
		if err := json.Unmarshal(reply.Data, &result); err != nil {
			t.Fatal(err, string(reply.Data))
		}
	}
	return result
}

func TestCLICompositeReferencesAndIndependentReplies(t *testing.T) {
	a, p, wait, first, second := cliUIFixture(t)
	space := a.collaborationSpace(a.current())
	_, excluded := registerManagementRepo(t, a, p)
	store := a.collaboration.store
	call := func(req automation.Request, verb string, r automation.TodoRequest, want string) compositeTestView {
		t.Helper()
		return compositeAPICall(t, a, req, "cli.todo."+verb, r, want)
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "old", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	root := collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "line", Anchor: anchor, Body: "source question"}).Data.(collaboration.Result)
	th := store.NumberedSnapshot().Threads[root.ID]
	thNum := fmt.Sprint(th.PublicNumber)
	parent := fmt.Sprint(store.PublicNumber(space, "comment", th.Root))
	ref := cliTestLineRef(t, a, first.Instance, anchor)
	view := cliUIViewFor(t, a, first)
	var marks struct{ Group cli.MarkGroup }
	marked := cliUICall(t, a, first, "mark.set", automation.UIRequest{View: view.View,
		Items: []automation.UIMarkItem{{At: ref, Label: "Mark's explanation"}}}, "")
	if err := json.Unmarshal(marked, &marks); err != nil {
		t.Fatal(err)
	}
	mark := marks.Group.Items[0].Number
	nested := call(second, "create", automation.TodoRequest{Repository: space, Kind: "composite", Title: "Nested", RequestKey: "nested"}, "")
	q := automation.TodoRequest{Repository: space, Kind: "composite", Title: "Review", RequestKey: "review", Items: []automation.TodoItemRequest{
		{Action: "add", Ref: thNum}, {Action: "add", Ref: fmt.Sprint(mark), Excerpt: true}, {Action: "add", Ref: nested.Ref},
		{Action: "add", Ref: parent},
	}}
	created := call(first, "create", q, "")
	shown := call(first, "show", automation.TodoRequest{Target: created.Ref}, "")
	call(first, "update", automation.TodoRequest{Target: created.Ref, Revision: shown.Item.Revision,
		RequestKey: "unshared-target", Items: []automation.TodoItemRequest{{Action: "add",
			Ref: fmt.Sprintf("xggit:%s:%s:todo:%d", first.Instance, excluded, nested.Number)}}}, "permission_denied")
	if shown.Item.Type != "composite" || len(shown.Items) != 4 ||
		shown.Items[0].TargetNumber != th.PublicNumber || shown.Items[1].SourceMark != mark ||
		shown.Items[1].Number == mark || shown.Items[1].Note != "Mark's explanation" ||
		!shown.Items[1].HasExcerpt || shown.Items[1].Excerpt != "" ||
		shown.Items[2].TargetNumber != nested.Number || shown.Items[3].ReplyParent == "" ||
		shown.Items[3].ReplyTarget != shown.Items[0].TargetRef {
		t.Fatalf("wrong composite: %+v", shown)
	}
	item := shown.Items[1]
	cliUICall(t, a, first, "mark.clear", automation.UIRequest{Group: marks.Group.Number, Revision: marks.Group.Revision}, "")
	a.automation.references = cli.ReferenceBook{}
	replay := call(first, "create", q, "")
	if replay.Ref != created.Ref {
		t.Fatal("retry lost its receipt after clearing the mark", replay)
	}
	q.Title += " altered"
	call(first, "create", q, "request_key_conflict")

	edits := automation.TodoRequest{Target: created.Ref, Revision: shown.Item.Revision, RequestKey: "move", Items: []automation.TodoItemRequest{
		{Action: "move", Ref: item.Ref, Position: 1}, {Action: "remove", Ref: fmt.Sprint(shown.Items[2].Number)},
	}}
	call(second, "update", edits, "invalid_target")
	call(first, "update", edits, "")
	edits.RequestKey = "stale-move"
	call(first, "update", edits, "revision_conflict")
	call(second, "show", automation.TodoRequest{Target: nested.Ref}, "")
	shown = call(first, "show", automation.TodoRequest{Target: created.Ref}, "")
	if len(shown.Items) != 3 || shown.Items[0].Number != item.Number || shown.Items[1].TargetNumber != th.PublicNumber {
		t.Fatal(shown.Items)
	}
	qSource := automation.TodoRequest{Target: created.Ref, Item: item.Ref, Source: true}
	evidence := call(second, "show", qSource, "")
	if evidence.SelectedItem.Excerpt == "" || evidence.SourceRead.Status != "current" || evidence.SourceRead.Side != "old" {
		t.Fatal("could not read the saved old-side mark", evidence)
	}
	a.prefs.AutomationContentRead = false
	denied := call(second, "show", qSource, "")
	if denied.SelectedItem.Excerpt != "" || denied.SelectedItem.Title != "" || denied.SourceRead.Status != "permission_denied" {
		t.Fatal("saved Git content escaped permission checks", denied)
	}
	a.prefs.AutomationContentRead = true
	call(second, "reply", automation.TodoRequest{Target: thNum, Parent: parent, Body: "reply at source", RequestKey: "source-reply"}, "")
	call(second, "reply", automation.TodoRequest{Target: created.Ref, Parent: parent, Body: "wrong parent", RequestKey: "wrong-parent"}, "parent_mismatch")
	call(first, "reply", automation.TodoRequest{Target: created.Ref, Body: "reply at composite", RequestKey: "composite-reply"}, "")
	shown = call(first, "show", automation.TodoRequest{Target: created.Ref}, "")
	source := call(second, "show", automation.TodoRequest{Target: thNum}, "")
	if len(shown.Comments) != 1 || shown.Comments[0].Body != "reply at composite" ||
		len(source.Comments) != 2 || source.Comments[1].Body != "reply at source" || source.Comments[1].Parent != shown.Items[2].ReplyParent {
		t.Fatal(shown.Comments, source.Comments)
	}
}

func TestCLICompositeMutableSourceAndNativeOpen(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	space := a.collaborationSpace(a.current())
	call := func(method string, input any, want string) compositeTestView {
		t.Helper()
		return compositeAPICall(t, a, req, method, input, want)
	}
	git := call("cli.git.read", automation.GitRequest{Repository: space, Version: "worktree", Path: "other.txt", Start: 1, End: 1}, "")
	reference := git.Source.Ref
	if reference == "" {
		t.Fatal(git)
	}
	created := call("cli.todo.create", automation.TodoRequest{Repository: space, Kind: "composite", Title: "Current", RequestKey: "create-working",
		Items: []automation.TodoItemRequest{{Action: "add", Ref: reference, Excerpt: true}}}, "")
	shown := call("cli.todo.show", automation.TodoRequest{Target: created.Ref}, "")
	if len(shown.Items) != 1 || shown.Items[0].LocationStatus != "needs_check" {
		t.Fatal(shown)
	}
	var todo collaboration.Todo
	for _, t := range a.collaboration.store.NumberedSnapshot().Todos {
		if t.PublicNumber == created.Number {
			todo = t
			break
		}
	}
	readRun(t, a, wait, "todo.open", actionExample{Target: todo.ID})
	page := a.current().current()
	m := a.collaborationModel(a.current(), page, false, nil)
	if len(m.TodoReferences) != 1 || m.TodoReferences[0].Excerpt == "" ||
		m.TodoReferences[0].Number != shown.Items[0].Number {
		t.Fatal(m.TodoReferences)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	read := call("cli.todo.show", automation.TodoRequest{Target: created.Ref, Item: shown.Items[0].Ref, Source: true}, "")
	if read.SourceRead.Status != "source_changed" || read.SelectedItem.Excerpt == "" || strings.Contains(read.SelectedItem.Excerpt, "changed") {
		t.Fatal("a stale working location did not retain only the saved excerpt", read)
	}
	res := a.ExecuteUICommand(a.pageCommandRequest("todo.item.open", string(cmdexec.EncodeArgs(actionExample{
		Page: page.ID(), Source: todo.ID, Target: todo.Items[0].ID, Revision: fmt.Sprint(todo.Revision),
	}))))
	if done := wait(res); done.Error == nil || done.Error.Code != "source_changed" || a.current().current() != page {
		t.Fatal("opening stale code navigated", done)
	}
}

func TestCompositeTodoNativeDrafts(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	space := a.collaborationSpace(a.current())
	store := a.collaboration.store
	added := collabRun(t, a, p, "todo.create", collaboration.Request{Title: "Source"}).Data.(collaboration.Result)
	publish := func(editor, title, body string) collaboration.Result {
		t.Helper()
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editor})
		r, command, err := discussion.DraftRequest(store.Snapshot(), space, p.ID(), editor)
		if err != nil {
			t.Fatal(err)
		}
		r.Title, r.Body = title, body
		collabRun(t, a, p, "collaboration.draft", r)
		return collabRun(t, a, p, command, r).Data.(collaboration.Result)
	}
	composite := publish("todo:new-composite", "Native composite", "Overview")
	collabRun(t, a, p, "todo.update", collaboration.Request{Target: composite.ID, ExpectedRevision: composite.Revision,
		ItemChanges: []collaboration.TodoItemChange{{Action: "add", Item: collaboration.TodoItem{Kind: "todo", Target: added.ID}}}})
	item := store.Snapshot().Todos[composite.ID].Items[0]
	publish("item-note:"+composite.ID+":"+item.ID, "", "Private until publication")
	out := store.Snapshot()
	todo := out.Todos[composite.ID]
	if todo.Type != collaboration.TodoComposite || todo.Body != "Overview" ||
		todo.Items[0].Note != "Private until publication" || len(out.Drafts) != 0 {
		t.Fatal(todo, out.Drafts)
	}
}
