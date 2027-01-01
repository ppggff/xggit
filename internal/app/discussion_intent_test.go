package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
)

func TestDiscussionCommandIntentsAndRetry(t *testing.T) {
	a, p, _ := definitionFixture(t)
	catalog, e := repocatalog.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	useCatalog(a, catalog)
	a.syncCatalog(p.repo)
	a.loadCollaboration()
	store := a.collaboration.store
	if store == nil {
		t.Fatal("missing collab store")
	}
	t.Cleanup(func() { store.Close(); catalog.Close() })
	key := a.repositoryCommandKey(a.current())
	r := collaboration.Request{Repository: key, Page: p.ID(), Title: "only a title"}
	raw, _ := json.Marshal(r)
	run := func(r collaboration.Request) cmdexec.Result {
		raw, _ := json.Marshal(r)
		return a.ExecuteUICommand(commandRequest("todo.create", string(raw)))
	}
	sequenceID := saveSequence(t, a, fmt.Sprintf(`{"name":"safe creator","steps":[{"id":"create","command":"todo.create","arguments":%s}]}`, raw))
	if len(store.Snapshot().Todos) != 0 {
		t.Fatal("writing a definition executed it")
	}
	// A wire request claiming to be a UI control cannot request automatic identity.
	for _, source := range []string{"button", "console", "composite", "automation"} {
		request := commandRequest("todo.create", string(raw))
		request.Source = source
		if v := a.ExecuteUICommand(request); v.Error == nil || len(store.Snapshot().Todos) != 0 {
			t.Fatal(source, v.Status, v.Error)
		}
	}
	observed := commandRequest("todo.create", string(raw)).withReport(bindReport(a.UIState().Automation.ReportVersion))
	intent := observed.asUserIntent()
	if intent.capture == observed.capture || !intent.capture.userIntent || observed.capture.userIntent || intent.capturedReport() != observed.capturedReport() {
		t.Fatal("annotating a submission changed or discarded the captured observation")
	}
	q := fileSelectionQueue(a)
	openTestPanel(t, a, "commands.open", formExample{Target: "todo.create", Fields: []cmdexec.FormField{{Name: "title", Value: r.Title}}})
	for i := 0; i < 2; i++ {
		f := projectedCommandFrame(a, false)
		for _, field := range f.model.Values().Panel.Fields {
			if field.Name == "status" || field.Name == "limit" {
				t.Error("unconsumed form field", field.Name)
			}
		}
		if strings.Contains(string(f.execute.Arguments), "requestId") {
			t.Fatal("drawing a form generated an idempotency key")
		}
		a.executePanelRequest(f.execute)
		got := a.commandPanel.result
		if got.Status != "completed" || got.RequestID == "" {
			t.Fatal("form", got.Status, got.Error)
		}
		before := store.Snapshot()
		if len(before.Todos) != i+1 {
			t.Fatal("new user intent incorrectly deduplicated")
		}
		first := got.Data.(collaboration.Result)
		if before.Todos[first.ID].Status != "open" {
			t.Fatal("wrong initial status")
		}
		// The acknowledgement may have been lost. A caller can retry with
		// the original ID even after a new command or a different form.
		repeat := r
		repeat.RequestID = got.RequestID
		reply := run(repeat)
		if reply.Status != "completed" || reply.Data != first || store.Snapshot().Revision != before.Revision {
			t.Fatal("retry changed stored result", reply.Status, reply.Error)
		}
		repeat.Title += "other"
		if conflict := run(repeat); conflict.Error == nil || store.Snapshot().Revision != before.Revision {
			t.Fatal("key collision accepted")
		}
	}
	for i := 0; i < 2; i++ {
		result := drainSequence(t, a, q, a.ExecuteUICommand(commandRequest(sequenceID, "{}")))
		if result.Status != "completed" || len(store.Snapshot().Todos) != 3+i {
			t.Fatal("sequence leaf", result.Status, result.Error)
		}
		step := sequenceView(t, result).Steps[0]
		repeat := r
		repeat.RequestID = step.RequestID
		if retry := run(repeat); retry.Status != "completed" || len(store.Snapshot().Todos) != 3+i {
			t.Fatal("sequence retry", retry.Status, retry.Error)
		}
	}
	explicit := r
	explicit.RequestID = "original-client-key"
	button := a.submitCollaboration("todo.create", explicit)
	if got := run(explicit); got.Error != nil || got.Data != button.Data || len(store.Snapshot().Todos) != 5 {
		t.Fatal("explicit key changed", button.Error, got.Error)
	}
	explicit.RequestID = "unused"
	explicit.Status = "done"
	if got := run(explicit); got.Error == nil || len(store.Snapshot().Todos) != 5 {
		t.Fatal("unconsumed status accepted")
	}
}

// Drive both directions through the public command path. Neither a stale
// request nor a replay can advance a revision, drop a draft or add an edit.
func TestDiscussionReversibleActionsRespectRevisionAndRetry(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	store := a.collaboration.store
	newItem := func(id string, r collaboration.Request) string {
		t.Helper()
		return wait(collabRun(t, a, p, id, r)).Data.(collaboration.Result).ID
	}
	todo := newItem("todo.create", collaboration.Request{Title: "verify"})
	thread := newItem("thread.create", collaboration.Request{Kind: "repo", Body: "original"})
	comment := store.Snapshot().Threads[thread].Root
	draft := p.ID() + "/todo:new"
	newItem("collaboration.draft", collaboration.Request{DraftID: draft, Title: "saved"})
	for _, pair := range []struct {
		apply, revert, target string
		value                 func(collaboration.State) (uint64, bool)
	}{
		{"todo.archive", "todo.restore", todo, func(s collaboration.State) (uint64, bool) { v := s.Todos[todo]; return v.Revision, v.Archived }},
		{"thread.resolve", "thread.reopen", thread, func(s collaboration.State) (uint64, bool) { v := s.Threads[thread]; return v.Revision, v.Resolved }},
		{"comment.retract", "comment.restore", comment, func(s collaboration.State) (uint64, bool) { v := s.Comments[comment]; return v.Revision, v.Retracted }},
	} {
		for i, id := range []string{pair.apply, pair.revert} {
			baseline := store.Snapshot()
			rev, was := pair.value(baseline)
			if rev == 0 || was != (i == 1) {
				t.Fatal(id, rev, was)
			}
			run := func(expected uint64, key string) cmdexec.Result {
				r := collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Target: pair.target, ExpectedRevision: expected, RequestID: key}
				payload, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				return wait(a.ExecuteUICommand(commandRequest(id, string(payload))))
			}
			// The first transition has no earlier nonzero revision.
			stale := rev - 1
			if stale == 0 {
				stale = rev + 1
			}
			if bad := run(stale, id); bad.Error == nil || !reflect.DeepEqual(baseline, store.Snapshot()) {
				t.Fatal(id, "invalid revision admitted", bad.Status)
			}
			got := run(rev, id)
			saved := store.Snapshot()
			next, now := pair.value(saved)
			if got.Status != "completed" || next != rev+1 || now == was || saved.Revision != baseline.Revision+1 || saved.Drafts[draft].Title != "saved" {
				t.Fatal(id, got.Error, next, now)
			}
			if retry := run(rev, id); retry.Error != nil || retry.Data != got.Data || !reflect.DeepEqual(saved, store.Snapshot()) {
				t.Fatal(id, "retry committed twice", retry.Error)
			}
			if bad := run(rev, id+"-stale"); bad.Error == nil || !reflect.DeepEqual(saved, store.Snapshot()) {
				t.Fatal(id, "stale retry accepted")
			}
		}
	}
	v := store.Snapshot().Comments[comment]
	if len(v.History) != 2 || v.Body != "original" {
		t.Fatal("unexpected edit history", v)
	}
}
