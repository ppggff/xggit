package palette

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func TestDefinitionSaveDoesNotBypassTheSavedRevision(t *testing.T) {
	h := sample()
	id := "user.stale"
	d := &commandschema.Definition{ID: id, Revision: 4, Version: 1, Name: "saved", Kind: "preset", Steps: []commandschema.Step{{ID: "step", Command: "ui.state", Version: 1, Arguments: json.RawMessage("{}")}}}
	data, _ := json.Marshal(d)
	h.w.Book = h.w.Book.Load([]json.RawMessage{data}, "before", h.w.Registry)
	h.edit(t, opEdit, Edit{Mode: "edit", Target: id})
	h.install(t, "")
	original := h.w
	draft := h.w.Book.Draft(id)
	if draft.BaseRevision != 4 || draft.BaseKey != cmdkernel.Key(d) || draft.Name != "saved" || h.w.Book.Dirty(draft) {
		t.Fatal(draft)
	}
	if original.Library.ListVersion() != 1 || original.Library.DetailsVersion() != 1 || original.Library.Revision() != 1 || original.Library.RevealSerial() != 0 {
		t.Fatal(original.Library)
	}
	h.edit(t, opEdit, Edit{Mode: "edit", Target: id})
	if h.proposed.changed {
		t.Fatal("already editing")
	}
	h.install(t, "")
	closed := h.w.Library.Closed()
	h.w.Library = closed
	h.edit(t, opEdit, Edit{Mode: "edit", Target: id})
	if !h.proposed.changed {
		t.Fatal("did not reopen")
	}
	h.install(t, "")
	if h.w.Library.Session() != closed.Session()+1 || h.w.Library.Revision() != closed.Revision()+1 || h.w.Library.DetailsVersion() != closed.DetailsVersion()+1 {
		t.Fatal(h.w.Library)
	}
	h.w.Stored = false
	if _, e := prepareSave(h, Edit{Target: id}); e == nil || e.Error() != "用户定义存储不可用，草稿已保留" {
		t.Fatal(e)
	}
	h.w = original
	for _, reason := range []string{"changed", "version", "unreadable", "removed", "reference", "key"} {
		h.w = original
		entries := h.w.Book.Entries()
		drafts := h.w.Book.Drafts()
		switch reason {
		case "changed":
			entries[0].Record.Name = "replaced"
		case "version":
			drafts[id].BaseRevision++
		case "unreadable":
			entries[0].Record = nil
		case "removed":
			entries = nil
		case "reference":
			drafts[id].BaseRevision = 0
		case "key":
			drafts[id].BaseKey = ""
		}
		h.w.Book = h.w.Book.WithEntries(entries).WithDrafts(drafts)
		before := h.w.Book.Save()
		if _, err := prepareSave(h, Edit{Target: id}); err == nil || err.Error() != "已保存定义已变化，草稿未覆盖" || h.proposed != nil || !reflect.DeepEqual(before, h.w.Book.Save()) {
			t.Fatal(reason, err)
		}
		if reason != "removed" {
			_, issues := h.w.Book.Check(h.w.Book.Draft(id), h.w.Registry)
			if len(issues) != 1 || issues[0].Location != "revision" {
				t.Fatal(reason, issues)
			}
		}
	}
	h.w = original
	h.edit(t, opDraft, Edit{Target: id, Fields: editFields("name", "updated")})
	h.install(t, "")
	updated := h.w
	next := updated.Book.Draft(id)
	if draft.Name != "saved" || next.Name != "updated" || next.epoch != draft.epoch+1 || next.ReaderEpoch() != draft.ReaderEpoch()+1 {
		t.Fatal(next)
	}
	h.edit(t, opSave, Edit{Target: id})
	v := h.proposed
	before, after, kind, changed := v.Effect()
	if !changed || !v.Writes() || kind != "definition.saved" || feature.PanelFact.In(before).Count != 1 || feature.PanelFact.In(after).Count != 1 || len(v.write.records) != 1 || v.write.key != "before" {
		t.Fatal(v)
	}
	var encoded commandschema.Definition
	if json.Unmarshal(v.write.records[0], &encoded) != nil || encoded.Revision != 5 || encoded.Name != "updated" {
		t.Fatal(encoded)
	}
	h.install(t, "after")
	saved := h.w.Book.Draft(id)
	if saved.epoch != next.epoch+1 || saved.BaseRevision != 5 || saved.BaseKey != cmdkernel.Key(&encoded) || h.w.Book.Entry(id).Record.Name != "updated" || h.w.Library.Revision() != updated.Library.Revision()+1 || h.w.Book.Key() != "after" {
		t.Fatal(saved)
	}
	h.edit(t, opDiscard, Edit{Target: id})
	b, a, _, _ := h.proposed.Effect()
	if feature.PanelFact.In(b).Selected != id || feature.PanelFact.In(a).Selected != "" {
		t.Fatal(b, a)
	}
	revision := h.w.Library.Revision()
	h.install(t, "")
	if h.w.Library.Revision() != revision+1 || h.w.Library.Selected() != id || h.w.Book.Editing() != "" {
		t.Fatal(h.w.Library)
	}
}
func TestDraftTokenIncludesSemanticReadingButNotTheCaret(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "preset"})
	h.install(t, "")
	id := h.w.Book.Editing()
	d := h.w.Book.Draft(id)
	token := h.w.DraftToken(d)
	d.Reading = &stdreader.ReadingState{Selections: []editor.Selection{{Head: 2}}, X: 9, Y: 12, AnchorLine: 2, AnchorOffset: 4}
	if h.w.DraftToken(d) != token {
		t.Fatal("selection changed semantic version")
	}
	d.Reading.Find = "needle"
	if h.w.DraftToken(d) == token {
		t.Fatal("find missing from version")
	}
	old := h.w.Book.Draft(id)
	d.stamp = old.stamp
	d.readerEpoch = 7
	d.bodyFocusSerial = 12
	d.nativeRejectSerial = 5
	d.bodyReveal = true
	data := SavedDrafts{Editing: id, Drafts: map[string]*Draft{id: d, "user.nil": nil}}
	restored := h.w.Book.Restore(data)
	got := restored.Draft(id)
	if got == nil || got.ReaderEpoch() != 0 || got.Reveal() || got.FocusSerial() != 0 || got.RejectSerial() != 0 || restored.SameDraft(id, old) || !restored.SameDraft(id, got) {
		t.Fatal(got)
	}
}
func TestDraftBudgetsRejectDuplicateNestedIdentities(t *testing.T) {
	base := &Draft{ID: "user.d", Kind: "preset", Inputs: []InputDraft{{ID: "field"}}, Steps: []StepDraft{{ID: "step", Bindings: []BindingDraft{{ID: "binding"}}}}}
	if !validDraft(base) || validDraft(nil) {
		t.Fatal("invalid fixture")
	}
	for i, breakIt := range []func(*Draft){
		func(d *Draft) { d.ID = "not-user" },
		func(d *Draft) { d.Steps[0].ID = "field" },
		func(d *Draft) { d.Steps[0].ID = "!" },
		func(d *Draft) { d.Inputs[0].ID = "!" },
		func(d *Draft) { d.Inputs = append(d.Inputs, InputDraft{ID: "field"}) },
		func(d *Draft) { d.Steps[0].Bindings[0].ID = "step" },
		func(d *Draft) { d.Steps[0].Bindings[0].ID = "!" },
		func(d *Draft) { d.Steps[0].Bindings = append(d.Steps[0].Bindings, BindingDraft{ID: "binding"}) },
		func(d *Draft) { d.Steps[0].Arguments = strings.Repeat("x", 4097) },
		func(d *Draft) { d.Source = cmdexec.Text(strings.Repeat("x", 65537)) },
		func(d *Draft) { d.Name = strings.Repeat("x", 128<<10) },
		func(d *Draft) {
			for i := 0; i < 16; i++ {
				d.Inputs = append(d.Inputs, InputDraft{ID: fmt.Sprint("i", i)})
			}
		},
		func(d *Draft) {
			for i := 0; i < 32; i++ {
				d.Steps = append(d.Steps, StepDraft{ID: fmt.Sprint("s", i)})
			}
		},
		func(d *Draft) {
			for i := 0; i < 16; i++ {
				d.Steps[0].Bindings = append(d.Steps[0].Bindings, BindingDraft{ID: fmt.Sprint("b", i)})
			}
		},
	} {
		d := cloneDraft(base)
		breakIt(d)
		if validDraft(d) || !validDraft(base) {
			t.Fatal(i)
		}
	}
}

type captureHost struct {
	*testHost
	value stdreader.ReadingState
}

func (c *captureHost) Capture(scope string) error {
	c.w.Book = c.w.Book.WithReading(c.w.Book.Editing(), c.value)
	return nil
}
func TestEditorUsesReadingCapturedDuringPreparation(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "preset"})
	h.install(t, "")
	id := h.w.Book.Editing()
	old := h.w.Book.Draft(id)
	c := &captureHost{testHost: h, value: stdreader.ReadingState{Find: "changed during capture"}}
	if _, err := prepareEditor(c, Edit{Target: id, Mode: "focus"}); err != nil {
		t.Fatal(err)
	}
	h.install(t, "")
	d := h.w.Book.Draft(id)
	if d.Reading.Find != c.value.Find || d.epoch != old.epoch+1 || d.Reveal() || d.FocusSerial() != 1 || d.ReaderEpoch() != 1 || old.Reading != nil {
		t.Fatal(d)
	}
	h.edit(t, opEditor, Edit{Target: id, Mode: "reveal", Line: "2"})
	_, _, find, _ := h.proposed.Native()
	if find {
		t.Fatal("line reveal focused find")
	}
	h.install(t, "")
	d = h.w.Book.Draft(id)
	if !d.Reveal() || d.FocusSerial() != 2 || d.ReaderEpoch() != 2 {
		t.Fatal(d)
	}
	h.w.Library = h.w.Library.WithSelected("other")
	if _, e := prepareEditor(h, Edit{Target: id, Mode: "focus"}); e == nil {
		t.Fatal("other selection")
	}
	h.w.Library = h.w.Library.WithFilter("builtin", "query", "term")
	h.edit(t, opEditor, Edit{Target: id, Mode: "insert", Source: "ui.state"})
	h.install(t, "")
	if h.w.Library.Source() != "user" || h.w.Library.Kind() != "all" || h.w.Library.Query() != "" || h.w.Library.Selected() != id || h.w.Book.Editing() != id {
		t.Fatal(h.w.Library)
	}
}

func TestOutputCollapseClampsTheSelectionToThePreview(t *testing.T) {
	h := sample()
	raw := []byte(`{"data":"` + strings.Repeat("a", PreviewBytes+55) + `"}`)
	full, _ := h.w.Panel.WithResult(raw)
	end := PreviewBytes + 30
	pos := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: end, Head: end}}, Find: "keep"}
	full = full.RestoreReading(SavedPanel{OutputExpanded: true, Reading: &pos})
	h.w.Panel = full
	h.w.Output = readingcontrol.NewCodeText(full.Document())
	h.w.OutputID = "document"
	if _, err := output(h, OutputArgs{Expanded: cmdexec.Bool(false)}); err != nil {
		t.Fatal(err)
	}
	h.install(t, "")
	got := h.w.Panel.Reading()
	if len(got.Selections) != 1 || got.Selections[0].Head != PreviewBytes || got.Selections[0].Anchor != PreviewBytes || got.Find != "keep" || full.Reading().Selections[0].Head != end || h.w.Panel.Expanded() {
		t.Fatal(got)
	}
	h.w.Panel.resultJSON = ""
	if _, err := output(h, OutputArgs{Expanded: cmdexec.Bool(true)}); err == nil || err.Error() != "当前结果无需展开" {
		t.Fatal(err)
	}
	h.w.Panel.resultJSON = "!"
	if _, err := output(h, OutputArgs{Expanded: cmdexec.Bool(true)}); err == nil || err.Error() != "命令结果不是有效JSON" {
		t.Fatal(err)
	}
}
