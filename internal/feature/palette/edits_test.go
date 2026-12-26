package palette

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

func editFields(kv ...string) []cmdexec.FormField {
	out := []cmdexec.FormField{}
	for i := 0; i < len(kv); i += 2 {
		out = append(out, cmdexec.FormField{Name: kv[i], Value: kv[i+1]})
	}
	return out
}
func TestStructuredDraftTransitionsAreDetached(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "composite"})
	h.install(t, "")
	id := h.w.Book.Editing()
	draft := func() *Draft { return h.w.Book.Draft(id) }
	change := func(op action, v Edit) *Draft {
		t.Helper()
		prior := h.w
		v.Target = id
		v.ProjectionToken = h.w.DraftToken(draft())
		original := h.w.Book.Save()
		h.edit(t, op, v)
		if !reflect.DeepEqual(original, h.w.Book.Save()) {
			t.Fatal("draft changed in preparation")
		}
		before, after, kind, ok := h.proposed.Effect()
		if !ok || kind != "definition.draft.applied" || feature.PanelFact.In(before).CommandID != id || feature.PanelFact.In(after).CommandID != id || feature.PanelFact.In(before).Key == feature.PanelFact.In(after).Key {
			t.Fatal(op, v, kind)
		}
		h.install(t, "")
		if !reflect.DeepEqual(prior.Book.Save(), original) || prior.Book.Revision()+1 != h.w.Book.Revision() || prior.Book.SameDraft(id, draft()) || v.ProjectionToken == h.w.DraftToken(draft()) {
			t.Fatal("old draft or epoch", op)
		}
		return draft()
	}
	first := draft().SelectedStep
	initial := change(opInput, Edit{Mode: "add"})
	if len(initial.Inputs) != 1 || initial.Inputs[0].ID == "" || !initial.Inputs[0].Required || initial.Inputs[0].Type != "string" {
		t.Fatal(initial)
	}
	input := initial.Inputs[0].ID
	d := change(opInput, Edit{Mode: "edit", Input: input, Fields: editFields("name", "choice", "required", "false", "options", "one\n\ntwo")})
	if d.Inputs[0].Required || d.Inputs[0].Name != "choice" || initial.Inputs[0].Name != "" || d.ReaderEpoch() <= initial.ReaderEpoch() {
		t.Fatal(d)
	}
	d = change(opInput, Edit{Mode: "edit", Input: input, Fields: editFields("required", "true")})
	d = change(opStep, Edit{Mode: "add"})
	if len(d.Steps) != 2 || d.SelectedStep != d.Steps[1].ID || d.Steps[1].Command != "ui.state" || d.SelectedStep == first {
		t.Fatal(d)
	}
	second := d.SelectedStep
	d = change(opStep, Edit{Mode: "edit", Step: second, Fields: editFields("command", "custom.action", "arguments", `{"state":false}`, "raw", "true")})
	if !d.Steps[1].Raw || d.Steps[1].Command != "custom.action" || d.Steps[0].Command != "ui.state" {
		t.Fatal(d)
	}
	d = change(opBinding, Edit{Mode: "add", Step: second})
	binding := d.Steps[1].Bindings[0]
	if binding.Source != "input" || binding.ID == "" {
		t.Fatal(binding)
	}
	d = change(opBinding, Edit{Mode: "edit", Step: second, Binding: binding.ID, Fields: editFields("argument", "choice", "input", "choice")})
	if b := d.Steps[1].Bindings[0]; b.Input != "choice" || b.Argument != "choice" {
		t.Fatal(b)
	}
	value, issues := h.w.Book.Check(d, h.w.Registry)
	if len(issues) > 0 || !slices.Equal(value.Parameters[0].Enum, []string{"one", "two"}) || !value.Parameters[0].Required || value.Steps[1].Bindings[0].Input != "choice" {
		t.Fatal(value, issues)
	}
	cp := h.w.Book.Drafts()[id]
	cp.Steps[1].Bindings[0].Argument = "x"
	cp.Inputs[0].Name = "x"
	if !reflect.DeepEqual(draft(), d) {
		t.Fatal("nested storage aliased")
	}
	restored := draftFromDefinition(value)
	if len(restored.Inputs) != 1 || restored.Inputs[0].Options != "one\ntwo" || restored.Steps[1].Bindings[0].Argument != "choice" || restored.SelectedStep != first {
		t.Fatal(restored)
	}
	d = change(opStep, Edit{Mode: "move", Step: second, Direction: "previous"})
	if d.Steps[0].ID != second || d.Steps[1].ID != first || d.SelectedStep != second {
		t.Fatal(d)
	}
	d = change(opStep, Edit{Mode: "move", Step: second, Direction: "next"})
	if d.Steps[1].ID != second {
		t.Fatal(d)
	}
	d = change(opStep, Edit{Mode: "select", Step: first})
	if d.SelectedStep != first {
		t.Fatal(d)
	}
	h.edit(t, opStep, Edit{Mode: "move", Step: first, Target: id, Direction: "previous"})
	if h.proposed.changed {
		t.Fatal("moved past beginning")
	}
	h.install(t, "")
	d = change(opBinding, Edit{Mode: "remove", Step: second, Binding: binding.ID})
	if len(d.Steps[1].Bindings) != 0 {
		t.Fatal(d)
	}
	d = change(opInput, Edit{Mode: "remove", Input: input})
	if len(d.Inputs) != 0 {
		t.Fatal(d)
	}
	d = change(opStep, Edit{Mode: "remove", Step: first})
	if len(d.Steps) != 1 || d.SelectedStep != second {
		t.Fatal(d)
	}
	d = change(opStep, Edit{Mode: "remove", Step: second})
	if len(d.Steps) != 0 || d.SelectedStep != "" {
		t.Fatal(d)
	}
}
func TestStructuredRejectsMismatchedAndOverBudgetFields(t *testing.T) {
	h := sample()
	h.edit(t, opNew, Edit{Kind: "composite"})
	h.install(t, "")
	id := h.w.Book.Editing()
	h.edit(t, opInput, Edit{Mode: "add", Target: id})
	h.install(t, "")
	d := h.w.Book.Draft(id)
	step, input := d.SelectedStep, d.Inputs[0].ID
	h.edit(t, opBinding, Edit{Mode: "add", Step: step, Target: id})
	h.install(t, "")
	d = h.w.Book.Draft(id)
	binding := d.Steps[0].Bindings[0].ID
	old := h.w.Book.Save()
	reject := func(op action, args Edit) {
		t.Helper()
		if args.Target == "" {
			args.Target = id
		}
		if _, err := definition(h, op, args); err == nil || h.proposed != nil || !reflect.DeepEqual(old, h.w.Book.Save()) {
			t.Fatal(op, args.Mode, args.Step, err)
		}
	}
	for _, op := range []action{opInput, opStep, opBinding} {
		reject(op, Edit{Mode: "add", Step: step, Fields: editFields("name", "x")})
		reject(op, Edit{Mode: "edit", Step: step, Input: input, Binding: binding})
		reject(op, Edit{Mode: "edit", Step: step, Input: input, Binding: binding, Fields: editFields("other", "x")})
		reject(op, Edit{Mode: "remove", Step: "missing", Input: "missing", Binding: "missing"})
	}
	reject(opBinding, Edit{Mode: "remove", Step: step, Binding: "missing"})
	reject(opStep, Edit{Mode: "add", Direction: "previous"})
	reject(opStep, Edit{Mode: "move", Step: step, Direction: "wrong"})
	for _, v := range [][]string{{"true", "false"}, {"not-bool"}} {
		raw, required := []cmdexec.FormField{}, []cmdexec.FormField{}
		for _, s := range v {
			raw = append(raw, cmdexec.FormField{Name: "raw", Value: s})
			required = append(required, cmdexec.FormField{Name: "required", Value: s})
		}
		reject(opStep, Edit{Step: step, Mode: "edit", Fields: raw})
		reject(opInput, Edit{Input: input, Mode: "edit", Fields: required})
	}
	for _, fields := range [][]cmdexec.FormField{nil, editFields("name", "one", "name", "two"), editFields("kind", "other"), editFields("source", strings.Repeat("x", SourceBytes+1))} {
		reject(opDraft, Edit{Fields: fields})
	}
	reject(opSave, Edit{})
	reject(opDiscard, Edit{Target: "missing", ProjectionToken: "stale"})
	reject(opDiscard, Edit{Target: "missing"})
	reject(opArchive, Edit{Target: "missing"})
	reject(opNew, Edit{ProjectionToken: "stale"})
	reject(opEdit, Edit{Target: "custom.action", Mode: "edit"})
	reject(opStep, Edit{Mode: "edit", Step: step, Fields: editFields("arguments", strings.Repeat("a", commandschema.LiteralBytes+1))})
}
func TestCopyDropsOnlyTransientIdentities(t *testing.T) {
	h := sample()
	h.w.Panel = State{}.Select("custom.action", nil)
	h.edit(t, opEdit, Edit{Target: "custom.action", Mode: "copy"})
	h.install(t, "")
	id := h.w.Book.Editing()
	d := h.w.Book.Draft(id)
	if d.Steps[0].Command != "custom.action" || d.Steps[0].Arguments != `{"choice":"two","state":false}` || d.Steps[0].Version != "1" || d.Name != "Command · 副本" {
		t.Fatal(d)
	}
	source := `{"name":"bound","shortcut":"cmd+alt+shift+x","steps":[{"command":"ui.state"}]}`
	h.edit(t, opDraft, Edit{Target: id, Fields: editFields("source", source)})
	h.install(t, "")
	original := h.w.Book.Draft(id)
	h.edit(t, opEdit, Edit{Target: id, Mode: "copy"})
	h.install(t, "")
	copyID := h.w.Book.Editing()
	cp := h.w.Book.Draft(copyID)
	v, issues := cp.compile()
	if len(issues) != 0 || cp.BaseRevision != 0 || cp.BaseKey != "" || v.Shortcut != "" || v.Name != "bound · 副本" || copyID == id || cp.epoch != 1 || Source(original) != source || h.w.Book.Draft(id).Name != "bound" {
		t.Fatal(v, issues, cp)
	}
	h.edit(t, opDiscard, Edit{Target: id})
	before, after, k, changed := h.proposed.Effect()
	if !changed || k != "definition.draft.discarded" || feature.PanelFact.In(before).CommandID != id || feature.PanelFact.In(after).Selected != copyID || feature.PanelFact.In(after).CommandID != id {
		t.Fatal(k, changed)
	}
	prior := h.w.Book
	h.install(t, "")
	if !prior.HasDraft(id) || h.w.Book.HasDraft(id) || h.w.Book.Editing() != copyID || h.w.Library.Selected() != copyID {
		t.Fatal("wrong editor closed")
	}
	h.edit(t, opDiscard, Edit{Target: copyID})
	h.install(t, "")
	if h.w.Library.Selected() != "ui.state" || h.w.Book.HasDraft(copyID) || h.w.Book.Editing() != "" {
		t.Fatal(h.w.Library)
	}
}
