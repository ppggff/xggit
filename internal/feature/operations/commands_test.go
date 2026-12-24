package operations

import (
	"encoding/json"
	"testing"

	"xggit/internal/featuretest"
	"xggit/internal/operation"
	"xggit/internal/stdwidgets"
)

func TestFilterChangesWhatItNames(t *testing.T) {
	h := newHost()
	h.show(SavedHistory{ActionFilter: "old", ActionsList: stdwidgets.ListPosition{Row: 5}})
	e := h.commands().Run(t, filterCommand, `{"query":"new","scope":"repository","result":"abnormal"}`)
	s := h.engine.State
	if s.Query() != "new" || s.Scope() != "repository" || s.Result() != abnormal || s.position.Row != 5 || !s.Open() {
		t.Error("filtered", s)
	}
	featuretest.ExpectKinds(t, e, "operations.view.applied")
	h.commands().Run(t, filterCommand, `{"scope":"all"}`)
	expect(t, "query kept", h.engine.State.Query(), "new")
	expect(t, "scope", h.engine.State.Scope(), "all")
	e = h.commands().Run(t, filterCommand, `{"query":"new"}`)
	featuretest.ExpectKinds(t, e)
	h.commands().Refuses(t, filterCommand, `{}`, "请提供操作历史条件")
}

// A scroll between the preparation of a command and the command stays.
func TestFilterKeepsWhereTheUserHasScrolled(t *testing.T) {
	h := newHost()
	h.show(SavedHistory{})
	v, err := h.commands().Prepare(filterCommand, `{"query":"a"}`)
	if err != nil {
		t.Fatal(err)
	}
	h.engine.State = h.engine.State.withPosition(stdwidgets.ListPosition{Row: 9})
	if err := v.Apply(h, h.commands().Start(t, filterCommand, v)); err != nil {
		t.Fatal(err)
	}
	expect(t, "row", h.engine.State.position.Row, 9)
}

func TestSelectOpensARetainedRecord(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "succeeded")
	h.show(SavedHistory{})
	h.commands().Run(t, selectCommand, arguments(map[string]any{"target": id, "visible": true}))
	expect(t, "opened", h.engine.State.Expanded(), id)
	h.commands().Refuses(t, selectCommand, `{"target":"gone"}`, "操作记录已不再保留")
	h.commands().Run(t, selectCommand, arguments(map[string]any{"target": id, "visible": false}))
	expect(t, "closed", h.engine.State.Expanded(), "")
	h.commands().Run(t, selectCommand, arguments(map[string]any{"target": id}))
	expect(t, "opened by its name alone", h.engine.State.Expanded(), id)
	h.commands().Run(t, selectCommand, `{}`)
	expect(t, "closed without a name", h.engine.State.Expanded(), "")
}

// The record of the command itself may push the chosen one out.
func TestSelectChecksAgainThatTheRecordIsThere(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "succeeded")
	v, err := h.commands().Prepare(selectCommand, arguments(map[string]any{"target": id}))
	if err != nil {
		t.Fatal(err)
	}
	h.store.Clear()
	if err := v.Apply(h, h.commands().Start(t, selectCommand, v)); err == nil || err.Error() != "操作记录已不再保留" {
		t.Error(err)
	}
	expect(t, "opened", h.engine.State.Expanded(), "")
	// A condition does not depend on the record that is open.
	h.show(SavedHistory{})
	h.engine.State = h.engine.State.withExpanded("gone")
	h.commands().Run(t, filterCommand, `{"query":"a"}`)
	expect(t, "query", h.engine.State.Query(), "a")
}

func TestClearTakesAllRecordsAway(t *testing.T) {
	h := newHost()
	h.show(SavedHistory{})
	featuretest.ExpectKinds(t, h.commands().Run(t, clearCommand, `{}`))
	id := h.record("search", "main", "succeeded")
	h.record("search", "dev", "succeeded")
	h.show(SavedHistory{ActionFilter: "main", ActionExpanded: id})
	e := h.commands().Run(t, clearCommand, `{}`)
	featuretest.ExpectKinds(t, e, "operations.history.cleared")
	raw, err := json.Marshal(featuretest.Effects(e)[0])
	if err != nil {
		t.Fatal(err)
	}
	var effect struct {
		Before, After struct {
			Panel struct{ Count int } `json:"auxiliary"`
		}
	}
	if err := json.Unmarshal(raw, &effect); err != nil || effect.Before.Panel.Count != 2 || effect.After.Panel.Count != 0 {
		t.Error("the receipt does not say how many", string(raw), err)
	}
	if len(h.store.Snapshot()) != 0 || h.engine.State.Expanded() != "" || h.engine.State.Query() != "main" || len(h.engine.Names(9)) != 0 {
		t.Error("left", h.store.Snapshot(), h.engine.State, h.engine.Names(9))
	}
}

// Clearing an empty history still counts when it has something to put right.
func TestClearEndsAFailureAndAnOpenedRecord(t *testing.T) {
	h := newHost()
	h.store = unsaved(t)
	h.show(SavedHistory{})
	featuretest.ExpectKinds(t, h.commands().Run(t, clearCommand, `{}`), "operations.history.cleared")
	h = newHost()
	h.show(SavedHistory{})
	h.engine.State = h.engine.State.withExpanded("gone")
	featuretest.ExpectKinds(t, h.commands().Run(t, clearCommand, `{}`), "operations.history.cleared")
	expect(t, "opened", h.engine.State.Expanded(), "")
}

func TestDiagnosticsOpenTheLogsOfTheRecord(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "running")
	h.store.Task(id, "load-history", "older", 7)
	request := arguments(map[string]any{"target": id, "task": "older/7"})
	v, err := h.commands().Prepare(diagnosticsCommand, request)
	if err != nil {
		t.Fatal(err)
	}
	e := h.commands().Start(t, diagnosticsCommand, v)
	expect(t, "target", e.Result.Target.Path, "console")
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	expectList(t, "opened", h.opened, []string{id + " older/7"})
	v.(*diagnosing).TaskGuard(5)
	expect(t, "guard of the logs", h.guarded, 5)

	h.commands().Refuses(t, diagnosticsCommand, `{"target":"gone"}`, "操作记录已不再保留")
	h.commands().Refuses(t, diagnosticsCommand, arguments(map[string]any{"target": id, "task": "older/8"}), "任务不属于此操作记录")
	h.refuses = errRefused
	h.commands().Refuses(t, diagnosticsCommand, request, "refused")
	h.refuses, h.hidden = nil, true
	h.commands().Refuses(t, diagnosticsCommand, request, "此命令需要应用窗口")
}

// Each command belongs to the window and the records it was prepared for.
func TestCommandsOfTheHistoryRefuseAnotherWindow(t *testing.T) {
	changes := map[string]func(*fakeHost){
		"store":   func(h *fakeHost) { h.store = operation.New() },
		"session": func(h *fakeHost) { h.engine.State = h.engine.State.WithOpen(true, h.engine.State.session+1) },
		"closed":  func(h *fakeHost) { h.engine.State = h.engine.State.WithOpen(false, h.engine.State.session) },
		"filter":  func(h *fakeHost) { h.engine.State.query = "other" },
		"quit":    func(h *fakeHost) { h.Closes = true },
	}
	for id, args := range map[string]map[string]any{filterCommand: {"query": "a"}, selectCommand: {}, clearCommand: {}, diagnosticsCommand: {}} {
		for name, change := range changes {
			h := newHost()
			record := h.record("search", "main", "succeeded")
			h.show(SavedHistory{})
			if id == selectCommand || id == diagnosticsCommand {
				args["target"] = record
			}
			v, err := h.commands().Prepare(id, arguments(args))
			if err != nil {
				t.Fatal(id, err)
			}
			e := h.commands().Start(t, id, v)
			change(h)
			before := h.engine.State
			if err := v.Apply(h, e); err == nil || err.Error() != "原操作历史目标已变化" {
				t.Error(id, name, err)
			}
			featuretest.ExpectKinds(t, e)
			if h.engine.State != before || len(h.opened) != 0 {
				t.Error(id, name, "changed the window", h.engine.State, h.opened)
			}
		}
	}
}

func TestCommandsNameTheListTheyWereOfferedFor(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "succeeded")
	token := h.engine.Token(h)
	h.record("search", "dev", "succeeded")
	for command, args := range map[string]map[string]any{filterCommand: {"query": "a"}, selectCommand: {"target": id}, clearCommand: {}, diagnosticsCommand: {"target": id}} {
		args["projectionToken"] = token
		h.commands().Refuses(t, command, arguments(args), "操作历史已变化，请重新查询")
		args["projectionToken"] = h.engine.Token(h)
		if _, err := h.commands().Prepare(command, arguments(args)); err != nil {
			t.Error(command, err)
		}
	}
}

func TestReceiptsAreAnsweredWithoutTheWindow(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "succeeded")
	h.store.Capture(id, "run-1", "favorite.set", "dedicated")
	for _, c := range Feature().Commands {
		if c.Query() != (c.Definition().ID == receiptsCommand) {
			t.Error("query", c.Definition().ID)
		}
		if !c.Query() {
			continue
		}
		before := h.store.Revision()
		v, failure := c.Answer(h, []byte(arguments(map[string]any{"target": id})))
		got, ok := v.(Receipts)
		if failure != nil || !ok || got.OperationID != id || !got.Summary.Available || len(got.History.Executions) != 1 {
			t.Error(v, failure)
		}
		if _, failure = c.Answer(h, []byte(`{"target":"gone"}`)); failure == nil || failure.Code != "unknown_operation" {
			t.Error(failure)
		}
		if _, failure = c.Answer(h, []byte(`{"other":1}`)); failure == nil || failure.Code != "invalid_arguments" {
			t.Error(failure)
		}
		if h.store.Revision() != before || h.engine.State != (State{}) {
			t.Error("a query left something behind")
		}
	}
}
