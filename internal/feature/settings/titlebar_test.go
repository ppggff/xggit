package settings

import (
	"slices"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/titlebar"
)

func TestTheTitleBarIsSavedAtOnce(t *testing.T) {
	h := newHost()
	off := false
	before := h.store.values.Titlebar()
	token := TitlebarToken(h)
	e := h.do(t, "activity.configure", Motion{Enabled: &off, Token: token})
	featuretest.ExpectKinds(t, e, "titlebar.settings.saved")
	after := h.store.values.Titlebar()
	effect := featuretest.Effects(e)[0]
	if after.Motion || !before.Motion || !h.store.values.ActivityMotionDisabled || *TitlebarFact.In(effect.Before) != before || *TitlebarFact.In(effect.After) != after || *TitlebarFact.In(*e.Result.Target) != after || h.Result.Data != any(after) {
		t.Error(before, after, h.Result.Data)
	}
	featuretest.ExpectKinds(t, h.do(t, "activity.configure", Motion{Enabled: &off}))
	if h.store.writes != 1 || h.Result.Data != any(after) {
		t.Error("nothing to save", h.store.writes, h.Result.Data)
	}
	h.refuses(t, "activity.configure", Motion{Enabled: &off, Token: token}, "标题栏设置已变化，请重新查询")
	h.refuses(t, "activity.configure", Motion{}, "请提供动画开关")

	h.do(t, "toolbar.configure", Slots{Count: "5", Token: TitlebarToken(h)})
	if h.store.values.ToolbarSlots != 5 || h.store.writes != 2 {
		t.Error(h.store.values.ToolbarSlots)
	}
	h.refuses(t, "toolbar.configure", Slots{Count: "x"}, "快捷入口数必须在 0 到 5 之间")
	h.refuses(t, "toolbar.configure", Slots{Count: "6"}, "")
	h.Closes = true
	h.refuses(t, "toolbar.configure", Slots{Count: "1"}, "标题栏设置命令不可用")
}

func TestTheTitleBarIsNotSavedOverOtherSettings(t *testing.T) {
	off := false
	probe := newHost()
	prepared, err := prepareMotion(probe, Motion{Enabled: &off})
	if err != nil {
		t.Fatal(err)
	}
	off = true
	if prepared.(*bar).after.Motion {
		t.Fatal("preparation borrowed caller boolean")
	}
	off = false
	for name, c := range map[string]struct {
		change func(*fakeHost)
		code   string
	}{
		"another setting": {func(h *fakeHost) { h.store.values.FontSize++ }, ""},
		"something else":  {func(h *fakeHost) { h.store.other++ }, ""},
		"no disk":         {func(h *fakeHost) { h.store.fails = true }, "settings_save_failed"},
	} {
		h := newHost()
		v, err := h.commands().Prepare("activity.configure", encoded(t, Motion{Enabled: &off}))
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "activity.configure", v)
		c.change(h)
		if err := v.Apply(h, e); err == nil || h.store.values.ActivityMotionDisabled || h.store.writes != 0 || len(featuretest.Effects(e)) != 0 {
			t.Error(name, err)
		}
		if h.Failed(t, c.code, false); c.code != "" && h.Result.Error.Message != "保存设置失败：disk" {
			t.Error(h.Result.Error)
		}
	}
	h := newHost()
	v, _ := h.commands().Prepare("activity.configure", encoded(t, Motion{Enabled: &off}))
	e := h.commands().Start(t, "activity.configure", v)
	e.Kernel.Cancel("x", "x")
	if err := v.Apply(h, e); err == nil || h.store.writes != 0 {
		t.Error("a canceled command saved", err)
	}
}

func TestZoomingTheInterface(t *testing.T) {
	h := newHost()
	for _, step := range []struct {
		direction string
		want      int
	}{{"in", 110}, {"in", 125}, {"out", 110}, {"reset", 100}, {"out", 90}} {
		before := h.store.values.InterfaceZoom
		e := h.do(t, "interface.zoom", Zoom{step.direction})
		featuretest.ExpectKinds(t, e, "settings.interface.zoom.saved")
		effect := featuretest.Effects(e)[0]
		if h.store.values.InterfaceZoom != step.want || *feature.PanelFact.In(effect.After) != zoomed(step.want) || (before != 0 && *feature.PanelFact.In(effect.Before) != zoomed(before)) {
			t.Error(step, h.store.values.InterfaceZoom, effect)
		}
	}
	h.do(t, "interface.zoom", Zoom{"reset"})
	writes := h.store.writes
	if featuretest.ExpectKinds(t, h.do(t, "interface.zoom", Zoom{"reset"})); h.store.writes != writes {
		t.Error("nothing to save")
	}
	for percent, direction := range map[int]string{200: "in", 75: "out"} {
		h.store.values.InterfaceZoom = percent
		if featuretest.ExpectKinds(t, h.do(t, "interface.zoom", Zoom{direction})); h.store.values.InterfaceZoom != percent {
			t.Error("zoomed past the end", h.store.values.InterfaceZoom)
		}
	}
	h.refuses(t, "interface.zoom", Zoom{"up"}, "无效的界面缩放操作")
	for name, change := range map[string]func(*fakeHost){
		"closing": func(h *fakeHost) { h.Closes = true },
		"changed": func(h *fakeHost) { h.store.values.InterfaceZoom = 150 },
		"no disk": func(h *fakeHost) { h.store.fails = true },
	} {
		h := newHost()
		v, _ := h.commands().Prepare("interface.zoom", `{"direction":"in"}`)
		e := h.commands().Start(t, "interface.zoom", v)
		change(h)
		if err := v.Apply(h, e); err == nil || h.store.writes != 0 {
			t.Error(name, err)
		}
	}
}

func TestOpenersOfTheTitleBar(t *testing.T) {
	h := newHost()
	v := h.store.values
	ids := func(list []Opener) []string {
		var out []string
		for _, o := range list {
			out = append(out, o.ID)
		}
		return out
	}
	if got := ids(Fixed(v)); !slices.Equal(got, OpenerIDs()[:3]) {
		t.Error(got)
	}
	if len(Latest(v)) != 0 {
		t.Error("used before the first use", Latest(v))
	}
	last := OpenerIDs()[6]
	next, effect, ok := Learn(v, last)
	if !ok || next.ToolbarUsage[last].Count != 1 || len(v.ToolbarUsage) != 0 || effect.Kind != "titlebar.usage.saved" {
		t.Fatal(ok, next.ToolbarUsage, v.ToolbarUsage, effect)
	}
	before, after := ToolbarUseFact.In(effect.Before), ToolbarUseFact.In(effect.After)
	if before.CommandID != last || before.Count != 0 || after.Count != 1 || after.Last != next.ToolbarUsage[last].Last || before.Key == after.Key {
		t.Error(before, after)
	}
	if got := Latest(next); len(got) != 1 || got[0].ID != last || got[0].Panel != "updates" {
		t.Error(got)
	}
	if got := Ranked(next); !slices.Contains(ids(got), last) {
		t.Error(got)
	}
	want := titlebar.Rank(OpenerIDs(), next.ToolbarUsage, next.ToolbarSlots)
	got := Summary(Ranked(next))
	if len(got) != len(want) || got == nil || Summary(nil) == nil {
		t.Fatal(got, want)
	}
	for i := range want {
		if got[i] != (Shown{want[i].ID, want[i].Recent}) {
			t.Error(got[i], want[i])
		}
	}
	if _, _, ok := Learn(v, "repo.fetch"); ok || OpenerOf("repo.fetch") != nil {
		t.Error("learned a command that the title bar cannot offer")
	}
	next.ToolbarSlots = 0
	if len(Fixed(next)) != 0 {
		t.Error("shown without a place", Fixed(next))
	}
	Openers()[0].ID = "changed"
	OpenerOf(last).Title = "changed"
	if openers[0].ID == "changed" || openers[6].Title == "changed" {
		t.Error("the openers can be written to")
	}
}
