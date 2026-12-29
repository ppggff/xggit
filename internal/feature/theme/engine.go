package theme

import (
	"fmt"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/themeedit"
)

// Engine keeps the editor.
type Engine struct {
	State State
}

// Fields are what theme.draft can write.
var Fields = []string{"name", "hex"}

// Draft identifies the draft for theme.draft: a token that changes with every
// edit, and a key of what is edited.
func (c *Engine) Draft(h Host) (target, token, key string) {
	target, key = c.State.editor.Draft.ID, cmdkernel.Key(c.State.editor)
	return target, fmt.Sprintf("draft:%s:theme:%s:%s:%d", h.Run(), target, key, c.State.revision), key
}

func (c *Engine) token(h Host) string {
	_, token, _ := c.Draft(h)
	return token
}

func (c *Engine) checkToken(h Host, token string) error {
	if token != "" && token != c.token(h) {
		return fmt.Errorf("主题草稿已变化，请重新查询")
	}
	return nil
}

// Saved is the editor for the workspace file.
func (c *Engine) Saved(h Host) Saved {
	reading := h.Reading(c.State.reading)
	return Saved{Editor: c.State.editor, X: reading.X, Y: reading.Y}
}

// Restore shows the editor as it was saved.
func (c *Engine) Restore(v Saved) { c.State = c.State.restored(v) }

// importing reports whether a theme is being imported.
func importing(h Host) bool {
	slot := h.Files().Slot()
	root, ok := slot.Root()
	return slot.Busy && ok && root.CommandID == importCommand
}

// Own is one of the user's themes, if it can be used.
func Own(themes map[string]themeedit.Definition, id string) (themeedit.Definition, bool) {
	t, ok := themes[id]
	if !ok || t.ID != id || !strings.HasPrefix(id, "custom:") || validate(t) != nil {
		return themeedit.Definition{}, false
	}
	return t, true
}

func validate(t themeedit.Definition) error {
	var palette themeedit.Palette
	if colors.Known(t.Base) {
		palette.Defaults, palette.Roles = colors.Defaults(t.Base)
	}
	return themeedit.Validate(t, palette)
}

// palette describes a built-in theme for editing. Roles can also be found by
// their English names.
func palette(h Host, base, name string) themeedit.Palette {
	defaults, roles := colors.Defaults(base)
	search := map[string]string{}
	for _, role := range roles {
		search[role.ID] = colors.RoleLabel(role.ID, func(word string) string { return h.Translate("en", word) })
	}
	return themeedit.Palette{Name: name, Defaults: defaults, Roles: roles, Search: search}
}

func palettes(h Host) map[string]themeedit.Palette {
	all := map[string]themeedit.Palette{}
	for _, t := range colors.Builtin {
		all[t.ID] = palette(h, t.ID, h.Text(t.Label))
	}
	return all
}

func environment(h Host) themeedit.Environment {
	settings := h.Settings()
	form, own := settings.Form(), settings.Own()
	env := themeedit.Environment{Applied: settings.Applied(), SettingsTheme: form.Theme, SettingsOpen: form.Open, CopyLabel: h.Text("副本"), Saved: own, Resolved: map[string]themeedit.Definition{}, Palettes: palettes(h), Groups: map[string]string{}}
	for id := range own {
		if t, ok := Own(own, id); ok {
			env.Resolved[id] = colors.Complete(t)
		}
	}
	for _, group := range colors.Groups {
		env.Groups[group.ID] = group.Label
	}
	return env
}

// visible are the roles that the list shows.
func (c *Engine) visible(h Host) []themeedit.Role {
	return themeedit.Visible(c.State.editor, palette(h, c.State.editor.Draft.Base, ""))
}

// Summary is the editor in receipts.
type Summary struct {
	FilePath        string  `json:"filePath,omitempty"`
	FileBytes       int     `json:"fileBytes,omitempty"`
	FileKey         string  `json:"fileKey,omitempty"`
	EditorKey       string  `json:"editorKey"`
	CatalogKey      string  `json:"catalogKey"`
	Applied         string  `json:"applied"`
	DraftID         string  `json:"draftId"`
	Role            string  `json:"role"`
	Color           string  `json:"color"`
	SettingsKey     string  `json:"settingsKey"`
	Open            bool    `json:"open"`
	Preview         bool    `json:"preview"`
	SettingsVisible bool    `json:"settingsVisible"`
	Revision        uint64  `json:"revision"`
	SettingsSession uint64  `json:"settingsSession"`
	Themes          int     `json:"themeCount"`
	Colors          int     `json:"colorCount"`
	ScrollX         float32 `json:"scrollX"`
	ScrollY         float32 `json:"scrollY"`
}

var EditorFact = cmdkernel.NewFact[Summary](180, "theme")

// outcome is what a command makes of the editor and of the settings.
type outcome struct {
	state  State
	chosen string
	own    map[string]themeedit.Definition
	form   Form
}

func (c *Engine) now(h Host) outcome {
	return outcome{state: c.State, chosen: h.Settings().Applied(), own: h.Settings().Own(), form: h.Settings().Form()}
}

func (v outcome) summary(h Host) Summary {
	e, reading := v.state.editor, h.Reading(v.state.reading)
	return Summary{
		EditorKey: cmdkernel.Key(e), CatalogKey: cmdkernel.Key(v.own), Applied: v.chosen,
		DraftID: e.Draft.ID, Role: e.Role, Color: e.Draft.Colors[e.Role],
		SettingsKey: h.Settings().FormKey(v.form.Theme), Open: e.Open, Preview: e.Preview, SettingsVisible: v.form.Open,
		Revision: v.state.revision, SettingsSession: v.form.Session, Themes: len(v.own), Colors: len(e.Draft.Colors),
		ScrollX: reading.X, ScrollY: reading.Y,
	}
}

// install shows the outcome. Saving it has already succeeded, if it had to be.
func (c *Engine) install(h Host, v outcome) {
	c.State = v.state
	h.Settings().Show(v.form)
}

// identity changes with everything that a theme command starts from.
func (c *Engine) identity(h Host) string {
	return cmdkernel.Key(struct {
		Run, Settings string
		Summary       Summary
	}{h.Run(), h.Settings().Key(), c.now(h).summary(h)})
}

// basis also changes when a file dialog begins or ends.
func (c *Engine) basis(h Host) string {
	slot := h.Files().Slot()
	return fmt.Sprint(c.identity(h), slot.Seq, slot.Busy)
}

func facts(s Summary) cmdkernel.Facts { return cmdkernel.Facts{EditorFact.Of(&s)} }

func applied(kind string, before, after Summary) []cmdkernel.Effect {
	return []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: facts(before)}, After: cmdkernel.Target{Facts: facts(after)}}}
}

// RestoredName handles the legacy default and verifies custom definitions
// before the window installs its first theme.
func RestoredName(id string, custom map[string]themeedit.Definition) (string, bool) {
	if id == "dark" {
		id = ""
	}
	if id == "system" || colors.Known(id) {
		return id, true
	}
	if _, ok := Own(custom, id); ok {
		return id, true
	}
	return "", false
}
