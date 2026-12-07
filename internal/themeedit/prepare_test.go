package themeedit

import (
	"encoding/json"
	"reflect"
	"testing"
)

func fixture() Environment {
	roles := []Role{{"ui.Background", "背景", "界面"}, {"ui.Text", "文字", "界面"}, {"editor.Added", "新增", "代码"}}
	p := Palette{Name: "Dark", Defaults: map[string]string{"ui.Background": "#102030", "ui.Text": "#ffffff", "editor.Added": "#10ff20"}, Roles: roles, Search: map[string]string{"ui.Background": "background", "ui.Text": "text", "editor.Added": "added"}}
	return Environment{SettingsOpen: true, SettingsTheme: "", CopyLabel: "Copy", Palettes: map[string]Palette{"": p}, Groups: map[string]string{"interface": "界面", "code": "代码"}}
}

func run(t *testing.T, s State, env Environment, r Request) Plan {
	t.Helper()
	p, err := Prepare(s, env, r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPreparationOwnsCopiesAndKeepsStoredSparseDefinitions(t *testing.T) {
	env := fixture()
	stored := Definition{Version: 1, ID: "custom:sparse", Name: "Sparse", Base: ""}
	env.Saved = map[string]Definition{stored.ID: stored}
	env.Resolved = map[string]Definition{stored.ID: {Version: 1, ID: stored.ID, Name: stored.Name, Base: "", Colors: env.Palettes[""].Defaults}}
	before, _ := json.Marshal(env)
	p := run(t, State{}, env, Request{ID: "theme.editor", Target: stored.ID})
	if p.SettingsVisible || !p.Editor.ReturnSettings || !p.Editor.Preview || p.Saved[stored.ID].Colors != nil {
		t.Fatal("editor opening rewrote storage or settings draft")
	}
	p.Editor.Draft.Colors["ui.Text"] = "#abcdef"
	if env.Palettes[""].Defaults["ui.Text"] != "#ffffff" {
		t.Fatal("editor aliases supplied palette")
	}
	now, _ := json.Marshal(env)
	if string(before) != string(now) {
		t.Fatal("preparation mutated environment")
	}
	saved := run(t, p.Editor, env, Request{ID: "theme.save"})
	if !saved.Persist || saved.Applied != stored.ID || !saved.SettingsVisible || saved.SettingsTheme != stored.ID || saved.Editor.Open {
		t.Fatal("save did not prepare coordinated candidate")
	}
	saved.Saved[stored.ID].Colors["ui.Text"] = "#000000"
	if p.Editor.Draft.Colors["ui.Text"] != "#abcdef" {
		t.Fatal("saved candidate aliases draft")
	}
}

func TestDraftEditFilterRoleAndResetPrepareActualValues(t *testing.T) {
	env := fixture()
	p := run(t, State{}, env, Request{ID: "theme.editor"})
	s := p.Editor
	p = run(t, s, env, Request{ID: "theme.edit", Role: "editor.Added", Color: "#AABBCCFF"})
	if p.Editor.Draft.Colors["editor.Added"] != "#aabbccff" || p.Editor.Role != "editor.Added" || p.Editor.Group != "代码" || p.Persist || s.Draft.Colors["editor.Added"] != "#10ff20" {
		t.Fatal("edit or ownership mismatch")
	}
	p = run(t, p.Editor, env, Request{ID: "theme.filter", QuerySet: true, Query: "added", ModifiedSet: true, ModifiedOnly: true})
	roles := Visible(p.Editor, env.Palettes[""])
	if len(roles) != 1 || roles[0].ID != "editor.Added" {
		t.Fatal("localized role query lost semantics", roles)
	}
	p = run(t, p.Editor, env, Request{ID: "theme.reset", Role: "editor.Added"})
	if len(Visible(p.Editor, env.Palettes[""])) != 0 || p.Editor.Hex != "#10ff20" {
		t.Fatal("reset not reflected in modified-only projection")
	}
	p = run(t, p.Editor, env, Request{ID: "theme.group", Group: "interface"})
	if p.Editor.Query != "" || p.Editor.Role != "ui.Background" || !p.ResetScroll {
		t.Fatal("group did not prepare selection/reading hint")
	}
}

func TestInvalidPreparationNeverMutatesInputs(t *testing.T) {
	env := fixture()
	s := run(t, State{}, env, Request{ID: "theme.editor"}).Editor
	for _, r := range []Request{{ID: "theme.edit", Role: "bad", Color: "#ffffff"}, {ID: "theme.edit", Role: "ui.Text", Color: "#+12345"}, {ID: "theme.group", Group: "missing"}, {ID: "theme.role.select", Role: "missing"}, {ID: "theme.save"}, {ID: "theme.apply", Target: "missing"}, {ID: "theme.unknown"}} {
		before := CloneState(s)
		if _, err := Prepare(s, env, r); err == nil || !reflect.DeepEqual(before, s) {
			t.Fatal("invalid preparation mutated or succeeded", r, err)
		}
	}
	if _, err := Prepare(State{}, env, Request{ID: "theme.preview"}); err == nil {
		t.Fatal("closed editor accepted preview")
	}
}

func TestApplyCancelDeleteAndNewIdentityAreSeparateFromPersistence(t *testing.T) {
	env := fixture()
	p := run(t, State{}, env, Request{ID: "theme.editor"})
	saved := run(t, p.Editor, env, Request{ID: "theme.save", NewID: "custom:new"})
	if !saved.Persist || len(saved.Saved) != 1 || saved.Saved["custom:new"].ID != "custom:new" || env.Saved != nil {
		t.Fatal("save executed or lost stable identity")
	}
	env.Saved, env.Applied, env.SettingsTheme = saved.Saved, saved.Applied, saved.Applied
	p = run(t, State{}, env, Request{ID: "theme.editor", Target: "custom:new"})
	cancel := run(t, p.Editor, env, Request{ID: "theme.cancel"})
	if cancel.Persist || !cancel.SettingsVisible || cancel.Editor.Open || cancel.Applied != "custom:new" {
		t.Fatal("cancel changed applied palette")
	}
	deleted := run(t, p.Editor, env, Request{ID: "theme.delete", Target: "custom:new"})
	if !deleted.Persist || deleted.Applied != "" || deleted.SettingsTheme != "" || deleted.Editor.Draft.ID != "" || len(deleted.Saved) != 0 || len(env.Saved) != 1 {
		t.Fatal("delete did not prepare actual fallback and detached catalog")
	}
	plain := run(t, State{}, fixture(), Request{ID: "theme.apply", Target: ""})
	if plain.Saved != nil {
		t.Fatal("applying builtin normalized unrelated stored catalog")
	}
}

func TestQuickThemePreservesDrafts(t *testing.T) {
	env := fixture()
	opened := run(t, State{}, env, Request{ID: "theme.editor"}).Editor
	opened.Draft.Name = "unsaved theme"
	for _, dirty := range []bool{false, true} {
		env.SettingsTheme = env.Applied
		if dirty {
			env.SettingsTheme = "unsaved choice"
		}
		p := run(t, opened, env, Request{ID: "theme.select", Target: "system"})
		if !reflect.DeepEqual(p.Editor, opened) || p.SettingsVisible != env.SettingsOpen || !p.Persist || p.Applied != "system" {
			t.Fatalf("quick selection lost editor: %+v", p)
		}
		expected := "system"
		if dirty {
			expected = env.SettingsTheme
		}
		if p.SettingsTheme != expected {
			t.Fatalf("settings draft overwritten: %q", p.SettingsTheme)
		}
	}
	if _, err := Prepare(opened, env, Request{ID: "theme.select", Target: "missing"}); err == nil {
		t.Fatal("invalid theme accepted")
	}
}
