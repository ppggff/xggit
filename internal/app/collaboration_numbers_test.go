package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationNumbersUseSamePublishedObjectsInTodoAndDiff(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	repository := a.repositoryCommandKey(s)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	panel := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: panel})
	store := a.collaboration.store
	space := a.collaborationSpace(s)
	draft, command, err := discussion.DraftRequest(store.Snapshot(), space, p.ID(), panel)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "Problem on this Git line"
	collabRun(t, a, p, "collaboration.draft", draft)
	collabRun(t, a, p, command, draft)
	state := store.NumberedSnapshot()
	var thread collaboration.Thread
	for _, item := range state.Threads {
		thread = item
	}
	root := state.Comments[thread.Root]
	collabRun(t, a, p, "comment.reply", collaboration.Request{Target: thread.ID, Parent: root.ID, Body: "Reply to the original line", ExpectedRevision: thread.Revision})
	publicThread := fmt.Sprintf("#%d", thread.PublicNumber)
	publicRoot := fmt.Sprintf("#%d", root.PublicNumber)
	args, err := json.Marshal(collaboration.Request{Repository: repository, Target: thread.ID})
	if err != nil {
		t.Fatal(err)
	}
	replyResult := a.ExecuteUICommand(commandRequest("thread.get", string(args)))
	query, queryErr := replyResult.Data, replyResult.Error
	if queryErr != nil {
		t.Fatal(queryErr)
	}
	var reply collaboration.Comment
	for _, c := range query.(map[string]any)["comments"].([]collaboration.Comment) {
		if c.Parent == root.ID {
			reply = c
		}
	}
	if root.PublicNumber == 0 || reply.PublicNumber == 0 || root.PublicNumber == reply.PublicNumber || thread.PublicNumber == 0 || thread.PublicNumber == root.PublicNumber || thread.PublicNumber == reply.PublicNumber {
		t.Fatal("thread, root and reply must have different numbers", thread.PublicNumber, root.PublicNumber, reply.PublicNumber)
	}

	tt := ui.NewTester(a.view, 860, 720)
	tt.Frame()
	checkCopy := func(label, want string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.Clipboard() != want {
			t.Fatal("unexpected clipboard", label, tt.Clipboard(), want)
		}
	}
	checkCopy("复制话题编号 "+publicThread, publicThread)
	checkCopy("复制评论编号 "+publicRoot, publicRoot)
	publicReply := fmt.Sprintf("#%d", reply.PublicNumber)
	checkCopy("复制评论编号 "+publicReply, publicReply)

	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p = s.current()
	todo := collabRun(t, a, p, "todo.create", collaboration.Request{Title: "Private task title"}).Data.(collaboration.Result).ID
	openTestPanel(t, a, "commands.open", formExample{Target: "clipboard.copy"})
	for _, tc := range []struct{ kind, id, want string }{
		{"todo-number", todo, fmt.Sprintf("#%d", store.PublicNumber(space, "todo", todo))},
		{"thread-number", thread.ID, publicThread},
		{"comment-number", reply.ID, publicReply},
	} {
		auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: []cmdexec.FormField{{Name: "kind", Value: tc.kind}}})
		if a.commandPanel.Value("target") != "" || tc.want == "#0" {
			t.Fatal("inherited an incompatible object", tc.kind)
		}
		settleKeyboard(tt)
		if err := tt.Click("选择"); err != nil {
			t.Fatal(tc.kind, err)
		}
		if err := tt.ChooseMenuItem(tc.want); err != nil {
			t.Fatal(tc.kind, err)
		}
		settleKeyboard(tt)
		if a.commandPanel.Value("target") != tc.id {
			t.Fatal("public label did not select the object ID", tc.kind)
		}
		frame := projectedCommandFrame(a, false)
		var args map[string]string
		if json.Unmarshal(frame.execute.Arguments, &args) != nil || args["target"] != tc.id || args["kind"] != tc.kind {
			t.Fatal("target omitted on submit", tc.kind)
		}
		checkCopy("执行命令", tc.want)
		if a.commandPanel.result.Status != "completed" {
			t.Fatal(a.commandPanel.result.Error)
		}
	}
	saved, n := a.snapshotCommandPanel(), a.commands.Len()
	a.restoreCommandPanel(saved)
	if a.commandPanel.Value("target") != reply.ID || a.commands.Len() != n || tt.Clipboard() != publicReply {
		t.Fatal("draft restoration lost or replayed the copy")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "filter", Title: publicThread})
	m := a.collaborationModel(s, p, false, nil)
	if len(m.Entries) != 1 || m.Entries[0].PublicNumber != thread.PublicNumber {
		t.Fatal("exact search returned the wrong row", m.Entries)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "select", Target: "thread:" + thread.ID})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + root.ID})
	draft, _, err = discussion.DraftRequest(store.Snapshot(), space, p.ID(), "reply-to:"+root.ID)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "unsubmitted reply"
	collabRun(t, a, p, "collaboration.draft", draft)
	tt.Frame()
	checkCopy("复制话题编号 "+publicThread, publicThread)
	if got := store.Snapshot().Drafts[draft.DraftID].Body; got != draft.Body || p.notes.Editing() != "reply-to:"+root.ID {
		t.Fatal("copy lost the draft or detached the composer", got, p.notes.Editing())
	}
}
