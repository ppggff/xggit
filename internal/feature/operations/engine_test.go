package operations

import (
	"testing"

	"xggit/internal/operation"
	"xggit/internal/operationsview"
	"xggit/internal/stdwidgets"
)

func TestRestoreClosesARecordThatIsGone(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "succeeded")
	h.show(SavedHistory{ActionExpanded: id})
	expect(t, "kept", h.engine.State.Expanded(), id)
	h.show(SavedHistory{ActionExpanded: "gone"})
	expect(t, "gone", h.engine.State.Expanded(), "")
	expectList(t, "records", h.engine.Names(9), []string{id})
	// A closed window reads nothing.
	h = newHost()
	h.record("search", "main", "succeeded")
	h.engine.Restore(h, SavedHistory{})
	expectList(t, "records of a closed window", h.engine.Names(9), []string{})
}

func TestRecordsAreReadAgainForAnotherStore(t *testing.T) {
	h := newHost()
	first := h.record("search", "main", "succeeded")
	h.engine.Refresh(h)
	if _, ok := h.engine.Listed(first); !ok {
		t.Error("not listed")
	}
	next := operation.New()
	other := next.Begin("search", "dev", "", "", nil)
	next.Finish(other, "succeeded", nil, true)
	for next.Revision() < h.store.Revision() {
		next.Clear()
	}
	expect(t, "same revision", next.Revision(), h.store.Revision())
	h.store = next
	h.engine.Refresh(h)
	if _, ok := h.engine.Listed(first); ok {
		t.Error("records of the old store")
	}
	id := h.record("search", "new", "succeeded")
	if _, ok := h.engine.Listed(id); ok {
		t.Error("listed before it was read")
	}
	if r, ok := h.engine.Retained(h, id); !ok || r.Target != "new" {
		t.Error("a retained record is not found", r, ok)
	}
	if _, ok := h.engine.Retained(h, ""); ok {
		t.Error("found a record without a name")
	}
	h.engine.Refresh(h)
	if _, ok := h.engine.Listed(id); !ok {
		t.Error("a new record is not listed")
	}
	h.record("search", "last", "succeeded")
	h.engine.Refresh(h)
	expect(t, "limit", len(h.engine.Names(1)), 1)
}

func TestSummaryOfAClosedWindowReadsNoRecords(t *testing.T) {
	h := newHost()
	id := h.record("search", "main", "failed")
	v := h.engine.Summary(h)
	if v.Open || v.Retained != 1 || !v.Recording || v.CandidatesAvailable || v.Candidates == nil || len(v.Candidates) != 0 || len(h.engine.records) != 0 {
		t.Error("closed", v, h.engine.records)
	}
	h.show(SavedHistory{ActionExpanded: id})
	v = h.engine.Summary(h)
	if !v.Open || !v.CandidatesAvailable || v.Visible != 1 || v.Expanded != id || v.Candidates[0].ID != id || v.Candidates[0].Status != "failed" || v.Candidates[0].Repository != "/repo" {
		t.Error("open", v)
	}
	h.store.Clear()
	v = h.engine.Summary(h)
	expect(t, "expanded after another cleared it", v.Expanded, "")
	expect(t, "the choice itself", h.engine.Choices(v).Expanded, id)
	if c := h.engine.Choices(v); c.Token != "" || c.Candidates != nil || !c.Open {
		t.Error("what follows from the records is not a choice", c)
	}
}

func TestSummaryIsLimited(t *testing.T) {
	h := newHost()
	for i := range listedRecords + 2 {
		id := h.record("search", number(uint64(i)), "running")
		if i == listedRecords+1 {
			for task := range listedTasks + 3 {
				h.store.Task(id, "file", "run", uint64(task))
			}
		}
	}
	h.show(SavedHistory{})
	v := h.engine.Summary(h)
	expect(t, "visible", v.Visible, listedRecords+2)
	expect(t, "listed", len(v.Candidates), listedRecords)
	expect(t, "omitted", v.Omitted, 2)
	first := v.Candidates[0]
	expect(t, "latest first", first.Target, number(listedRecords+1))
	expect(t, "tasks", len(first.Tasks), listedTasks)
	expect(t, "task count", first.TaskCount, listedTasks+3)
	expect(t, "tasks omitted", first.Omitted, 3)
	if v.Candidates[1].Tasks == nil {
		t.Error("no tasks are not an empty list")
	}
}

func TestConditionsOnTheRecords(t *testing.T) {
	h := newHost()
	ids := map[string]string{}
	for _, status := range []string{"succeeded", "failed", "partial", "interrupted", "canceled", "running"} {
		ids[status] = h.record("search", "Target "+status, status)
	}
	elsewhere := h.store.Begin("search", "x", "other", "/other", nil)
	h.store.Finish(elsewhere, "succeeded", nil, true)
	h.repository = "/other"
	for _, tc := range []struct {
		name  string
		saved SavedHistory
		want  []string
	}{
		{"abnormal", SavedHistory{ActionResult: "仅异常"}, []string{ids["interrupted"], ids["partial"], ids["failed"]}},
		{"running", SavedHistory{ActionResult: "正在运行"}, []string{ids["running"]}},
		{"canceled", SavedHistory{ActionResult: "已取消"}, []string{ids["canceled"]}},
		{"here", SavedHistory{ActionRepoOnly: true}, []string{elsewhere}},
		{"text", SavedHistory{ActionFilter: " TARGET fail "}, []string{ids["failed"]}},
		{"status text", SavedHistory{ActionFilter: Status("partial", h.Text)}, []string{ids["partial"]}},
		{"none", SavedHistory{ActionFilter: "nothing like it"}, []string{}},
	} {
		h.show(tc.saved)
		expectList(t, tc.name, h.listed(), tc.want)
	}
	h.show(SavedHistory{})
	expect(t, "all", len(h.listed()), 7)
}

func TestTokenFollowsWhatTheWindowShows(t *testing.T) {
	h := newHost()
	h.show(SavedHistory{})
	seen := map[string]bool{h.engine.Token(h): true}
	fresh := func(what string) {
		t.Helper()
		token := h.engine.Token(h)
		if seen[token] {
			t.Error("the same token after", what)
		}
		seen[token] = true
	}
	h.record("search", "main", "succeeded")
	fresh("a record")
	h.commands().Run(t, filterCommand, `{"query":"a"}`)
	fresh("a condition")
	h.repository = "/one"
	if !seen[h.engine.Token(h)] {
		t.Error("the repository counts although all are listed")
	}
	h.commands().Run(t, filterCommand, `{"scope":"repository"}`)
	fresh("the scope")
	h.repository = "/two"
	fresh("another repository")
	h.store = operation.New()
	fresh("another store")
	h.show(SavedHistory{})
	fresh("another session")
}

// The position comes from the component only while it draws this window at the
// position the state asks for.
func TestSavedPositionIsTheOneOnScreen(t *testing.T) {
	asked, scrolled := stdwidgets.ListPosition{Row: 1}, stdwidgets.ListPosition{Row: 8}
	set := func() (*fakeHost, *component) {
		h := newHost()
		h.show(SavedHistory{ActionsList: asked})
		c := &component{reading: operationsview.Reading{Position: scrolled, Version: h.engine.State.version}, scene: h.engine.sceneName(h)}
		h.engine.Mount(c)
		h.engine.Drawn(h.engine.Panel(h, h.frame()))
		return h, c
	}
	h, _ := set()
	expect(t, "on screen", h.engine.Save(h).ActionsList, scrolled)
	expect(t, "state", h.engine.State.position, asked)
	for name, change := range map[string]func(*fakeHost, *component){
		"silent":        func(_ *fakeHost, c *component) { c.silent = true },
		"another scene": func(_ *fakeHost, c *component) { c.scene = "other" },
		"not drawn":     func(h *fakeHost, _ *component) { h.engine.scene = "" },
		"older":         func(_ *fakeHost, c *component) { c.reading.Version-- },
		"session":       func(h *fakeHost, _ *component) { h.engine.State.session++ },
		"no component":  func(h *fakeHost, _ *component) { h.engine.mounted = nil },
	} {
		h, c := set()
		change(h, c)
		expect(t, name, h.engine.Save(h).ActionsList, asked)
	}
}
