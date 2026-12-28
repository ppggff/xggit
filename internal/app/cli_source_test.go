package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

func TestCLISourceReadsOldSideOffPageAndRechecksAccess(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	space := a.collaborationSpace(a.current())
	_, excluded := registerManagementRepo(t, a, p)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "old", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	panel := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: panel})
	store := a.collaboration.store
	draft, cmd, err := discussion.DraftRequest(store.Snapshot(), space, p.ID(), panel)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "question about the removed line"
	collabRun(t, a, p, "collaboration.draft", draft)
	root := collabRun(t, a, p, cmd, draft).Data.(collaboration.Result)
	thread := fmt.Sprint(store.PublicNumber(space, "thread", root.ID))
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	foreground := a.current().current()
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "create", Title: "Source reader"})
	clientID, key := a.collaboration.local.Client(), a.collaboration.local.Secret()
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: clientID, Status: "selected", Body: space, Source: "collaborate", ExpectedRevision: 1})
	const author = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := store.RegisterCLIAuthor(key, collaboration.Hash(author), "QA Source"); err != nil {
		t.Fatal(err)
	}
	instance, _ := a.cliInstance()
	a.prefs.AutomationEnabled, a.prefs.AutomationContentRead = true, true
	a.uiPost = func(fn func()) { fn() }
	call := func(method string, args any, failure string) json.RawMessage {
		t.Helper()
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		reply := a.queryAutomation(context.Background(), automation.Request{Method: method, Protocol: automation.CLIProtocol,
			Instance: instance, Run: a.commandRun(), Grant: key, Author: author, Arguments: data})
		if reply.Error != nil && reply.Error.Code != failure || reply.Error == nil && failure != "" {
			t.Fatalf("%s: %+v, expected %q", method, reply.Error, failure)
		}
		if a.current().current() != foreground {
			t.Fatal("background read changed the foreground")
		}
		return reply.Data
	}
	type view struct {
		SourceRead, Source sourceread.Result
		Comments           []cli.TodoComment
		Ref                string
	}
	decode := func(data json.RawMessage) view {
		t.Helper()
		var r view
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	around := 1
	wanted := automation.TodoRequest{Target: thread, Around: &around}
	first := decode(call("cli.todo.show", wanted, ""))
	if len(first.Comments) != 1 || first.Comments[0].Body != draft.Body ||
		first.SourceRead.Status != "current" || first.SourceRead.Side != "old" || first.SourceRead.Version != anchor.Old ||
		len(first.SourceRead.Lines) == 0 || first.SourceRead.SourceRef == "" {
		t.Fatalf("incorrect old-side source: %+v", first)
	}
	call("cli.git.read", automation.GitRequest{Repository: excluded, Commit: p.repo.Head}, "permission_denied")
	a.prefs.AutomationContentRead = false
	denied := decode(call("cli.todo.show", wanted, ""))
	if denied.SourceRead.Status != "permission_denied" || len(denied.Comments) != 1 || len(denied.SourceRead.Lines) != 0 {
		t.Fatalf("source denial suppressed discussion: %+v", denied)
	}
	a.prefs.AutomationContentRead = true
	written := automation.TodoRequest{AtRef: first.SourceRead.SourceRef, Body: "a new fixed source discussion", RequestKey: "stage4-fixed"}
	newThread := decode(call("cli.todo.create", written, ""))
	a.automation.references = cli.ReferenceBook{} // runtime gone, durable receipts remain
	if replay := decode(call("cli.todo.create", written, "")); replay.Ref != newThread.Ref || replay.Ref == "" {
		t.Fatalf("retry did not recover the first publication: %+v", replay)
	}
	changed := written
	changed.Body += " changed"
	call("cli.todo.create", changed, "request_key_conflict")
	changed = written
	changed.AtRef += "-modified"
	call("cli.todo.create", changed, "request_key_conflict")

	dispatches := 0
	a.uiPost = func(fn func()) {
		dispatches++
		if dispatches == 2 {
			next := store.Snapshot()
			grant := next.Grants[clientID]
			grant.Disabled = true
			next.Grants[clientID] = grant
			if err := store.Commit(next.Revision, next); err != nil {
				t.Fatal(err)
			}
		}
		fn()
	}
	call("cli.todo.show", wanted, "permission_denied")
	if dispatches != 2 {
		t.Fatal("did not revoke between binding admission and disclosure")
	}
}

func TestCLIFixedFileLineOpensSourceThroughCommentLocate(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	space := a.collaborationSpace(a.current())
	anchor := collaboration.Anchor{Kind: "line", Old: p.repo.Head, New: p.repo.Head, OID: p.repo.Head,
		Path: "other.txt", Side: "new", Line: 1, EndLine: 1, Context: collaboration.Hash("source\n")}
	store := a.collaboration.store
	before := store.Snapshot().Revision
	next, result, _, err := store.Prepare(before, "thread.create",
		collaboration.Request{Repository: space, Kind: "line", Anchor: anchor, RequestID: "fixed-file-location", Body: "A fixed file line"},
		collaboration.Actor{ID: "local", Kind: "user"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Commit(before, next); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	got := a.current().current()
	if got == p || got.Mode() != 1 || got.CurrentPath() != anchor.Path || got.SourceRevision() != anchor.OID || !got.hasSource() {
		t.Fatalf("native location did not load source: mode=%d path=%q revision=%q", got.Mode(), got.CurrentPath(), got.SourceRevision())
	}
}

func TestCLITodoSourceRefPagesThroughCommit(t *testing.T) {
	a, p, _, req, _ := cliUIFixture(t)
	a.uiPost = func(fn func()) { fn() }
	for i := 1; i <= 9; i++ {
		if err := os.WriteFile(filepath.Join(p.repo.Path, fmt.Sprintf("page-%d", i)), []byte("line\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	creationGit(t, p.repo.Path, "add", "--", "page-*")
	creationGit(t, p.repo.Path, "-c", "user.name=QA", "-c", "user.email=qa@example.test", "commit", "-qm", "nine files")
	oid, err := p.repo.Resolve(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, args any, wantError string) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		req.Method, req.Arguments = method, raw
		got := a.queryAutomation(context.Background(), req)
		if got.Error != nil {
			if got.Error.Code != wantError {
				t.Fatal(got.Error)
			}
		} else if wantError != "" {
			t.Fatalf("expected %s", wantError)
		}
		return got.Data
	}
	var initial, next struct{ Source sourceread.Result }
	var todo struct{ Ref string }
	var show struct{ SourceRead sourceread.Result }
	if err := json.Unmarshal(call("cli.git.read", automation.GitRequest{Repository: a.collaborationSpace(a.current()), Commit: oid}, ""), &initial); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call("cli.todo.create", automation.TodoRequest{AtRef: initial.Source.SourceRef, Body: "review all files", RequestKey: "nine-files"}, ""), &todo); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call("cli.todo.show", automation.TodoRequest{Target: todo.Ref, Source: true}, ""), &show); err != nil {
		t.Fatal(err)
	}
	first := show.SourceRead
	if len(first.Files) != 8 || first.SourceRef == "" || first.NextCursor == "" {
		t.Fatalf("unexpected first page: %+v", first)
	}
	if err := json.Unmarshal(call("cli.git.read", automation.GitRequest{AtRef: first.SourceRef, Cursor: first.NextCursor}, ""), &next); err != nil {
		t.Fatal(err)
	}
	if len(next.Source.Files) != 1 || next.Source.Files[0].Path != "page-9" || next.Source.NextCursor != "" {
		t.Fatalf("unexpected second page: %+v", next.Source)
	}
	call("cli.git.read", automation.GitRequest{AtRef: first.Files[0].Ref, Cursor: first.NextCursor}, "invalid_arguments")
	call("cli.git.read", automation.GitRequest{AtRef: first.SourceRef, Cursor: "stale:8"}, "cursor_expired")
}
