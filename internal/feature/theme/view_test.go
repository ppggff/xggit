package theme

import (
	"math"
	"strings"
	"testing"

	"xggit/internal/colors"
	"xggit/internal/themeedit"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
)

func (h *fakeHost) window() themeview.Snapshot {
	return h.engine.Window(h, WindowInput{Text: func(key string) string { return "t:" + key }, Dark: true})
}

func (h *fakeHost) action(v themeview.Values, action themeui.Action) themeui.Action {
	action.Scene, action.Token = v.Scene, v.Token
	if action.Source == "" {
		action.Source = "button"
	}
	return action
}

func TestWindowShowsTheDraft(t *testing.T) {
	h, own := withOwn(t)
	h.do(t, "editor", `{"target":"gitweb"}`)
	h.do(t, "edit", `{"role":"ui.Text","color":"#fefefe"}`)
	w := h.window()
	v := w.Values()
	if v.Token != h.engine.token(h) || v.Role != "ui.Text" || v.Hex != "#fefefe" || v.GroupLabel != "t:界面" || v.BaseLabel != "t:"+colors.Label("gitweb") || !v.Open || !v.Preview || !v.CanSave || v.Warning == "" || !v.Safe.Dark || v.Safe.Text != colors.Theme("macos-dark").Text {
		t.Errorf("%+v", v)
	}
	rows := w.Rows()
	if len(rows) == 0 || rows[0].ID != "ui.Background" || strings.Contains(rows[0].Label, "·") {
		t.Error(rows)
	}
	for _, row := range rows {
		if row.Selected != (row.ID == "ui.Text") || row.Modified != (row.ID == "ui.Text") || colors.Hex(row.Color) != row.Hex {
			t.Error(row)
		}
	}
	themes := w.Themes()
	if len(themes) != len(colors.Builtin)+1 || themes[0].ID != "builtin:dark" || themes[len(themes)-1] != (themeview.Choice{ID: own, Label: "Own", Saved: true}) {
		t.Error(themes)
	}
	for _, group := range w.Groups() {
		if group.Selected != (group.ID == "interface") {
			t.Error(group)
		}
	}
	if w.Text("保存并应用") != "t:保存并应用" {
		t.Error("label", w.Text("保存并应用"))
	}

	h.do(t, "filter", `{"query":"status.added"}`)
	w = h.window()
	if w.Values().GroupLabel != "t:所有分组" || !strings.Contains(w.Rows()[0].Label, "·") || w.Groups()[0].Selected {
		t.Error("while searching", w.Values().GroupLabel, w.Rows()[0])
	}
	h.do(t, "draft", `{"fields":[{"name":"hex","value":"#12"}]}`)
	h.files.exporting = true
	if v = h.window().Values(); v.CanSave || v.Error == "" || !v.TransferBusy || v.Busy {
		t.Error("unfinished color", v.CanSave, v.Error)
	}
	h.files.exporting = false
	light := h.engine.Window(h, WindowInput{Text: h.Text, Job: themeview.Job{Busy: true, Identity: "job"}}).Values()
	if light.Safe.Dark || !light.Busy || !light.TransferBusy || light.Job.Identity != "job" {
		t.Error("reading a file", light.Job)
	}
}

func TestControlsBecomeCommands(t *testing.T) {
	h := editing(t, "gitweb")
	h.do(t, "role.select", `{"role":"ui.Text"}`)
	w := h.window()
	v := w.Values()
	for _, c := range []struct {
		action  themeui.Action
		command string
		want    map[string]any
		goes    bool
		focus   bool
	}{
		{themeui.Action{Kind: themeview.Edit, Name: "name", Value: "x"}, "theme.draft", map[string]any{"fields": []Field{{"name", "x"}}}, true, false},
		{themeui.Action{Kind: themeview.Edit, Name: "hex", Value: "x", Role: "ui.Surface"}, "theme.draft", map[string]any{"fields": []Field{{"hex", "x"}}, "role": "ui.Surface"}, true, false},
		{themeui.Action{Kind: themeview.Filter, Name: "query", Value: "x"}, "theme.filter", map[string]any{"query": "x"}, true, false},
		{themeui.Action{Kind: themeview.Filter, Name: "modifiedOnly", Enabled: true}, "theme.filter", map[string]any{"modifiedOnly": true}, true, false},
		{themeui.Action{Kind: themeview.Filter, Name: "current", Value: "ui.Text"}, "theme.filter", map[string]any{"query": "ui.Text", "modifiedOnly": false}, true, false},
		{themeui.Action{Kind: themeview.Group, Value: "icons", Source: "menu"}, "theme.group", map[string]any{"group": "icons"}, false, false},
		{themeui.Action{Kind: themeview.SelectRole, Role: "ui.Surface"}, "theme.role.select", map[string]any{"role": "ui.Surface"}, false, true},
		{themeui.Action{Kind: themeview.MoveRole, Value: "next", Source: "internal"}, "theme.role.move", map[string]any{"direction": "next"}, false, false},
		{themeui.Action{Kind: themeview.SearchSubmit}, "theme.role.select", map[string]any{"role": "ui.Text"}, false, true},
		{themeui.Action{Kind: themeview.Preview, Enabled: true}, "theme.preview", map[string]any{"visible": true}, false, false},
		{themeui.Action{Kind: themeview.Reset}, "theme.reset", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Reset, Role: "ui.Text"}, "theme.reset", map[string]any{"role": "ui.Text"}, false, false},
		{themeui.Action{Kind: themeview.Cancel}, "theme.cancel", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Save}, "theme.save", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Duplicate}, "theme.duplicate", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Duplicate, Value: "ocean"}, "theme.duplicate", map[string]any{"target": "ocean"}, false, false},
		{themeui.Action{Kind: themeview.OpenSaved, Value: "custom:x"}, "theme.editor", map[string]any{"target": "custom:x"}, false, false},
		{themeui.Action{Kind: themeview.Import}, "theme.import", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Export}, "theme.export", map[string]any{}, false, false},
		{themeui.Action{Kind: themeview.Delete, Value: "custom:x"}, "theme.delete", map[string]any{"target": "custom:x"}, false, false},
	} {
		o, ok, err := h.engine.Order(h, w, v.Token, h.action(v, c.action))
		c.want["projectionToken"] = v.Token
		if err != nil || !ok || o.Command != c.command || encoded(t, o.Arguments) != encoded(t, c.want) || o.Continues != c.goes || o.Focus != c.focus {
			t.Error(c.action, o, ok, err)
		}
	}
	if o, ok, err := h.engine.Order(h, w, v.Token, h.action(v, themeui.Action{Kind: themeview.CancelJob})); !ok || err != nil || o.Command != "" {
		t.Error("cancel the job", o, ok, err)
	}
	for _, bad := range []themeui.Action{
		{Kind: themeview.Edit, Name: "id", Value: "x"},
		{Kind: themeview.Edit, Name: "hex", Value: "x", Role: "status.added"},
		{Kind: themeview.Filter, Name: "current", Value: "ui.Surface"},
		{Kind: themeview.Filter, Name: "group"},
		{Kind: themeview.Save, Source: "elsewhere"},
		{Kind: 99},
	} {
		if o, ok, err := h.engine.Order(h, w, v.Token, h.action(v, bad)); err == nil || ok {
			t.Error("accepted", bad, o)
		}
	}
	for _, stale := range []themeui.Action{
		{Kind: themeview.Save, Scene: "other", Token: v.Token, Source: "button"},
		{Kind: themeview.Save, Scene: v.Scene, Token: "other", Source: "button"},
	} {
		if _, ok, err := h.engine.Order(h, w, v.Token, stale); err == nil || ok {
			t.Error("accepted", stale)
		}
	}
	h.do(t, "preview", `{"visible":false}`)
	if _, ok, err := h.engine.Order(h, w, v.Token, h.action(v, themeui.Action{Kind: themeview.Save})); err == nil || ok {
		t.Error("accepted a control of an earlier draft")
	}
	// A draft that only the controls before have changed is expected.
	if _, ok, err := h.engine.Order(h, w, h.engine.token(h), h.action(v, themeui.Action{Kind: themeview.Save})); err != nil || !ok {
		t.Error("refused the next control", err)
	}
	h.do(t, "cancel", `{}`)
	h.do(t, "editor", `{}`)
	if _, _, err := h.engine.Order(h, w, h.engine.token(h), h.action(v, themeui.Action{Kind: themeview.Save})); err == nil {
		t.Error("accepted a control of an earlier editor")
	}
}

func TestSubmittingASearchGoesToWhatItFound(t *testing.T) {
	h := editing(t, "gitweb")
	submit := func() (Order, bool) {
		w := h.window()
		o, ok, err := h.engine.Order(h, w, w.Values().Token, h.action(w.Values(), themeui.Action{Kind: themeview.SearchSubmit}))
		if err != nil {
			t.Fatal(err)
		}
		return o, ok
	}
	h.do(t, "filter", `{"query":"status.added"}`)
	if o, ok := submit(); !ok || o.Arguments["role"] != "status.added" {
		t.Error("first", o)
	}
	h.do(t, "role.select", `{"role":"status.added.selected"}`)
	h.do(t, "filter", `{"query":"status.added"}`)
	if o, ok := submit(); !ok || o.Arguments["role"] != "status.added.selected" {
		t.Error("current", o)
	}
	h.do(t, "filter", `{"query":"nothing like it"}`)
	if o, ok := submit(); ok {
		t.Error("nothing found, but", o)
	}
}

func TestReportBelongsToTheWindowThatWasDrawn(t *testing.T) {
	h := editing(t, "gitweb")
	w := h.window()
	reading := w.Values().Reading
	if err := h.engine.Belongs(h, w, reading); err != nil {
		t.Error(err)
	}
	for _, bad := range []Reading{{X: -1, Version: reading.Version}, {Y: float32(math.Inf(1)), Version: reading.Version}, {X: float32(math.NaN()), Version: reading.Version}, {Version: reading.Version + 1}} {
		if h.engine.Belongs(h, w, bad) == nil {
			t.Error("accepted", bad)
		}
	}
	h.engine.Scrolled(Reading{Y: 10, Version: reading.Version})
	if v := h.window().Values(); v.Reading.Y != 10 || v.Token != w.Values().Token {
		t.Error("scrolled", v.Reading)
	}
	h.do(t, "group", `{"group":"icons"}`)
	if v := h.window().Values(); v.Reading.Y != 0 || v.Reading.Version == reading.Version {
		t.Error("another group starts at its top", v.Reading)
	}
	if h.engine.Belongs(h, w, reading) == nil {
		t.Error("accepted an earlier drawing")
	}
	w = h.window()
	h.do(t, "edit", `{"name":"x"}`)
	if h.engine.Belongs(h, w, w.Values().Reading) == nil {
		t.Error("accepted the drawing of an earlier draft")
	}
	w = h.window()
	h.engine.Restore(h.engine.Saved(h))
	if h.engine.Belongs(h, w, h.window().Values().Reading) == nil {
		t.Error("accepted the drawing of an earlier position")
	}
	for name, end := range map[string]func(*fakeHost){
		"closed":  func(h *fakeHost) { h.do(t, "cancel", `{}`) },
		"closing": func(h *fakeHost) { h.Closes = true },
		"run":     func(h *fakeHost) { h.run = "next run" },
	} {
		h := editing(t, "gitweb")
		w := h.window()
		end(h)
		if h.engine.Belongs(h, w, w.Values().Reading) == nil {
			t.Error("accepted after", name)
		}
	}
}

func TestRefusalIsShownUntilTheDraftChanges(t *testing.T) {
	h := editing(t, "gitweb")
	h.engine.Refused(h, "disk full")
	if h.window().Values().Error != "disk full" || h.engine.Report(h).Error != "disk full" {
		t.Error("not shown", h.window().Values().Error)
	}
	h.do(t, "edit", `{"name":"x"}`)
	if h.window().Values().Error != "t:" && h.window().Values().Error != "" {
		t.Error("shown for another draft", h.window().Values().Error)
	}
	h.engine.Refused(h, "again")
	h.engine.Refused(h, "")
	if e := h.engine.Report(h).Error; e != "" {
		t.Error("kept", e)
	}
	h.engine.Refused(h, "again")
	h.engine.Focus()
	if v := h.window().Values(); v.FocusHex != 1 {
		t.Error("the cursor is not asked for", v.FocusHex)
	}
	before := h.engine.State
	h.do(t, "duplicate", `{"target":"ocean"}`)
	if s := h.engine.State; s.refusal != (refusal{}) || before.focus != 1 || s.focus != 0 || s.session != before.session+1 {
		t.Error("another theme keeps", s.refusal, s.focus)
	}
}

func TestFieldsStartAnewForAnotherThemeAndColor(t *testing.T) {
	h, own := withOwn(t)
	h.do(t, "editor", encoded(t, map[string]any{"target": own}))
	fields := func() (name, hex string) {
		return h.engine.State.Field("run", "theme/name"), h.engine.State.Field("run", "theme/hex")
	}
	name, hex := fields()
	h.do(t, "draft", `{"fields":[{"name":"name","value":"x"},{"name":"hex","value":"#111111"}]}`)
	if n, x := fields(); n != name || x != hex {
		t.Error("typing starts anew")
	}
	h.do(t, "role.select", `{"role":"ui.Text"}`)
	if n, x := fields(); n != name || x == hex {
		t.Error("another color", n == name, x == hex)
	}
	h.do(t, "role.select", `{"role":"ui.Background"}`)
	if _, x := fields(); x == hex {
		t.Error("the color of a role that is chosen again goes on")
	}
	session := h.engine.State.session
	h.do(t, "duplicate", `{}`)
	if n, _ := fields(); n == name || h.engine.State.session != session+1 {
		t.Error("the name of another theme goes on")
	}
}

func TestListHasEveryThemeThatCanBeChosen(t *testing.T) {
	h, own := withOwn(t)
	h.settings.own["custom:a"] = themeedit.Definition{Version: 1, ID: "custom:a", Name: "Alpha", Base: "gitweb"}
	for _, id := range []string{"custom:2", "custom:1", "custom:4", "custom:3"} {
		h.settings.own[id] = themeedit.Definition{Version: 1, ID: id, Name: "Same", Base: "gitweb"}
	}
	h.settings.own["custom:bad"] = themeedit.Definition{Version: 1, ID: "custom:bad", Name: "Bad", Base: "missing"}
	list := List(&h.settings, func(key string) string { return "t:" + key })
	if len(list) != len(colors.Builtin)+7 || list[0] != (Listed{"system", "t:跟随系统", "macos-light"}) || list[1] != (Listed{colors.Builtin[0].ID, "t:" + colors.Builtin[0].Label, colors.Builtin[0].ID}) {
		t.Error(list)
	}
	if rest := list[len(list)-6:]; rest[0] != (Listed{"custom:a", "Alpha", "gitweb"}) || rest[1] != (Listed{own, "Own", "ocean"}) || rest[2].ID != "custom:1" || rest[3].ID != "custom:2" || rest[4].ID != "custom:3" || rest[5].ID != "custom:4" {
		t.Error(rest)
	}
}
