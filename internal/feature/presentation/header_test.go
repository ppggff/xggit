package presentation

import (
	"encoding/json"
	"testing"
	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

func TestHeaderTracksControlScopesAndAvailability(t *testing.T) {
	type request struct {
		id    string
		input headerInput
	}
	requests := map[string]request{}
	h := Header{Text: func(s string) string { return "!" + s }, Color: func(string) ui.Color { return ui.Color{} }, SVG: func(string) *ui.SVG { return nil },
		Bind: func(key, id string, args []byte) {
			var a headerInput
			if len(args) > 0 {
				if err := json.Unmarshal(args, &a); err != nil {
					t.Fatal(err)
				}
			}
			requests[key] = request{id, a}
		}}
	empty := h.Build()
	if empty.Order() == nil || empty.Repositories() == nil {
		t.Fatal("missing empty list")
	}
	if v := empty.Values(); !v.Close.Disabled || !v.Details.Disabled || v.Toggle.Label != "!收起侧栏" || v.Open.Tooltip != "!打开仓库 · ⌘O" {
		t.Fatal(v)
	}
	for _, item := range empty.Menu() {
		if item.Control.Label == "!仓库 Todo 与讨论" && !item.Control.Disabled {
			t.Fatal(item)
		}
	}
	h.Current = cmdexec.Address{Repository: "r", Page: "p"}
	h.HasOwner, h.HasPage, h.CanReset, h.CanToggleDetails, h.DetailsHidden = true, true, true, true, true
	h.SidebarCollapsed = true
	h.Repository("tab", "first", "/a", "r", true)
	h.Repository("other", "second", "/b", "r2", false)
	h.Source("id", "source", false)
	h.Source("offline", "missing", true)
	h.Position("settings.open", true)
	h.ToolbarButton("settings.open", "gear", "settings", "locked")
	h.Recent("commands.open", "commands", false)
	h.Theme("id", "theme", true)
	view := h.Build()
	v := view.Values()
	if v.Active != "tab" || v.Toggle.Label != "!显示侧栏" || v.Details.Label != "!显示详情" || requests[v.Details.Key].input.Address != h.Current || !*requests[v.Details.Key].input.Visible {
		t.Fatal(v)
	}
	if requests[v.Close.Key].input.Page != "" || requests[v.Close.Key].input.Repository != "r" || requests[view.Repositories()[1].Close.Key].input.Repository != "r2" || requests[view.Repositories()[0].Activate].id != "repo.activate" {
		t.Fatal(view.Repositories())
	}
	if !view.Order()[0].Recent || view.Toolbar("settings.open").Tooltip != "!settings\nlocked" || !view.Toolbar("settings.open").Disabled {
		t.Fatal(view.Order())
	}
	choices := view.OpenMenu()
	if choices[0].Control.Label != "!新增…" || requests[choices[1].Control.Key].input.Repository != "id" || !choices[2].Control.Disabled {
		t.Fatal(choices)
	}
	if _, ok := requests[choices[2].Control.Key]; ok {
		t.Fatal("disabled source registered")
	}
	menu := view.Menu()
	if !menu[0].Checked || requests[menu[0].Control.Key].input.Target != "id" || requests[menu[1].Control.Key].id != "layout.reset" || menu[3].Control.Label != "!最近使用" || requests[menu[4].Control.Key].id != "commands.open" || requests[menu[7].Control.Key].input.Address != h.Current {
		t.Fatal(menu)
	}
	h.Maximized = true
	toggle := requests[h.Build().Values().Toggle.Key]
	if toggle.id != "layout.detail" || toggle.input.Address != h.Current || toggle.input.Expanded == nil || *toggle.input.Expanded {
		t.Fatal(toggle)
	}
}
