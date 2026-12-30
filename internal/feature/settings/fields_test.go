package settings

import (
	"slices"
	"strconv"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
	"xggit/internal/titlebar"
	"xggit/internal/workspacesnapshot"
)

func TestFieldRegistrationRejectsBrokenDeclarations(t *testing.T) {
	good := catalog.byName["font"]
	for _, defs := range [][]definition{
		{good, good}, {setting("", "reading", writeTheme)}, {setting("wrap", "reading", writeLegacyWrap)},
		{setting("new", "unknown", writeTheme)}, {{name: "missingWriter", category: "general"}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted invalid fields", defs)
				}
			}()
			buildFields(defs)
		}()
	}
}

func TestPublishedSettingsMatchControlsAndCommand(t *testing.T) {
	h := opened()
	schema := func(id string) []feature.Parameter {
		for _, c := range Feature().Commands {
			if d := c.Definition(); d.ID == id {
				return d.Parameters
			}
		}
		t.Fatal("missing command", id)
		return nil
	}
	params := schema("settings.edit")
	visible := h.engine.Report(h).Fields
	names, categories, reveal := params[0].Fields[0].Enum, params[2].Enum, params[4].Enum
	if !slices.Equal(visible, Fields()) || !slices.Equal(names, append(slices.Clone(visible), "wrap")) || !slices.Equal(names, reveal) {
		t.Fatal("fields, edit and reveal differ", visible, names, reveal)
	}
	var want []string
	for _, c := range settingsview.Categories() {
		want = append(want, c.Value)
	}
	if !slices.Equal(categories, want) {
		t.Fatal(categories, want)
	}
	// A caller can edit its copy of the schema without changing a later
	// command or another parameter of the same command.
	names[0], categories[0], visible[0] = "bad", "bad", "bad"
	again := schema("settings.edit")
	if !slices.Equal(again[0].Fields[0].Enum, reveal) || !slices.Equal(again[2].Enum, want) || Fields()[0] == "bad" {
		t.Fatal("shared settings declarations")
	}
	slots := schema("toolbar.configure")[0].Enum
	frame := h.window(WindowInput{})
	row := field(t, frame, "toolbarSlots")
	if len(slots) != len(row.Options) || len(slots) != len(titlebar.SlotCounts()) {
		t.Fatal(slots, row.Options)
	}
	for i, item := range row.Options {
		if slots[i] != item.Value || slots[i] != strconv.Itoa(i) || titlebar.SlotCount(i) != i {
			t.Fatal(i, slots, item)
		}
	}
	before := encoded(t, h.engine.State.Form())
	for _, f := range frame.Fields() {
		if f.Category == "" || !slices.Contains(want, f.Category) {
			t.Error(f.Name, "unknown category", f.Category)
		}
		h.do(t, "settings.edit", Edit{Reveal: f.Name})
		if r := h.engine.Report(h); r.Category != f.Category || r.RevealedField != f.Name {
			t.Fatal(f.Name, r.Category, r.RevealedField)
		}
		if f.Category == "list-hover" && !slices.Contains([]string{"reading", "navigation", "management"}, f.HoverGroup) {
			t.Error(f.Name, f.HoverGroup)
		}
		for _, item := range f.Options {
			if item.Disabled {
				continue
			}
			if item.Label == "" {
				t.Error(f.Name, "missing option label", item.Value)
			}
			_, err := h.engine.State.typedInto([]Field{{Name: f.Name, Value: item.Value}}, h.Text, h.Themes())
			if err != nil {
				t.Error(f.Name, item.Value, err)
			}
		}
	}
	if h.store.writes != 0 || encoded(t, h.engine.State.Form()) != before {
		t.Fatal("revealing settings applied a draft")
	}
}

// The generic cases include every independent opt-in. A field must survive
// the saved panel and applying that draft without enabling the CLI.
func TestConnectionSwitchDraftRoundTrip(t *testing.T) {
	for _, option := range preferences.ConnectionSwitches(&preferences.OptIns[bool]{}) {
		h := opened()
		name := option.Field
		if f := field(t, h.window(WindowInput{}), name); f.Kind != settingsview.Toggle || f.Value != "false" || f.Category != "connection" {
			t.Fatal(name, f)
		}
		h.set(t, name, "true")
		if f := field(t, h.window(WindowInput{}), name); f.Value != "true" {
			t.Fatal(name, f)
		}
		saved := h.engine.State.Save()
		var wire workspacesnapshot.AppSavedPanels
		EncodeSettingsWindow(&saved, &wire)
		h.set(t, name, "false")
		var read SavedSettings
		DecodeSettingsWindow(&wire, &read)
		reopened := opened()
		reopened.engine.Restore(reopened, read, false)
		if field(t, reopened.window(WindowInput{}), name).Value != "true" || h.store.writes != 0 || reopened.store.writes != 0 {
			t.Fatal(name, "lost or applied during restore")
		}
		draft, err := reopened.engine.Ready(reopened)
		if err != nil {
			t.Fatal(err)
		}
		next := reopened.store.values.With(draft)
		if next.AutomationEnabled || next.AutomationContentRead {
			t.Fatal(name, "enabled connection")
		}
		for _, v := range preferences.ConnectionSwitches(&next.OptIns) {
			if *v.Value != (name == v.Field) {
				t.Fatal(name, "changed", v.Field)
			}
		}
	}
}
