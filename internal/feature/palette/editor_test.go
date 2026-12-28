package palette

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func TestNativeSourceHasOnePublicationForTextAndReading(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "preset"})
	h.install(t, "")
	id := h.w.Book.Editing()
	before := h.w.Book.Draft(id)
	token := h.w.DraftToken(before)
	h.mount = SourceReading{Identity: "doc"}
	source := `{"name":"changed","steps":[{"command":"ui.state"}]}`
	point := SourceReading{Identity: "doc", Reading: stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 2, Head: 3}}}}
	field := func(k, v string) cmdexec.FormField { return cmdexec.FormField{Name: k, Value: v} }
	body := field("source", source)
	raw := func(v SourceReading) cmdexec.FormField { b, _ := json.Marshal(v); return field("reading", string(b)) }
	pos := raw(point)
	other := point
	other.Identity = "other"
	semantic := point
	semantic.Reading.Find = "not typed"
	invalid := point
	invalid.Reading.Folds = [][2]int{{0, 2}}
	for _, fields := range [][]cmdexec.FormField{
		{body, body}, {pos, pos}, {pos}, {body, field("name", "x")}, {body, field("reading", "{")}, {body, raw(other)}, {body, raw(semantic)}, {body, raw(invalid)}, {field("source", Source(before)), pos},
	} {
		if _, err := prepareDraft(h, Edit{Target: id, ProjectionToken: token, Fields: fields}); err == nil || h.proposed != nil || !h.w.Book.SameDraft(id, before) {
			t.Fatal(fields, err)
		}
	}
	args := Edit{Target: id, Fields: []cmdexec.FormField{body, pos}}
	if _, err := prepareDraft(h, args); err == nil {
		t.Fatal("reading requires a version")
	}
	args.ProjectionToken = token
	h.failure = fmt.Errorf("closed document")
	if _, err := prepareDraft(h, args); err == nil {
		t.Fatal("stale document")
	}
	h.failure = nil
	h.edit(t, opDraft, args)
	v := h.proposed
	mount := v.Native()
	update, remove, find := mount.update, mount.remove, mount.find
	if update != id || remove != "" || find || !h.w.Book.SameDraft(id, before) || h.w.Book.Draft(id).Source != nil {
		t.Fatal("modification before commit")
	}
	h.install(t, "")
	d := h.w.Book.Draft(id)
	if d.ReaderEpoch() != 1 || d.Name != "changed" || Source(d) != source || d.Kind != "preset" || d.Reveal() || d.Reading == nil || !reflect.DeepEqual(*d.Reading, point.Reading) || h.w.Book.SameDraft(id, before) {
		t.Fatal(d)
	}
	if _, err := prepareDraft(h, args); err == nil {
		t.Fatal("captured edit replayed")
	}
	d.Reading.Selections[0].Head = 40
	if h.w.Book.Draft(id).Reading.Selections[0].Head != 3 {
		t.Fatal("editor state aliased")
	}
	for _, reading := range []stdreader.ReadingState{
		{FindScope: []editor.Selection{{}}}, {X: -1}, {Y: math.NaN()}, {AnchorLine: -1}, {AnchorOffset: math.Inf(1)},
		{Selections: []editor.Selection{{Head: len(source) + 1}}}, {Folds: [][2]int{{-1, 0}}},
	} {
		if err := ValidateSourceReading(stdreader.ReadingState{}, reading, source); err == nil {
			t.Fatal(reading)
		}
	}
}
func TestTemplateAndFocusRequireTheCorrectEditor(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "preset"})
	h.install(t, "")
	id := h.w.Book.Editing()
	prior := h.w
	h.w.Library = h.w.Library.Closed()
	for _, mode := range []string{"focus", "reveal", "find"} {
		if _, e := prepareEditor(h, Edit{Target: id, Mode: mode}); e == nil {
			t.Fatal(mode)
		}
	}
	h.w = prior
	h.failure = fmt.Errorf("owner")
	if _, e := prepareEditor(h, Edit{Target: id, Mode: "focus"}); e != h.failure {
		t.Fatal(e)
	}
	h.failure = nil
	for _, edit := range []Edit{{Mode: "insert", Source: "missing"}, {Mode: "reveal", Line: "no"}, {Mode: "toggle-fold", Line: "x"}} {
		edit.Target = id
		if _, err := prepareEditor(h, edit); err == nil || h.proposed != nil {
			t.Fatal(edit, err)
		}
	}
	h.edit(t, opEditor, Edit{Mode: "insert", Target: id, Source: "custom.action"})
	before, after, kind, ok := h.proposed.Effect()
	if !ok || kind != "definition.editor.applied" || feature.PanelFact.In(before).Key == feature.PanelFact.In(after).Key || h.capture != "definition" {
		t.Fatal(kind)
	}
	h.install(t, "")
	d := h.w.Book.Draft(id)
	if d.Kind != "composite" || d.Source == nil || d.ReaderEpoch() != 1 || d.FocusSerial() != 1 || h.w.Library.Selected() != id || h.w.Library.Source() != "user" || h.w.Library.Query() != "" || h.w.Library.Kind() != "all" {
		t.Fatal(d)
	}
	var doc definitionSourceDocument
	if json.Unmarshal([]byte(*d.Source), &doc) != nil || len(doc.Steps) != 2 || doc.Steps[1].Command != "custom.action" || string(bytes.TrimSpace(doc.Steps[1].Arguments)) == "" {
		t.Fatal(doc)
	}
	var values map[string]any
	if json.Unmarshal(doc.Steps[1].Arguments, &values) != nil || len(values) != 2 || values["choice"] != "one" || values["state"] != false {
		t.Fatal(values)
	}
	h.edit(t, opEditor, Edit{Mode: "find", Target: id, Query: cmdexec.Text("steps")})
	mount := h.proposed.Native()
	update, find := mount.update, mount.find
	if !find || update != id {
		t.Fatal("find target")
	}
	h.install(t, "")
	next := h.w.Book.Draft(id)
	if !next.Reveal() || next.ReaderEpoch() != 2 || next.Reading.Find != "steps" || next.FocusSerial() != 2 || d.Reading.Find != "" {
		t.Fatal(next)
	}
	if _, err := prepareInput(h, Edit{Target: id, Mode: "add"}); err == nil {
		t.Fatal("lost JSON version")
	}
}
func TestLibraryFilterAndSelectionHaveIndependentReading(t *testing.T) {
	for _, input := range []LibraryArgs{{Query: cmdexec.Text("term")}, {Kind: "query"}, {Source: "user"}} {
		h := sample()
		prev := Library{}.Restore(SavedLibrary{Open: true, Selected: "custom.action", ListY: 40, DetailsY: 17})
		h.w.Library = prev
		h.w.Book = h.w.Book.WithDrafts(map[string]*Draft{"custom.action": {ID: "custom.action"}})
		if _, err := prepareLibraryFilter(h, input); err != nil {
			t.Fatal(err)
		}
		h.install(t, "")
		l := h.w.Library
		if l.List().Y != 0 || l.Details().Y != 17 || l.Session() != prev.Session() || l.ListVersion() != prev.ListVersion()+1 || l.DetailsVersion() != prev.DetailsVersion() || l.RevealSerial() != 0 || l.Revision() != prev.Revision()+1 || h.w.Book.Editing() != "" {
			t.Fatal(l)
		}
		if _, err := prepareLibraryFilter(h, input); err != nil || h.proposed.changed {
			t.Fatal(err)
		}
	}
	for _, op := range []action{opLibraryOpen, opLibrarySelect} {
		h := sample()
		l := Library{}.Restore(SavedLibrary{Open: op == opLibrarySelect, ListY: 40, DetailsY: 17})
		h.w.Library = l
		h.w.Book = h.w.Book.WithDrafts(map[string]*Draft{"custom.action": {ID: "custom.action"}})
		if _, err := library(h, op, LibraryArgs{Target: "custom.action"}); err != nil {
			t.Fatal(err)
		}
		if op == opLibrarySelect && h.proposed.kind != "command.library.selected" {
			t.Fatal(h.proposed.kind)
		}
		h.install(t, "")
		next := h.w.Library
		if next.Selected() != "custom.action" || next.List().Y != 40 || next.Details().Y != 0 || next.ListVersion() != l.ListVersion() || next.DetailsVersion() != l.DetailsVersion()+1 || next.RevealSerial() != 1 || h.w.Book.Editing() != "custom.action" {
			t.Fatal(next)
		}
		h.w.Library = next.WithDetails(commandview.Reading{Y: 22})
		if _, err := library(h, op, LibraryArgs{Target: "custom.action"}); err != nil || h.proposed.changed {
			t.Fatal(err, "unchanged selection")
		}
	}
	h := sample()
	h.w.Library = Library{}.WithSelected("ui.state")
	if _, err := prepareLibraryOpen(h, LibraryArgs{}); err != nil {
		t.Fatal(err)
	}
	h.install(t, "")
	if h.w.Library.RevealSerial() != 0 || h.w.Book.Editing() != "" {
		t.Fatal(h.w.Library)
	}
}
