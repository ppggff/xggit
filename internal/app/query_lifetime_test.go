package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

// Use one live repository for the whole registry. Standalone reads must not
// need an execution. A sequence keeps each child query under its own ID.
func TestRegisteredQueriesRemainReadOnlyAcrossExecutionAndRetention(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	installDefinitionStore(t, a)
	create := func(id string, args collaboration.Request) cmdexec.Result {
		v := wait(collabRun(t, a, p, id, args))
		if v.Status != "completed" {
			t.Fatal(id, v.Status, v.Error)
		}
		return v
	}
	todo := create("todo.create", collaboration.Request{Title: "item"})
	thread := create("thread.create", collaboration.Request{Kind: "commit", OID: p.CommitID(), Body: "comment"})
	seed := saveSequence(t, a, `{"name":"saved query","steps":[{"command":"ui.state"}]}`)
	terminal := a.ExecuteUICommand(commandRequest(seed, `{}`))
	if terminal.Status != "completed" || todo.ActionID == "" {
		t.Fatal("query preconditions", terminal.Status, terminal.Error, todo.ActionID)
	}
	repo := a.repositoryCommandKey(a.current())
	type values = map[string]string
	type sample struct{ input, missing values }
	samples := map[string]sample{
		"ui.state": {}, "ui.commands": {}, "automation.status": {},
		"ui.result":                    {values{"requestId": todo.RequestID}, values{"requestId": "expired"}},
		"automation.context":           {values{"run": a.commandRun(), "repository": p.repo.Identity(), "page": p.ID(), "mode": "summary"}, values{"run": "prior", "repository": p.repo.Identity(), "page": p.ID(), "mode": "summary"}},
		"operations.receipts":          {values{"target": todo.ActionID}, values{"target": "expired"}},
		"commands.sequence.result":     {values{"target": terminal.RequestID}, values{"target": "expired"}},
		"commands.definition.validate": {values{"target": seed}, values{"target": "user.missing"}},
	}
	for _, obj := range []struct{ kind, id string }{{"todo", todo.Data.(collaboration.Result).ID}, {"thread", thread.Data.(collaboration.Result).ID}} {
		samples[obj.kind+".get"] = sample{values{"repository": repo, "target": obj.id}, values{"repository": repo, "target": "missing"}}
		samples[obj.kind+".list"] = sample{values{"repository": repo}, values{"repository": "missing"}}
	}
	read := func(id string, args values, ok bool) cmdexec.Result {
		t.Helper()
		if args == nil {
			args = values{}
		}
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		req := commandRequest(id, string(raw))
		v := a.ExecuteUICommand(req)
		if (v.Status == "completed") != ok || (v.Error == nil) != ok || (ok && v.Data == nil) || v.ActionID != "" || len(v.Tasks) != 0 || len(v.Receipts) != 0 || v.BeforeToken != v.AfterToken || a.commands.Execution(v.RequestID) != nil {
			t.Fatalf("%s success=%t status=%s error=%v effects=%d tasks=%d", id, ok, v.Status, v.Error, len(v.Receipts), len(v.Tasks))
		}
		return v
	}
	before, admitted := a.UIState(), a.commands.Admission()
	focus, seq := a.navigationFocus(), p.primaryJob.Seq
	var steps []map[string]any
	for _, d := range commandDefinitions() {
		if !commandBinding(d.handler).Query {
			continue
		}
		q, ok := samples[d.ID]
		if !ok {
			t.Fatalf("no query exercise for %s", d.ID)
		}
		first := read(d.ID, q.input, true)
		second := read(d.ID, q.input, true)
		if first.RequestID == "" || first.RequestID == second.RequestID || !reflect.DeepEqual(first.Data, second.Data) {
			t.Fatalf("unstable repeated query %s", d.ID)
		}
		if q.missing == nil {
			q.missing = values{"target": "unexpected"}
		}
		read(d.ID, q.missing, false)
		step := map[string]any{"command": d.ID}
		if q.input != nil {
			step["arguments"] = q.input
		}
		steps = append(steps, step)
	}
	if len(steps) != len(samples) || !reflect.DeepEqual(before, a.UIState()) || admitted != a.commands.Admission() {
		t.Fatal("standalone query changed registrations, history or UI", len(steps), len(samples))
	}
	data, err := json.Marshal(map[string]any{"name": "all read-only commands", "steps": steps})
	if err != nil {
		t.Fatal(err)
	}
	id := saveSequence(t, a, string(data))
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"outer query","steps":[{"command":%q}]}`, id))
	// Building the definitions can leave the command library open. Starting
	// the root may dismiss that window, independently of every child read.
	var companions []string
	if a.commandLibrary.Open() {
		companions = append(companions, "command-library")
	}
	if a.navigator.Open() {
		companions = append(companions, "navigator")
	}
	r := a.ExecuteUICommand(commandRequest(root, `{}`))
	if len(r.Receipts) != len(companions) {
		t.Fatalf("unexpected root receipts %d, expected %v", len(r.Receipts), companions)
	}
	for i, receipt := range r.Receipts {
		if receipt.ExecutionID != r.RequestID || receipt.Source != companions[i] || len(receipt.Effects) != 1 || receipt.Effects[0].Kind != "panel.closed" {
			t.Fatal("a query produced a business publication", receipt.Source)
		}
	}
	run := sequenceView(t, r)
	if r.Status != "completed" || run.HasEffects || len(run.Steps) != len(steps)+1 || focus != a.navigationFocus() || a.current().current() != p || seq != p.primaryJob.Seq {
		t.Fatalf("query sequence status %s, %v, steps %d, effects %t, focus changed %t, page changed %t, read generation changed %t, receipt count %d", r.Status, r.Error, len(run.Steps), run.HasEffects, focus != a.navigationFocus(), a.current().current() != p, seq != p.primaryJob.Seq, len(r.Receipts))
	}
	seen := map[string]string{}
	for _, step := range run.Steps {
		if step.CommandID == id {
			continue
		}
		v, ok := a.UICommandResult(step.RequestID)
		if !ok || v.Status != "completed" || v.CommandID != step.CommandID || step.RequestID == "" || v.ParentRequestID != step.ParentID || v.RootRequestID != r.RequestID || len(v.Tasks) != 0 || len(v.Receipts) != 0 || seen[step.CommandID] != "" {
			t.Fatal("wrong query parent or task", step.CommandID, v.Status, v.Error)
		}
		seen[step.CommandID] = step.RequestID
	}
	if len(seen) != len(samples) {
		t.Fatal("missing child result")
	}
	saved := read("commands.sequence.result", values{"target": r.RequestID}, true)
	if !reflect.DeepEqual(saved.Data, run) {
		t.Fatal("execution and retained query history disagree")
	}
	// Age out completed execution handles without creating any application work.
	for range 100 {
		e := testUICommandExecution(t, "activity.panel")
		e.Kernel.FinishBody(nil)
		a.rememberCommandExecution(e)
	}
	for cmd, request := range seen {
		if _, found := a.UICommandResult(request); found {
			t.Fatal("old result still available", cmd)
		}
		if v := read("ui.result", values{"requestId": request}, false); v.Error.Code != "unknown_request" {
			t.Fatal(cmd, v.Error)
		}
	}
	v := read("commands.sequence.result", values{"target": r.RequestID}, true)
	if !reflect.DeepEqual(v.Data, saved.Data) {
		t.Fatal("aging command results changed completed sequence")
	}
}
