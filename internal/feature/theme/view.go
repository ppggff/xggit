package theme

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"xggit/internal/colors"
	"xggit/internal/themeedit"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
)

// WindowInput is what the application knows about the window.
type WindowInput struct {
	Text func(string) string // in the language that is drawn
	Dark bool                // the theme behind the window
	Job  themeview.Job       // choosing a file
}

// Inputs are the text fields of the window.
var Inputs = []string{"theme/name", "theme/query", "theme/hex"}

var phrases = []string{"筛选外", "显示此项", "显示当前颜色", "主题编辑器", "主题", "更多", "复制主题", "导入", "导出", "删除主题", "主题名称", "基于", "实时预览", "颜色分组", "搜索颜色", "清除", "仅已修改", "相对基础主题已修改", "没有匹配的颜色", "颜色值", "还原颜色", "全部还原", "取消", "保存并应用"}

func (c *Engine) scene(h Host) string {
	return fmt.Sprintf("%s:theme:%d", h.Run(), c.State.session)
}

// Window is what the editor shows. Its own controls keep a built-in palette, so
// that they can be read whatever the draft says.
func (c *Engine) Window(h Host, in WindowInput) themeview.Snapshot {
	e, t := c.State.editor, in.Text
	name := "macos-dark"
	if !in.Dark {
		name = "macos-light"
	}
	safe := colors.Theme(name)
	controls := colors.New(name, nil)
	searching := strings.TrimSpace(e.Query) != ""
	v := themeview.Values{
		Scene: c.scene(h), Token: c.token(h), Name: e.Draft.Name, Query: e.Query, Hex: e.Hex,
		NameLifetime: c.State.Field(h.Run(), "theme/name"), QueryLifetime: c.State.Field(h.Run(), "theme/query"), HexLifetime: c.State.Field(h.Run(), "theme/hex"),
		Role: e.Role, RoleLabel: colors.RoleLabel(e.Role, h.Text), GroupLabel: t(e.Group), BaseLabel: t(colors.Label(e.Draft.Base)), Error: t(e.Error), DraftID: e.Draft.ID,
		Open: e.Open, Preview: e.Preview, ModifiedOnly: e.ModifiedOnly, Busy: in.Job.Busy, TransferBusy: in.Job.Busy || h.Files().Exporting(), CanSave: savable(e),
		FocusHex: c.State.focus, Reading: h.Reading(c.State.reading), Job: in.Job,
		Safe:          themeview.Palette{Dark: safe.Dark, Background: safe.Background, Surface: safe.Surface, SurfaceHover: safe.SurfaceHover, SurfacePressed: safe.SurfacePressed, Border: safe.Border, Text: safe.Text, TextMuted: safe.TextMuted, Accent: safe.Accent, AccentHover: safe.AccentHover, AccentPressed: safe.AccentPressed, AccentText: safe.AccentText, Focus: safe.Focus, Selection: safe.Selection, Radius: safe.Radius, Spacing: safe.Spacing, FontSize: safe.FontSize},
		MenuDecorated: controls.Decorated("action.border"), MenuBorder: controls.Widget("action.border"),
		InputDecorated: controls.Decorated("input.border"), InputBorder: controls.Widget("input.border"),
	}
	v.Warning, v.SampleText, v.SampleBackground = colors.Contrast(e.Draft, t)
	if searching {
		v.GroupLabel = t("所有分组")
	}
	if reason := c.refused(h); reason != "" {
		v.Error = reason
	}
	labels := map[string]string{}
	for _, key := range phrases {
		labels[key] = t(key)
	}
	return themeview.New(v, c.rows(h, searching), choices(h, t), groups(e, searching, t), labels)
}

func (c *Engine) rows(h Host, searching bool) []themeview.Row {
	e := c.State.editor
	defaults, _ := colors.Defaults(e.Draft.Base)
	rows := []themeview.Row{}
	for _, role := range c.visible(h) {
		label := colors.RoleLabel(role.ID, h.Text)
		if !searching { // the group already names what comes first
			_, label, _ = strings.Cut(label, " · ")
		}
		hex := e.Draft.Colors[role.ID]
		color, _ := colors.Parse(hex)
		rows = append(rows, themeview.Row{ID: role.ID, Label: label, Hex: hex, Color: color, Modified: themeedit.ColorsDiffer(hex, defaults[role.ID]), Selected: e.Role == role.ID})
	}
	return rows
}

func choices(h Host, t func(string) string) []themeview.Choice {
	var list []themeview.Choice
	for _, choice := range colors.Builtin {
		id := choice.ID
		if id == "" {
			id = "builtin:dark"
		}
		list = append(list, themeview.Choice{ID: id, Label: t(choice.Label)})
	}
	for _, own := range usable(h.Settings().Own()) {
		list = append(list, themeview.Choice{ID: own.ID, Label: own.Name, Saved: true})
	}
	return list
}

func groups(e themeedit.State, searching bool, t func(string) string) []themeview.Choice {
	var list []themeview.Choice
	for _, group := range colors.Groups {
		list = append(list, themeview.Choice{ID: group.ID, Label: t(group.Label), Selected: !searching && e.Group == group.Label})
	}
	return list
}

// Order is the command that a control of the window asks for.
type Order struct {
	Command   string // "" cancels the job of the window
	Arguments map[string]any
	Continues bool // later controls of the same drawing still count
	Focus     bool // the color field, once the command is done
}

// Belongs reports why what was drawn does not fit the editor any more.
func (c *Engine) Belongs(h Host, frame themeview.Snapshot, reading Reading) error {
	v := frame.Values()
	if h.Closing() || c.token(h) != v.Token || c.State.reading.Version != v.Reading.Version {
		return fmt.Errorf("主题编辑会话已变化")
	}
	if reading.Version != c.State.reading.Version || !position(reading.X) || !position(reading.Y) {
		return fmt.Errorf("无效主题阅读位置")
	}
	return nil
}

func position(v float32) bool { return v >= 0 && !math.IsInf(float64(v), 0) }

// Scrolled keeps how far the list has been scrolled.
func (c *Engine) Scrolled(reading Reading) { c.State.reading = reading }

// Focus puts the cursor into the color field.
func (c *Engine) Focus() { c.State.focus++ }

// Refused shows why a control did nothing, or nothing after it did.
func (c *Engine) Refused(h Host, reason string) {
	c.State.refusal = refusal{}
	if reason != "" {
		c.State.refusal = refusal{reason, c.token(h)}
	}
}

// Order reads one control. The draft may have changed since it was drawn, but
// only by the controls before it, which leave it at the expected token.
func (c *Engine) Order(h Host, frame themeview.Snapshot, expected string, action themeui.Action) (Order, bool, error) {
	v := frame.Values()
	if action.Scene != v.Scene || action.Token != v.Token || c.scene(h) != v.Scene || c.token(h) != expected {
		return Order{}, false, fmt.Errorf("主题事件已失效")
	}
	if !slices.Contains([]string{"button", "menu", "internal"}, action.Source) {
		return Order{}, false, fmt.Errorf("未知主题事件来源")
	}
	o := Order{Arguments: map[string]any{}}
	put := func(command, name string, value any) {
		o.Command = command
		if name != "" {
			o.Arguments[name] = value
		}
	}
	switch action.Kind {
	case themeview.Edit:
		if !slices.Contains(Fields, action.Name) {
			return Order{}, false, fmt.Errorf("未知主题字段")
		}
		put("theme.draft", "fields", []Field{{action.Name, action.Value}})
		if action.Role != "" {
			if !slices.ContainsFunc(frame.Rows(), func(r themeview.Row) bool { return r.ID == action.Role }) {
				return Order{}, false, fmt.Errorf("主题颜色目标已失效")
			}
			o.Arguments["role"] = action.Role
		}
		o.Continues = true
	case themeview.Filter:
		switch {
		case action.Name == "current" && action.Value == v.Role && v.Role != "":
			put("theme.filter", "query", v.Role)
			o.Arguments["modifiedOnly"] = false
		case action.Name == "query":
			put("theme.filter", "query", action.Value)
		case action.Name == "modifiedOnly":
			put("theme.filter", "modifiedOnly", action.Enabled)
		default:
			return Order{}, false, fmt.Errorf("未知主题筛选")
		}
		o.Continues = true
	case themeview.Group:
		put("theme.group", "group", action.Value)
	case themeview.SelectRole:
		put("theme.role.select", "role", action.Role)
		o.Focus = true
	case themeview.MoveRole:
		put("theme.role.move", "direction", action.Value)
	case themeview.SearchSubmit:
		role, ok := c.found(h)
		if !ok {
			return Order{}, false, nil
		}
		put("theme.role.select", "role", role)
		o.Focus = true
	case themeview.Preview:
		put("theme.preview", "visible", action.Enabled)
	case themeview.Reset:
		put("theme.reset", "", nil)
		if action.Role != "" {
			o.Arguments["role"] = action.Role
		}
	case themeview.Cancel:
		put("theme.cancel", "", nil)
	case themeview.Save:
		put("theme.save", "", nil)
	case themeview.Duplicate:
		put("theme.duplicate", "", nil)
		if action.Value != "" {
			o.Arguments["target"] = action.Value
		}
	case themeview.OpenSaved:
		put("theme.editor", "target", action.Value)
	case themeview.Import:
		put("theme.import", "", nil)
	case themeview.Export:
		put("theme.export", "", nil)
	case themeview.Delete:
		put("theme.delete", "target", action.Value)
	case themeview.CancelJob:
		return Order{}, true, nil
	default:
		return Order{}, false, fmt.Errorf("未知主题语义事件")
	}
	o.Arguments["projectionToken"] = expected
	return o, true, nil
}

// found is the role that a search goes to: the one that is edited, if it is
// shown, or the first.
func (c *Engine) found(h Host) (string, bool) {
	roles := c.visible(h)
	if len(roles) == 0 {
		return "", false
	}
	if slices.ContainsFunc(roles, func(r themeedit.Role) bool { return r.ID == c.State.editor.Role }) {
		return c.State.editor.Role, true
	}
	return roles[0].ID, true
}

// Listed is a theme that can be chosen.
type Listed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Base string `json:"base"`
}

// List is every theme that can be chosen, in menu order.
func List(settings Settings, text func(string) string) []Listed {
	list := []Listed{{"system", text("跟随系统"), settings.System()}}
	for _, t := range colors.Builtin {
		list = append(list, Listed{t.ID, text(t.Label), t.ID})
	}
	for _, t := range usable(settings.Own()) {
		list = append(list, Listed{t.ID, t.Name, t.Base})
	}
	return list
}

// usable are the user's themes that can be used, by name.
func usable(themes map[string]themeedit.Definition) []themeedit.Definition {
	var list []themeedit.Definition
	for id := range themes {
		if t, ok := Own(themes, id); ok {
			list = append(list, t)
		}
	}
	slices.SortFunc(list, func(a, b themeedit.Definition) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return list
}
