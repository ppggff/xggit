package palette

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commanddefs"
	"xggit/internal/feature"
	"xggit/internal/stdreader"
)

func TestDefinitionSaveAndStaleVersionAreAtomic(t *testing.T) {
	h := sample()
	store, err := commanddefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rows, key := store.Snapshot()
	h.w.Book = h.w.Book.Load(rows, key, h.w.Registry)
	prior := h.w
	h.edit(t, opNew, Edit{Kind: "preset"})
	before, after, kind, ok := h.proposed.Effect()
	if !ok || kind != "definition.draft.opened" || feature.PanelFact.In(before).Visible || !feature.PanelFact.In(after).Visible || feature.PanelFact.In(after).Session != 1 || h.w.Book.DraftCount() != 0 {
		t.Fatal(before, after, kind)
	}
	h.install(t, "")
	id := h.w.Book.Editing()
	initial := h.w.Book.Draft(id)
	if initial == nil || id == "" || initial.ID != id || h.w.Book.Revision() != 1 || !h.w.Library.Open() || h.w.Library.Session() != 1 || h.w.Library.Selected() != id || h.w.Library.Source() != "user" || h.w.Library.Kind() != "all" || prior.Book.HasDraft(id) || prior.Library.Open() {
		t.Fatal(id, h.w.Book)
	}
	token := h.w.DraftToken(initial)
	noEdit := h.w.Book.WithReading(id, stdreader.ReadingState{Y: 8})
	if !noEdit.SameDraft(id, initial) || h.w.DraftToken(noEdit.Draft(id)) != token || initial.Reading != nil {
		t.Fatal("native scroll changed identity or draft token")
	}
	h.edit(t, opDraft, Edit{Target: id, ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "name", Value: "Stable"}}})
	snapshot := h.w
	h.install(t, "")
	edited := h.w.Book.Draft(id)
	if h.w.Book.SameDraft(id, initial) || !snapshot.Book.SameDraft(id, initial) || h.w.DraftToken(edited) == token || edited.Name != "Stable" || snapshot.Book.Draft(id).Name == "Stable" || !h.w.Book.Dirty(edited) {
		t.Fatal(edited)
	}
	if _, e := definition(h, opSave, Edit{Target: id, ProjectionToken: token}); e == nil || h.proposed != nil {
		t.Fatal("stale save")
	}
	h.edit(t, opSave, Edit{Target: id, ProjectionToken: h.w.DraftToken(edited)})
	v := h.proposed
	before, after, kind, ok = v.Effect()
	if !v.Writes() || !ok || kind != "definition.saved" || feature.PanelFact.In(before).Count != 0 || feature.PanelFact.In(after).Count != 1 || feature.PanelFact.In(after).CommandID != id || feature.PanelFact.In(before).CommandID != id {
		t.Fatal(before, after)
	}
	if _, err := v.Persist(nil); err == nil || h.w.Book.HasEntry(id) || h.w.Book.Draft(id).BaseRevision != 0 {
		t.Fatal("failed write changed the draft")
	}
	stored, err := v.Persist(store)
	if err != nil || stored == key || h.w.Book.HasEntry(id) {
		t.Fatal(err, stored)
	}
	if _, err := v.Persist(store); err == nil {
		t.Fatal("old storage version accepted")
	}
	h.install(t, stored)
	d := h.w.Book.Draft(id)
	saved := h.w.Book.Ready(id)
	if saved == nil || saved.Name != "Stable" || saved.Revision != 1 || d.BaseRevision != 1 || h.w.Book.Dirty(d) || h.w.Book.Key() != stored || h.w.Book.EntryCount() != 1 || !h.w.Knows(id) {
		t.Fatal(saved, d)
	}
	saved.Steps[0].Arguments[0] = '!'
	h.w.Book.Entries()[0].Record.Name = "poison"
	h.w.Book.Entry(id).Raw[0] = '!'
	h.w.Book.Drafts()[id].Steps[0].Command = "other"
	state := h.w.Definitions()
	state.Selected.Name = "poison"
	state.Draft.Steps[0].ID = "invalid"
	if got := h.w.Book.Ready(id); got.Name != "Stable" || string(got.Steps[0].Arguments) != "{}" || h.w.Book.Entry(id).Raw[0] != '{' || h.w.Book.Draft(id).Steps[0].Command != "ui.state" || h.w.Book.Draft(id).Steps[0].ID == "invalid" {
		t.Fatal("aliased definition")
	}
	h.edit(t, opSave, Edit{Target: id})
	if h.proposed.changed || h.proposed.Writes() {
		t.Fatal("unchanged save")
	}
	h.install(t, "")
	if h.w.Book.Key() != stored {
		t.Fatal("lost key")
	}
	h.edit(t, opDiscard, Edit{Target: id})
	_, removed, _, _ := h.proposed.Native()
	if removed != id {
		t.Fatal(removed)
	}
	h.install(t, "")
	if h.w.Book.HasDraft(id) || h.w.Book.Editing() != "" || h.w.Library.Selected() != id || !h.w.Book.HasEntry(id) {
		t.Fatal("discard crossed the storage boundary")
	}
	h.edit(t, opArchive, Edit{Target: id, Revision: "1", Mode: "archive"})
	key, err = h.proposed.Persist(store)
	if err != nil {
		t.Fatal(err)
	}
	h.install(t, key)
	if h.w.Book.Ready(id) != nil || !h.w.Book.Entry(id).Record.Archived || h.w.Book.Entry(id).Record.Revision != 2 {
		t.Fatal("archive")
	}
	if _, err := definition(h, opEdit, Edit{Target: id, Mode: "edit"}); err == nil {
		t.Fatal("editing archived definition")
	}
	if _, err := definition(h, opArchive, Edit{Target: id, Mode: "restore", Revision: "1"}); err == nil {
		t.Fatal("stale archive")
	}
	h.edit(t, opArchive, Edit{Target: id, Mode: "restore", Revision: "2"})
	key, err = h.proposed.Persist(store)
	if err != nil {
		t.Fatal(err)
	}
	h.install(t, key)
	if h.w.Book.Ready(id) == nil || h.w.Book.Ready(id).Revision != 3 {
		t.Fatal("restore")
	}
}
func TestDraftAndSourceReaderLifetime(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "composite"})
	h.install(t, "")
	id := h.w.Book.Editing()
	d := h.w.Book.Draft(id)
	h.w.Book = h.w.Book.WithReaderAction(id, stdreader.ReadingState{Y: 4, Folds: [][2]int{{0, 2}}}, true, true)
	if !h.w.Book.SameDraft(id, d) {
		t.Fatal("reader changed draft lifetime")
	}
	h.w.Book = h.w.Book.WithRejectedEdit(id)
	live := h.w.Book.Draft(id)
	if live.ReaderEpoch() != 1 || live.FocusSerial() != 1 || !live.Reveal() || live.RejectSerial() != 1 || live.Reading.Y != 4 || d.ReaderEpoch() != 0 || d.Reading != nil {
		t.Fatal(live)
	}
	saved := h.w.Book.Save()
	sd := saved.Drafts[id]
	if sd.ReaderEpoch() != 0 || sd.FocusSerial() != 0 || sd.RejectSerial() != 0 || sd.Reveal() || sd.epoch != 0 || sd.stamp != nil || sd.Reading.Y != 4 {
		t.Fatal(sd)
	}
	saved.Drafts["wrong"] = sd
	saved.Drafts["user.large"] = &Draft{ID: "user.large", Source: cmdexec.Text(strings.Repeat("x", SourceBytes+1))}
	restored := Book{}.Restore(saved)
	sd.Reading.Folds[0][1] = 23
	sd.Steps[0].Command = "edited"
	if restored.SameDraft(id, d) || restored.Editing() != id || restored.DraftCount() != 1 || restored.Draft(id).Reading.Folds[0][1] != 2 || restored.Draft(id).Steps[0].Command != "ui.state" || h.w.Book.Draft(id).Steps[0].Command != "ui.state" {
		t.Fatal(restored)
	}
	if b := restored.Restore(SavedDrafts{Editing: id}); b.Editing() != "" || b.DraftCount() != 0 || b.Revision() != restored.Revision()+1 {
		t.Fatal(b)
	}
	if h.w.Book.SameDraft("unknown", nil) || h.w.Book.SameDraft(id, nil) || h.w.Book.WithRejectedEdit("bad").DraftCount() != 1 {
		t.Fatal("unknown identity")
	}
}
func TestOpaqueRecordsAndDraftLimits(t *testing.T) {
	h := sample()
	bad := json.RawMessage(`{"id":"user.bad","name":"Future","version":999,"kind":"composite","future":true}`)
	b := Book{}.Load([]json.RawMessage{bad}, "catalog", h.w.Registry)
	bad[0] = '!'
	if e := b.Entry("user.bad"); e == nil || string(e.Raw[:1]) != "{" || e.Record != nil || e.Name != "Future" || e.Kind != "composite" || len(e.Issues) == 0 || b.Ready("user.bad") != nil {
		t.Fatal(e)
	}
	h.w.Book = b
	if _, e := definition(h, opEdit, Edit{Target: "user.bad", Mode: "edit"}); e == nil {
		t.Fatal("opaque draft")
	}
	if r, e := validate(h, validationArgs{Target: "user.bad"}); e != nil || r.(Validation).Valid {
		t.Fatal(r, e)
	}
	if _, e := validate(h, validationArgs{Target: "unknown"}); e == nil || e.Code != "unknown_definition" {
		t.Fatal(e)
	}
	values := SavedDrafts{Drafts: map[string]*Draft{}}
	for i := 0; i < 34; i++ {
		id := fmt.Sprintf("user.%02d", i)
		values.Drafts[id] = &Draft{ID: id}
	}
	h.w.Book = b.Restore(values)
	if !h.w.Book.HasDraft("user.31") || h.w.Book.HasDraft("user.32") || h.w.Book.DraftCount() != 32 {
		t.Fatal("draft budget or order")
	}
	if _, e := definition(h, opNew, Edit{Kind: "preset"}); e == nil {
		t.Fatal("over budget")
	}
}
