package theme

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/themeedit"
)

func stateChange(t *testing.T, h *fakeHost, id, arguments string) (before, after Summary) {
	t.Helper()
	e := h.do(t, id, arguments)
	featuretest.ExpectKinds(t, e, "theme.state.applied")
	effect := featuretest.Effects(e)[0]
	before, after = *EditorFact.In(effect.Before), *EditorFact.In(effect.After)
	if target := EditorFact.In(*e.Result.Target); target == nil || *target != after {
		t.Error("the target is not the outcome", target, after)
	}
	return before, after
}

func TestEditingATheme(t *testing.T) {
	h := newHost()
	h.settings.own = map[string]themeedit.Definition{}
	before, after := stateChange(t, h, "editor", `{"target":"accent-dark"}`)
	if before.Open || !after.Open || !after.Preview || after.Role != "ui.Background" || after.Revision != 1 || after.Applied != "gitweb" || after.Colors < 100 || after.Color != colors.Hex(colors.Theme("accent-dark").Background) || after.SettingsKey != "form gitweb" {
		t.Error("opened", before, after)
	}
	if h.repaints != 1 {
		t.Error("painted", h.repaints)
	}
	_, after = stateChange(t, h, "edit", `{"name":"Mine","role":"ui.Text","color":"#AABBCC"}`)
	if e := h.engine.State.editor; e.Draft.Name != "Mine" || e.Draft.Colors["ui.Text"] != "#aabbcc" || e.Role != "ui.Text" || after.Color != "#aabbcc" || after.Role != "ui.Text" || h.settings.writes != 0 {
		t.Error("edited", e.Draft.Name, e.Role, after)
	}
	h.do(t, "preview", `{"visible":false}`)
	if h.engine.State.Previewing() {
		t.Error("still previews")
	}
	e := h.do(t, "preview", `{"visible":false}`)
	if featuretest.ExpectKinds(t, e); h.engine.State.revision != 3 {
		t.Error("nothing changed, but", h.engine.State.revision)
	}

	_, after = stateChange(t, h, "save", `{}`)
	id := h.settings.chosen
	if saved := h.settings.own[id]; !strings.HasPrefix(id, "custom:") || saved.ID != id || saved.Name != "Mine" || saved.Colors["ui.Text"] != "#aabbcc" || after.Open || after.Applied != id || after.Themes != 1 || h.engine.State.Open() || h.settings.writes != 1 {
		t.Error("saved", id, after)
	}

	h.do(t, "editor", `{}`)
	if h.engine.State.editor.Draft.ID != id || h.engine.Report(h).Dirty {
		t.Error("opened another theme", h.engine.State.editor.Draft.ID)
	}
	h.do(t, "edit", `{"role":"ui.Text","color":"#000000"}`)
	if !h.engine.Report(h).Dirty {
		t.Error("an edit is not dirty")
	}
	h.do(t, "reset", `{"role":"ui.Text"}`)
	if h.engine.State.editor.Draft.Colors["ui.Text"] != colors.Hex(colors.Theme("accent-dark").Text) {
		t.Error("reset to", h.engine.State.editor.Draft.Colors["ui.Text"])
	}
	h.do(t, "cancel", `{}`)
	if h.engine.State.Open() || h.settings.own[id].Colors["ui.Text"] != "#aabbcc" {
		t.Error("canceled", h.settings.own[id].Colors["ui.Text"])
	}
	h.do(t, "delete", fmt.Sprintf(`{"target":%q}`, id))
	if len(h.settings.own) != 0 || h.settings.chosen != "accent-dark" {
		t.Error("deleted", h.settings.chosen, h.settings.own)
	}
}

func TestChoosingAThemeWithoutTheEditor(t *testing.T) {
	h, own := withOwn(t)
	for _, id := range []string{"select", "apply"} {
		h.do(t, id, fmt.Sprintf(`{"target":%q}`, own))
		if h.settings.chosen != own {
			t.Error(id, h.settings.chosen)
		}
		h.do(t, id, `{"target":"ocean"}`)
		if h.settings.chosen != "ocean" || h.engine.State.Open() {
			t.Error(id, h.settings.chosen)
		}
		h.refuses(t, id, `{"target":"missing"}`, "")
	}
	if h.settings.writes != 4 {
		t.Error("written", h.settings.writes)
	}
}

func TestFollowingTheSystemIsEditedAsTheThemeShown(t *testing.T) {
	for _, id := range []string{"editor", "duplicate"} {
		h := newHost()
		h.do(t, id, `{"target":"system"}`)
		if base := h.engine.State.editor.Draft.Base; base != "macos-light" {
			t.Error(id, base)
		}
	}
}

func TestBrowsingRoles(t *testing.T) {
	h := editing(t, "accent-dark")
	for _, query := range []string{"文件状态 新增", "status.added", "en:文件状态 en:新增"} {
		h.do(t, "filter", encoded(t, map[string]any{"query": query}))
		if roles := h.engine.Report(h).VisibleRoles; len(roles) != 2 || roles[0] != "status.added" {
			t.Error(query, roles)
		}
	}
	if h.engine.State.editor.Role != "ui.Background" {
		t.Error("searching chose", h.engine.State.editor.Role)
	}
	session := h.engine.State.role
	h.do(t, "role.move", `{"direction":"next"}`)
	h.do(t, "role.move", `{"direction":"next"}`)
	h.do(t, "role.move", `{"direction":"previous"}`)
	if h.engine.State.editor.Role != "status.added" || h.engine.State.role != session+3 {
		t.Error("moved to", h.engine.State.editor.Role, h.engine.State.role)
	}
	h.do(t, "edit", `{"role":"status.added","color":"#123456"}`)
	h.do(t, "filter", `{"query":"","modifiedOnly":true}`)
	if r := h.engine.Report(h); !slices.Equal(r.VisibleRoles, []string{"status.added"}) || !slices.Equal(r.ModifiedRoles, []string{"status.added"}) {
		t.Error(r.VisibleRoles, r.ModifiedRoles)
	}
	h.do(t, "filter", `{"query":"x"}`)
	if !h.engine.State.editor.ModifiedOnly {
		t.Error("a search changed the other filter")
	}
	h.do(t, "group", `{"group":"icons"}`)
	if e := h.engine.State.editor; e.Group != "图标" || e.Query != "" {
		t.Error("group", e.Group, e.Query)
	}
	h.do(t, "role.select", `{"role":"ui.Text"}`)
	if e := h.engine.State.editor; e.Role != "ui.Text" || e.Hex != e.Draft.Colors["ui.Text"] {
		t.Error("selected", e.Role, e.Hex)
	}
	h.refuses(t, "role.select", `{"role":"bad"}`, "")
	h.refuses(t, "group", `{"group":"bad"}`, "")
	h.refuses(t, "preview", `{}`, "请提供预览状态")
}

func TestSettingsWindowGivesWayAndComesBack(t *testing.T) {
	h := newHost()
	h.settings.form = Form{Open: true, Session: 4, Theme: "gitweb"}
	before, after := stateChange(t, h, "editor", `{}`)
	if h.settings.form != (Form{false, 5, "gitweb"}) || !h.engine.State.Returns() || !before.SettingsVisible || after.SettingsVisible || after.SettingsSession != 5 {
		t.Error("opened", h.settings.form, before, after)
	}
	h.do(t, "cancel", `{}`)
	if h.settings.form != (Form{true, 6, "gitweb"}) || h.engine.State.Returns() {
		t.Error("canceled", h.settings.form)
	}
	h.do(t, "editor", `{"target":"ocean"}`)
	_, after = stateChange(t, h, "save", `{}`)
	if h.settings.form != (Form{true, 8, h.settings.chosen}) || after.SettingsKey != "form "+h.settings.chosen {
		t.Error("saved", h.settings.form, after.SettingsKey)
	}
}

func TestCommandsWaitForWhatIsUnderWay(t *testing.T) {
	h := newHost()
	for _, id := range []string{"filter", "group", "edit", "reset", "save", "cancel"} {
		arguments := map[string]string{"group": `{"group":"icons"}`, "edit": `{"name":"x"}`, "filter": `{"query":"x"}`}[id]
		if arguments == "" {
			arguments = `{}`
		}
		h.refuses(t, id, arguments, "请先打开主题编辑器")
	}
	h.refuses(t, "draft", `{"fields":[{"name":"name","value":"x"}]}`, "请先打开可编辑的主题")
	h.settings.verifying = true
	h.refuses(t, "editor", `{}`, "请等待设置探测完成")
	h.refuses(t, "duplicate", `{}`, "请等待设置探测完成")
	h.refuses(t, "import", `{"path":"/x"}`, "请等待设置探测完成")
	h.settings.verifying = false
	h.do(t, "editor", `{}`)
	h.files.slot.Busy = true
	h.refuses(t, "edit", `{"name":"x"}`, "请等待文件选择结束")
	h.refuses(t, "select", `{"target":"ocean"}`, "请等待文件选择结束")
	h.refuses(t, "draft", `{"fields":[{"name":"name","value":"x"}]}`, "请先打开可编辑的主题")
	h.refuses(t, "import", `{"path":"/x"}`, "请等待文件对话框结束")
	h.refuses(t, "export", `{"path":"/x"}`, "请等待文件对话框结束")
	h.do(t, "cancel", `{}`)
	h.files.slot.Busy, h.files.exporting = false, true
	h.refuses(t, "import", `{"path":"/x"}`, "请等待文件对话框结束")
	h.do(t, "editor", `{}`)
	questions := map[string]string{"theme.draft": "", "theme.edit": "", "theme.export": "请等待文件对话框结束"}
	for command, want := range questions {
		if got := unavailable(h, feature.Question{Command: command}); got != want {
			t.Error(command, got)
		}
	}
	h.do(t, "cancel", `{}`)
	if got := unavailable(h, feature.Question{Command: "theme.draft"}); got != "请先打开主题编辑器" {
		t.Error("draft", got)
	}
}

func TestTokenIsOfOneDraftOfOneRun(t *testing.T) {
	h := editing(t, "gitweb")
	_, old, key := h.engine.Draft(h)
	h.do(t, "cancel", `{}`)
	h.do(t, "editor", `{"target":"gitweb"}`)
	if _, token, same := h.engine.Draft(h); token == old || same != key {
		t.Error("a new editor has the token of the last one, or another key")
	}
	for _, id := range []string{"preview", "edit", "filter", "role.select", "role.move", "group", "editor", "duplicate", "save", "cancel", "reset", "select", "apply", "delete", "import", "export"} {
		arguments := map[string]any{"projectionToken": old}
		if id == "preview" {
			arguments["visible"] = true
		}
		h.refuses(t, id, encoded(t, arguments), "主题草稿已变化，请重新查询")
	}
	h.refuses(t, "draft", fmt.Sprintf(`{"fields":[{"name":"name","value":"x"}],"projectionToken":%q}`, old), "草稿已变化，请重新查询")
	_, token, _ := h.engine.Draft(h)
	h.do(t, "draft", fmt.Sprintf(`{"fields":[{"name":"name","value":"x"}],"projectionToken":%q}`, token))
	_, token, _ = h.engine.Draft(h)
	h.run = "next run"
	h.refuses(t, "preview", fmt.Sprintf(`{"visible":false,"projectionToken":%q}`, token), "主题草稿已变化")
}

func TestPreparedChangeEndsWithWhatItStartedFrom(t *testing.T) {
	for name, meanwhile := range map[string]func(*fakeHost){
		"draft":    func(h *fakeHost) { h.engine.State.editor.Hex = "#12" },
		"retyped":  func(h *fakeHost) { h.engine.State.revision++ },
		"settings": func(h *fakeHost) { h.settings.key = "another font" },
		"form":     func(h *fakeHost) { h.settings.form.Session++ },
		"dialog":   func(h *fakeHost) { h.files.slot.Busy = true },
		"file":     func(h *fakeHost) { h.files.slot.Seq++ },
		"run":      func(h *fakeHost) { h.run = "next run" },
		"closing":  func(h *fakeHost) { h.Closes = true },
	} {
		h := editing(t, "gitweb")
		v, err := h.commands().Prepare("theme.save", `{}`)
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "theme.save", v)
		meanwhile(h)
		if err := v.Apply(h, e); !errors.Is(err, errChanged) || h.settings.writes != 0 || !h.engine.State.Open() || len(featuretest.Effects(e)) != 0 {
			t.Error(name, err, h.settings.writes)
		}
	}
	h := editing(t, "gitweb")
	v, _ := h.commands().Prepare("theme.save", `{}`)
	e := h.commands().Start(t, "theme.save", v)
	e.Kernel.Cancel("canceled", "test")
	if err := v.Apply(h, e); err == nil || h.settings.writes != 0 {
		t.Error("a canceled command saved", err)
	}
	v, _ = h.commands().Prepare("theme.edit", `{"name":"x"}`)
	h.commands().Start(t, "theme.edit", v).Kernel.Cancel("canceled", "test")
	w, _ := h.commands().Prepare("theme.draft", `{"fields":[{"name":"name","value":"x"}]}`)
	h.commands().Start(t, "theme.draft", w).Kernel.Cancel("canceled", "test")
	if v.(*change).next.state.Open() || w.(*typing).next.Open {
		t.Error("an ended command keeps its draft")
	}
}

func TestThemeThatCannotBeSavedStaysInTheEditor(t *testing.T) {
	h := editing(t, "gitweb")
	h.do(t, "edit", `{"name":"Kept"}`)
	h.settings.refuses = errors.New("disk full")
	v, err := h.commands().Prepare("theme.save", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.commands().Start(t, "theme.save", v)
	if err := v.Apply(h, e); err == nil || err.Error() != "保存主题失败：disk full" || h.settings.chosen != "gitweb" || h.engine.State.editor.Draft.Name != "Kept" || len(featuretest.Effects(e)) != 0 {
		t.Error(err, h.settings.chosen)
	}
	h.settings.refuses = nil
	h.do(t, "draft", `{"fields":[{"name":"hex","value":"#12"}]}`)
	h.refuses(t, "save", `{}`, "")
}

func TestTypingKeepsWhatIsNotAColorYet(t *testing.T) {
	h := editing(t, "gitweb")
	original := h.engine.State.editor.Draft.Colors["ui.Background"]
	before := h.engine.State
	e := h.do(t, "draft", `{"fields":[{"name":"name","value":""},{"name":"hex","value":"#12"}]}`)
	featuretest.ExpectKinds(t, e, "theme.draft.applied")
	if s := h.engine.State.editor; s.Draft.Name != "" || s.Hex != "#12" || s.Error == "" || s.Draft.Colors["ui.Background"] != original {
		t.Error("typed", s.Hex, s.Error, s.Draft.Colors["ui.Background"])
	}
	effect := featuretest.Effects(e)[0]
	was, is := feature.PanelFact.In(effect.Before), feature.PanelFact.In(effect.After)
	if was.Panel != "theme" || !was.Visible || was.Key != cmdkernel.Key(before.editor) || is.Key != cmdkernel.Key(h.engine.State.editor) || *feature.PanelFact.In(*e.Result.Target) != *is {
		t.Error("receipt", was, is)
	}
	if h.engine.Report(h).Valid {
		t.Error("an unfinished color can be saved")
	}
	h.do(t, "draft", `{"role":"ui.Text","fields":[{"name":"hex","value":"#AABBCC"}]}`)
	if s := h.engine.State.editor; s.Role != "ui.Text" || s.Hex != "#AABBCC" || s.Draft.Colors["ui.Text"] != "#aabbcc" || s.Error != "" || h.engine.State.role != before.role+1 || h.engine.State.session != before.session {
		t.Error("typed for another role", s.Role, s.Hex)
	}
	if before.editor.Draft.Name == "" || before.editor.Draft.Colors["ui.Text"] == "#aabbcc" {
		t.Error("wrote to the state before")
	}
	repaints := h.repaints
	h.do(t, "draft", `{"role":"status.added","fields":[{"name":"hex","value":"#101010"}]}`)
	if h.engine.State.editor.Group != "文件状态" || h.repaints != repaints+1 {
		t.Error("typed for another group", h.engine.State.editor.Group, h.repaints-repaints)
	}
	h.do(t, "draft", `{"role":"ui.Text","fields":[{"name":"hex","value":"#AABBCC"}]}`)
	repaints = h.repaints
	featuretest.ExpectKinds(t, h.do(t, "draft", `{"fields":[{"name":"hex","value":"#AABBCC"}]}`))
	if h.repaints != repaints {
		t.Error("painted without a change")
	}
	for arguments, reason := range map[string]string{
		`{"fields":[]}`: "请提供有效的表单草稿",
		`{"fields":[{"name":"name","value":"a"},{"name":"bogus","value":"b"}]}`:                           "未知或重复的草稿字段：bogus",
		`{"fields":[{"name":"name","value":"a"},{"name":"name","value":"b"}]}`:                            "未知或重复的草稿字段：name",
		`{"role":"missing","fields":[{"name":"hex","value":"#aabbcc"}]}`:                                  "颜色角色需要对应的颜色草稿",
		`{"role":"ui.Text","fields":[{"name":"name","value":"a"}]}`:                                       "颜色角色需要对应的颜色草稿",
		`{"fields":[{"name":"name","value":"a"},{"name":"hex","value":"b"},{"name":"name","value":"c"}]}`: "请提供有效的表单草稿",
	} {
		h.refuses(t, "draft", arguments, reason)
	}
}

func TestPaletteIsOfTheDraftOrTheChosenTheme(t *testing.T) {
	h, own := withOwn(t)
	text := func() ui.Color { return h.engine.State.Palette(&h.settings).Theme().Text }
	theme := func(name string) ui.Color { return colors.Theme(name).Text }
	if text() != theme("gitweb") {
		t.Error("chosen")
	}
	h.settings.chosen = "system"
	if h.engine.State.Palette(&h.settings).Theme().Dark {
		t.Error("the system is light")
	}
	h.settings.chosen = own
	if text() != ui.Hex("#eeeeee") {
		t.Error("own")
	}
	h.do(t, "editor", `{}`)
	h.do(t, "edit", `{"role":"ui.Text","color":"#dddddd"}`)
	if text() != ui.Hex("#dddddd") {
		t.Error("draft")
	}
	h.do(t, "preview", `{"visible":false}`)
	if text() != ui.Hex("#eeeeee") {
		t.Error("draft that is not previewed")
	}
	h.do(t, "cancel", `{}`)
	saved := h.settings.own[own]
	for name, spoil := range map[string]func(*themeedit.Definition){
		"id":      func(d *themeedit.Definition) { d.ID = "custom:other" },
		"version": func(d *themeedit.Definition) { d.Version = 2 },
		"base":    func(d *themeedit.Definition) { d.Base = "missing" },
	} {
		bad := themeedit.Clone(saved)
		spoil(&bad)
		h.settings.own = map[string]themeedit.Definition{own: bad}
		if text() != theme("") {
			t.Error("used a theme with another", name)
		}
		if _, ok := Own(h.settings.own, own); ok {
			t.Error("can edit a theme with another", name)
		}
	}
	// A theme with a color that cannot be read still shows its others.
	bad := themeedit.Clone(saved)
	bad.Colors["ui.Surface"] = "red"
	h.settings.own = map[string]themeedit.Definition{own: bad}
	if p := h.engine.State.Palette(&h.settings).Theme(); p.Text != ui.Hex("#eeeeee") || p.Surface != colors.Theme("ocean").Surface {
		t.Error("lost its readable colors")
	}
}

func TestRestoredEditorIsWhatWasSaved(t *testing.T) {
	h, own := withOwn(t)
	h.do(t, "editor", fmt.Sprintf(`{"target":%q}`, own))
	h.do(t, "draft", `{"fields":[{"name":"hex","value":"#12"}]}`)
	h.engine.Scrolled(Reading{X: 1, Y: 20, Version: h.engine.State.reading.Version})
	h.reading = &Reading{X: 1, Y: 30, Version: h.engine.State.reading.Version}
	saved := h.engine.Saved(h)
	if saved.X != 1 || saved.Y != 30 || saved.Editor.Hex != "#12" {
		t.Error("saved", saved.X, saved.Y, saved.Editor.Hex)
	}
	next := newHost()
	next.engine.State = next.engine.State.with(themeedit.State{}, true)
	next.engine.Refused(next, "refused")
	next.engine.Focus()
	was := next.engine.State
	next.engine.Restore(saved)
	s := next.engine.State
	if cmdkernel.Key(s.editor) != cmdkernel.Key(saved.Editor) || s.reading.Y != 30 || s.reading.Version != was.reading.Version+1 || s.session != was.session+1 || s.revision != was.revision || s.focus != 0 || s.refusal != (refusal{}) {
		t.Error("restored", s.reading, s.session, s.revision)
	}
	next.engine.Restore(Saved{Editor: themeedit.State{ReturnSettings: true}})
	if next.engine.State.Returns() {
		t.Error("a closed editor brings the settings back")
	}
	// A draft from before a role existed gets it, and keeps the unfinished text.
	saved.Editor.Draft = themeedit.Definition{Version: 1, Base: "gitweb", Colors: map[string]string{"ui.TextMuted": "#222222"}}
	next.engine.Restore(saved)
	if e := next.engine.State.editor; e.Draft.Colors["icon.file"] != "#222222" || e.Hex != "#12" || len(saved.Editor.Draft.Colors) != 1 {
		t.Error("older draft", e.Draft.Colors["icon.file"], e.Hex)
	}
}

func TestSavedThemesAreNeverWrittenTo(t *testing.T) {
	h, own := withOwn(t)
	saved, before := h.settings.own, cloned(h.settings.own)
	h.do(t, "editor", fmt.Sprintf(`{"target":%q}`, own))
	h.do(t, "edit", `{"role":"ui.Text","color":"#101010"}`)
	h.do(t, "duplicate", `{}`)
	h.do(t, "edit", `{"role":"ui.Text","color":"#202020"}`)
	h.do(t, "save", `{}`)
	if cmdkernel.Key(saved) != cmdkernel.Key(before) || len(h.settings.own) != 2 {
		t.Error("changed the themes that were saved", len(saved), len(h.settings.own))
	}
	report := h.engine.Report(h)
	report.VisibleRoles = append(report.VisibleRoles[:0], "changed")
	report.Draft.Colors["ui.Text"] = "changed"
	if h.engine.State.editor.Draft.Colors["ui.Text"] == "changed" {
		t.Error("the report can change the draft")
	}
}
