package app

import (
	"encoding/json"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

// Exercise every registered query with a live target. A query inside a
// sequence has its own tracked identity. These standalone reads must not.
func TestCommandQueryRegisteredObservations(t *testing.T) {
	seen := make(map[string]bool)
	query := func(a *App, id string, args any) any {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		token, roots, revision := a.UIState().Token, len(a.commands.order), a.actions.Revision()
		r := a.ExecuteUICommand(commandRequest(id, string(raw)))
		if r.Status != "completed" || r.Error != nil || r.Data == nil {
			t.Fatalf("%s: %s %v", id, r.Status, r.Error)
		}
		if _, tracked := a.UICommandResult(r.RequestID); tracked || len(a.commands.order) != roots ||
			r.BeforeToken != token || r.AfterToken != token || a.UIState().Token != token ||
			len(r.Tasks) != 0 || len(r.Receipts) != 0 || a.actions.Revision() != revision {
			t.Fatalf("%s changed state, started work or recorded a standalone execution", id)
		}
		seen[id] = true
		return r.Data
	}
	defs, _, _ := definitionFixture(t)
	sequence := saveSequence(t, defs, `{"name":"Observe","steps":[{"command":"ui.state"}]}`)
	q := defs.ExecuteUICommand(commandRequest(sequence, "{}"))
	if q.Status != "completed" || sequenceView(t, q).HasEffects {
		t.Fatal("could not prepare a completed query sequence", q.Error)
	}
	query(defs, "commands.definition.validate", cmdexec.Args{Target: sequence})
	query(defs, "commands.sequence.result", cmdexec.Args{Target: q.RequestID})

	f := newQueryFixture(t)
	a, p := f.app, f.page
	todo := collabRun(t, a, p, "todo.create", collaboration.Request{Title: "Review", Body: "Review two files"})
	thread := collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.commit.OID, Body: "Check this commit"})
	query(a, "ui.state", cmdexec.Args{})
	query(a, "ui.commands", cmdexec.Args{})
	query(a, "ui.result", cmdexec.Args{RequestID: todo.RequestID})
	query(a, "operations.receipts", cmdexec.Args{Target: todo.ActionID})
	query(a, "automation.status", cmdexec.Args{})
	query(a, "automation.context", cmdexec.Args{Run: f.req.Run, Repository: p.repo.Identity(), Page: p.id, Mode: "summary"})

	// The CLI uses addresses and public numbers. The command queries use
	// internal IDs. Check the shared published objects, not private fields
	// or ordering across two deliberately different pagination contracts.
	before, roots := queryCheckpoint(p), len(a.commands.order)
	revision, _, _, _ := a.collaboration.store.Summary()
	for _, record := range []cmdexec.Result{todo, thread} {
		kind, id := "todo", record.Data.(collaboration.Result).ID
		if record.CommandID == "thread.create" {
			kind = "thread"
		}
		req := collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.id}
		rows := query(a, kind+".list", req).(map[string]any)["items"].([]any)
		req.Target = id
		detail := query(a, kind+".get", req).(map[string]any)
		list := f.object(t, automation.ObjectRequest{Action: "read", URI: "xggit://collab/" + kind + "s"})
		items := list["items"].([]any)
		if len(rows) != 1 || len(items) != 1 || list["revision"] != float64(revision) {
			t.Fatalf("%s: expected a single published object at revision %d", kind, revision)
		}
		row := items[0].(map[string]any)
		show := f.object(t, automation.ObjectRequest{Action: "read", URI: row["address"].(string)})
		item := show["item"].(map[string]any)
		var number uint64
		if kind == "todo" {
			entry := detail["todo"].(collaboration.Todo)
			number = entry.PublicNumber
			if entry.ID != id || rows[0].(collaboration.Todo).PublicNumber != number || item["body"] != entry.Body || item["status"] != entry.Status {
				t.Fatal("Todo identity, body or status differs")
			}
		} else {
			entry := detail["thread"].(collaboration.Thread)
			number = entry.PublicNumber
			comments, published := detail["comments"].([]collaboration.Comment), show["comments"].([]any)
			if entry.ID != id || rows[0].(collaboration.Thread).PublicNumber != number || len(comments) != 1 || len(published) != 1 ||
				comments[0].ID != entry.Root || published[0].(map[string]any)["body"] != comments[0].Body {
				t.Fatal("thread identity or root comment differs")
			}
		}
		if number == 0 || row["number"] != float64(number) || item["number"] != row["number"] || item["kind"] != kind || item["address"] != row["address"] {
			t.Fatalf("%s: list and detail did not resolve the same public number and address", kind)
		}
	}
	if now, _, _, _ := a.collaboration.store.Summary(); now != revision || len(a.commands.order) != roots || queryCheckpoint(p) != before {
		t.Fatal("reading published discussions changed the store, command history or active page")
	}
	for _, d := range commandDefinitions() {
		if d.handler.query() != seen[d.ID] {
			t.Errorf("review standalone query coverage for %s", d.ID)
		}
	}
}
