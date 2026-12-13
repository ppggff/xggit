package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"reflect"
	"sort"
	"strings"
	"xggit/internal/themeedit"
)

type customTheme = themeedit.Definition
type themeEditorState = themeedit.State
type themeRole = themeedit.Role

func builtinTheme(id string) bool {
	for _, t := range themeChoices {
		if t.id == id {
			return true
		}
	}
	return false
}
func cloneTheme(t customTheme) customTheme { return themeedit.Clone(t) }
func themeHex(c ui.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}
func parseThemeColor(s string) (ui.Color, error) {
	if err := themeedit.ValidateColor(s); err != nil {
		return ui.Color{}, err
	}
	return ui.Hex(s), nil
}

var syntaxThemeRoles = []struct {
	name string
	kind editor.TokenKind
}{
	{"Keyword", editor.TokenKeyword}, {"Operator", editor.TokenOperator}, {"Type", editor.TokenType}, {"Function", editor.TokenFunction}, {"String", editor.TokenString}, {"Number", editor.TokenNumber}, {"Comment", editor.TokenComment}, {"Constant", editor.TokenConstant}, {"Property", editor.TokenProperty}, {"Meta", editor.TokenMeta},
}

func baseCodeTheme(t *ui.Theme) *editor.Theme {
	ct := editor.DefaultTheme(t)
	ct.Cursor = t.Text
	if !t.Dark {
		ct.Background = t.Background
		ct.Text = t.Text
		ct.LineNumber = ui.Hex("#666666")
		ct.Added = ui.Hex("#008000")
		ct.Deleted = ui.Hex("#cc0000")
		ct.Modified = ui.Hex("#996000")
	}
	return ct
}
func themeDefaults(base string) (map[string]string, []themeRole) {
	colors := map[string]string{}
	var roles []themeRole
	add := func(id, label, group string, c ui.Color) {
		colors[id] = themeHex(c)
		roles = append(roles, themeRole{ID: id, Label: themeRoleLabel(id), Group: group})
	}
	fields := func(prefix, group string, obj any) {
		v := reflect.ValueOf(obj).Elem()
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).Type() == reflect.TypeOf(ui.Color{}) {
				name := typ.Field(i).Name
				add(prefix+name, name, group, v.Field(i).Interface().(ui.Color))
			}
		}
	}
	t := appTheme(base)
	fields("ui.", "界面", t)
	ct := baseCodeTheme(t)
	fields("editor.", "代码与 Diff", ct)
	for _, tok := range syntaxThemeRoles {
		add("syntax."+tok.name, tok.name, "语法", ct.Tokens[tok.kind].Color)
	}
	for _, region := range []string{"toolbar", "sidebar", "detail"} {
		add("region."+region, region, "区域", themeRegion(t, region))
	}
	dark := []string{"#76b5c5", "#c9a86a", "#a899d4", "#81b798", "#cf8d9c"}
	light := []string{"#267288", "#946a20", "#6d51a2", "#32794b", "#a3475f"}
	for i := range dark {
		c := dark[i]
		if !t.Dark {
			c = light[i]
		}
		add(fmt.Sprint("graph.", i+1), fmt.Sprint(i+1), "分支图", ui.Hex(c))
	}
	for _, kind := range []string{"branch", "remote", "tag", "tracking", "worktree"} {
		bg, fg := badgeColors(kind)
		if !t.Dark {
			bg, fg = lightBadgeColors(kind)
		}
		add("ref."+kind+".background", kind+" background", "引用", bg)
		add("ref."+kind+".text", kind+" text", "引用", fg)
	}
	extendedThemeDefaults(t, add)
	return colors, roles
}
func validateCustomTheme(t customTheme) error {
	var palette themeedit.Palette
	if builtinTheme(t.Base) {
		palette.Defaults, palette.Roles = themeDefaults(t.Base)
	}
	return themeedit.Validate(t, palette)
}
func (a *App) savedTheme(id string) (customTheme, bool) {
	t, ok := a.prefs.CustomThemes[id]
	if !ok || t.ID != id || !strings.HasPrefix(id, "custom:") || validateCustomTheme(t) != nil {
		return customTheme{}, false
	}
	return t, true
}

func (a *App) themePreviewActive() bool {
	return a.themeEditor.Open && a.themeEditor.Preview && a.themeEditor.Draft.Version == 1 && builtinTheme(a.themeEditor.Draft.Base)
}

// Full validation runs when loading, importing, editing or saving a theme.
func (a *App) customDisplayTheme() (customTheme, bool) {
	id := a.prefs.Theme
	if !strings.HasPrefix(id, "custom:") {
		return customTheme{}, false
	}
	t, ok := a.prefs.CustomThemes[id]
	return t, ok && t.ID == id && t.Version == 1 && builtinTheme(t.Base)
}

func (a *App) displayTheme() *customTheme {
	if a.themePreviewActive() {
		return &a.themeEditor.Draft
	}
	if t, ok := a.customDisplayTheme(); ok {
		// Keep a pointer only for a saved custom theme that is actually in use.
		display := t
		return &display
	}
	return nil
}

// Color reads borrow only the active role map for this call. Do not cache
// it across preview edits, theme switches or in-place updates.
func (a *App) displayColors() map[string]string {
	if a.themePreviewActive() {
		return a.themeEditor.Draft.Colors
	}
	if t, ok := a.customDisplayTheme(); ok {
		return t.Colors
	}
	return nil
}

func (a *App) themeColor(role string, fallback ui.Color) ui.Color {
	raw := a.displayColors()[role]
	if raw != "" {
		if c, err := parseThemeColor(raw); err == nil {
			return c
		}
	}
	return fallback
}

func applyThemeFields(obj any, prefix string, colors map[string]string) {
	v := reflect.ValueOf(obj).Elem()
	typ := v.Type()
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Type() == reflect.TypeOf(ui.Color{}) {
			if c, err := parseThemeColor(colors[prefix+typ.Field(i).Name]); err == nil {
				v.Field(i).Set(reflect.ValueOf(c))
			}
		}
	}
}
func (a *App) refreshTheme() {
	t := a.displayTheme()
	base := a.prefs.Theme
	if t != nil {
		base = t.Base
	}
	if !builtinTheme(base) {
		base = ""
	}
	if a.prefs.Theme == "system" && t == nil {
		base = systemTheme(a.systemDark)
	}
	a.themeBase = appTheme(base)
	value := *a.themeBase
	a.theme = &value
	if t != nil {
		applyThemeFields(a.theme, "ui.", t.Colors)
	}
	a.syncWindowBackground()
}
func (a *App) customCodeTheme(c *ui.Context) *editor.Theme {
	t := baseCodeTheme(c.Theme())
	if spec := a.displayTheme(); spec != nil {
		applyThemeFields(t, "editor.", spec.Colors)
		for _, role := range syntaxThemeRoles {
			t.Tokens[role.kind].Color = a.themeColor("syntax."+role.name, t.Tokens[role.kind].Color)
		}
	}
	return t
}
func (a *App) customThemeRegion(t *ui.Theme, region string) ui.Color {
	return a.themeColor("region."+region, themeRegion(t, region))
}
func (a *App) customThemeList() []customTheme {
	list := []customTheme{}
	for id := range a.prefs.CustomThemes {
		if t, ok := a.savedTheme(id); ok {
			list = append(list, cloneTheme(t))
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name == list[j].Name {
			return list[i].ID < list[j].ID
		}
		return list[i].Name < list[j].Name
	})
	return list
}

type themeSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Base string `json:"base"`
}

func (a *App) themeSummaries(locale string) []themeSummary {
	list := []themeSummary{{"system", localize(locale, "跟随系统"), systemTheme(a.systemDark)}}
	for _, t := range themeChoices {
		list = append(list, themeSummary{t.id, localize(locale, t.label), t.id})
	}
	for _, t := range a.customThemeList() {
		list = append(list, themeSummary{t.ID, t.Name, t.Base})
	}
	return list
}

type themeEditorUI struct {
	themeEditorState
	Dirty         bool        `json:"dirty"`
	Valid         bool        `json:"valid"`
	Roles         []themeRole `json:"roles"`
	VisibleRoles  []string    `json:"visibleRoles"`
	ModifiedRoles []string    `json:"modifiedRoles"`
}

func (a *App) themeEditorSnapshot() themeEditorUI {
	draft := a.themeEditor
	draft.Draft = cloneTheme(draft.Draft)
	defaults, roles := themeDefaults(draft.Draft.Base)
	for i := range roles {
		roles[i].Label = a.localizedThemeRole(roles[i].ID)
	}
	baseline, ok := a.savedTheme(draft.Draft.ID)
	dirty := !ok
	if ok {
		baseline = completeThemeColors(baseline)
		one, _ := json.Marshal(baseline)
		two, _ := json.Marshal(draft.Draft)
		dirty = string(one) != string(two) || draft.Hex != draft.Draft.Colors[draft.Role]
	}
	_, err := parseThemeColor(draft.Hex)
	if a.themeNotice != "" && a.themeNoticeToken == a.draftFormState("theme", "").Token {
		draft.Error = a.themeNotice
	}
	out := themeEditorUI{themeEditorState: draft, Dirty: dirty, Valid: validateCustomTheme(draft.Draft) == nil && err == nil, Roles: roles, VisibleRoles: []string{}, ModifiedRoles: []string{}}
	for _, r := range a.visibleThemeRoles() {
		out.VisibleRoles = append(out.VisibleRoles, r.ID)
	}
	for _, r := range roles {
		if themeColorsDiffer(draft.Draft.Colors[r.ID], defaults[r.ID]) {
			out.ModifiedRoles = append(out.ModifiedRoles, r.ID)
		}
	}
	return out
}
