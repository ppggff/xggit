package navigationui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
)

func TestSidebarEmitsFrozenIntentsAndOwnsNativeReading(t *testing.T) {
	runtime := New()
	value := navigationview.Values{Sidebar: navigationview.Sidebar{Scene: "scene", Token: "frozen", FilterKey: "query", FilterLifetime: "native", Reading: navigationview.Reading{Version: 3}, Rows: []navigationview.SidebarRow{{Key: "row", NativeKey: "target", Label: "branch"}}, ScopeLabel: "scope"}}
	var actions []Action
	commands := navigationcommand.BindSidebar(func(navigationcommand.Target) navigationcommand.Description {
		return navigationcommand.Description{Scope: "original", Items: []navigationview.MenuItem{{Key: "scope-command", Label: "only branch"}}}
	}, nil)
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.Sidebar(c, navigationview.New(value, nil, nil), commands)
		actions = append(actions, report.Actions...)
	}, 350, 650)
	if err := tt.Click("侧边栏过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("candidate")
	if err := tt.Click("branch"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("历史范围"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("only branch"); err != nil {
		t.Fatal(err)
	}
	input, activation, menu := false, false, false
	for _, a := range actions {
		if a.Scene != "scene" || a.Token != "frozen" {
			t.Fatal("event changed frame", a)
		}
		input = input || (a.Kind == navigationview.Preference && a.Name == "query" && a.Value == "candidate")
		activation = activation || (a.Kind == navigationview.Navigate && a.Target == "row")
		menu = menu || (a.Kind == navigationview.SidebarMenu && a.Target == "scope-command" && a.Scope == "original")
	}
	if !input || !activation || !menu || value.Sidebar.Filter != "" || value.Sidebar.Cursor != 0 {
		t.Fatal("projection write or missing event", actions)
	}
	report, ok := runtime.SidebarReading("scene")
	if !ok || report.Reading.Version != 3 || report.Scene != "scene" {
		t.Fatal("native reading missing")
	}
	if _, ok := runtime.SidebarReading("replacement"); ok {
		t.Fatal("wrong scene exposed old native state")
	}
	runtime.Release("replacement")
	if _, ok := runtime.SidebarReading("scene"); !ok {
		t.Fatal("old scene release cleared live list")
	}
	// Release only between frames: no pending SDK layout still holds this list.
	runtime.Release("scene")
	if _, ok := runtime.SidebarReading("scene"); ok {
		t.Fatal("released scene kept list")
	}
}

func TestSidebarRowReadStaysWithScrolledFrame(t *testing.T) {
	runtime := New()
	const count = 2048
	rows := make([]navigationview.SidebarRow, count)
	for i := range rows {
		key := fmt.Sprintf("row-%04d", i)
		rows[i] = navigationview.SidebarRow{Key: key, NativeKey: "first:" + key, Label: key}
	}
	value := navigationview.Values{Sidebar: navigationview.Sidebar{Scene: "first", Token: "v1", Reading: navigationview.Reading{Version: 1}, FilterKey: "f", FilterLifetime: "filter-v1", Rows: rows, Cursor: -1}}
	frame := navigationview.New(value, nil, nil)
	var actions []Action
	commands := navigationcommand.BindSidebar(nil, nil)
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.Sidebar(c, frame, commands)
		actions = append(actions, report.Actions...)
	}, 360, 540)
	tt.Frame()
	list, ok := tt.Find("侧栏列表")
	if !ok {
		t.Fatal("list not mounted")
	}
	tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 1800)
	tt.Frame()
	tt.Frame()
	report, ok := runtime.SidebarReading("first")
	if !ok || report.Reading.Position.Row < 10 {
		t.Fatal("did not scroll", report.Reading.Position)
	}
	index := report.Reading.Position.Row + 2
	label := rows[index].Key
	rows[index].Key = "changed"
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != navigationview.Navigate || actions[0].Target != label || actions[0].Token != "v1" {
		t.Fatal("wrong target", actions)
	}
	value.Sidebar.Token = "v2"
	value.Sidebar.Rows = rows[:1]
	value.Sidebar.Reading = navigationview.Reading{Version: 2}
	frame = navigationview.New(value, nil, nil)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(rows[0].Label); !ok {
		t.Fatal("missing replacement row")
	}
	if _, ok := tt.Find(label); ok {
		t.Fatal("old rows survived list replacement")
	}
	if key := runtime.sidebar.list.Key(0); key != "first:"+rows[0].Key {
		t.Fatal("wrong native key", key)
	}
}
func TestNativePaneReadingVersionsAndSceneReset(t *testing.T) {
	p := nativePane{}
	p.mount("one", navigationview.Reading{Position: stdwidgets.ListPosition{Row: 7, Offset: 3}, Version: 4}, 0, 0)
	if got := p.anchor.Position(); got.Row != 7 || got.Offset != 3 {
		t.Fatal(got)
	}
	p.mount("one", navigationview.Reading{Position: stdwidgets.ListPosition{Row: 2}, Version: 4}, 0, 0)
	if p.anchor.Position().Row != 7 {
		t.Fatal("same version replayed snapshot")
	}
	p.composing, p.submit, p.actionFocus = true, true, "row"
	p.mount("two", navigationview.Reading{Position: stdwidgets.ListPosition{Row: 2}, Version: 4}, 0, 0)
	if p.anchor.Position().Row != 2 || p.composing || p.submit || p.actionFocus != "" {
		t.Fatal("new scene inherited native state")
	}
	p.mount("two", navigationview.Reading{Position: stdwidgets.ListPosition{Row: 9}, Version: 5}, 0, 0)
	if p.anchor.Position().Row != 9 {
		t.Fatal("new installed snapshot ignored")
	}
}

func TestSidebarRetainsQuickSlotAndRejectsPressFromOldProjection(t *testing.T) {
	r := New()
	v := navigationview.Values{Sidebar: navigationview.Sidebar{Scene: "scene", Token: "first", FilterKey: "filter", FilterLifetime: "native", Rows: []navigationview.SidebarRow{{Key: "ref", NativeKey: "ref", Label: "branch"}}}}
	action := navigationview.QuickAction{Slot: navigationview.SidebarSelection, Key: "include", Text: "＋", Label: "Change scope"}
	commands := navigationcommand.BindSidebar(nil, func(navigationcommand.Target) []navigationview.QuickAction {
		return []navigationview.QuickAction{action}
	})
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := r.Sidebar(c, navigationview.New(v, nil, nil), commands)
		actions = append(actions, report.Actions...)
	}, 320, 280)
	row, _ := tt.Find("branch")
	tt.Move(row.X+2, row.Y+row.H/2)
	button, ok := tt.Find(action.Label)
	if !ok {
		t.Fatal("missing quick action")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.Press(x, y)
	v.Sidebar.Token, action.Key, action.Text = "second", "exclude", "✓"
	tt.Frame()
	if current, ok := tt.Find(action.Label); !ok || current != button {
		t.Fatal("quick action moved or disappeared", current, button)
	}
	tt.Release(x, y)
	if len(actions) != 0 {
		t.Fatal("old press escaped the new command fence", actions)
	}
	tt.ClickAt(x, y)
	if len(actions) != 1 || actions[0].Target != "exclude" || actions[0].Token != "second" {
		t.Fatal("new click did not publish from its own projection", actions)
	}
}

func TestCompactSidebarKeepsIndependentRangeAndDisplayIntents(t *testing.T) {
	for _, width := range []float32{180, 239, 350} {
		r := New()
		v := navigationview.Values{Sidebar: navigationview.Sidebar{Scene: "repo", Token: "frozen", FilterKey: "query", FilterLifetime: "native", ScopeLabel: "历史：选定 2 个引用", Modes: []navigationview.Choice{{ID: "全部", Label: "全部"}, {ID: "仅引用", Label: "仅引用"}}, Mode: "全部"}}
		var actions []Action
		commands := navigationcommand.BindSidebar(func(target navigationcommand.Target) navigationcommand.Description {
			if target.Area == "options" {
				return navigationcommand.Description{Scope: "options", Items: []navigationview.MenuItem{{Label: "侧栏显示", Children: []navigationview.MenuItem{{Key: "mode-references", Label: "仅引用"}}}}}
			}
			return navigationcommand.Description{Scope: "original", Items: []navigationview.MenuItem{{Key: "remove-a", Label: "移除 a", Checked: true}, {Key: "remove-b", Label: "移除 b", Checked: true}}}
		}, nil)
		tt := ui.NewTester(func(c *ui.Context) {
			report := r.Sidebar(c, navigationview.New(v, nil, nil), commands)
			actions = append(actions, report.Actions...)
		}, int(width), 400)
		scope, ok := tt.Find("历史范围")
		if !ok {
			t.Fatal("range hidden")
		}
		options, ok := tt.Find("侧栏选项")
		if !ok || scope.Y+scope.H/2 != options.Y+options.H/2 || scope.X+scope.W > options.X+1 || options.X+options.W > width+1 {
			t.Fatal("range/options overlap", width, scope, options)
		}
		for _, label := range []string{"移除 a", "移除 b"} {
			if err := tt.Click("历史范围"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem(label); err != nil {
				t.Fatal(err)
			}
		}
		if err := tt.Click("侧栏选项"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("侧栏显示", "仅引用"); err != nil {
			t.Fatal(err)
		}
		if len(actions) != 3 || actions[0].Target != "remove-a" || actions[1].Target != "remove-b" || actions[2].Kind != navigationview.SidebarMenu || actions[2].SidebarTarget.Area != "options" || actions[2].Target != "mode-references" {
			t.Fatal("lost separate intents", actions)
		}
		for _, a := range actions {
			if a.Token != "frozen" || a.Scene != "repo" {
				t.Fatal("lost owner", a)
			}
		}
	}
}
