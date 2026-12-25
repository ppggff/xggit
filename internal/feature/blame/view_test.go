package blame

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
)

func frame() Frame {
	return Frame{Path: "dir/a.txt", Revision: "rev", Document: "lines", Error: "failed", Values: blameview.Values{Scene: "scene", SelectionToken: "selection", Ready: true}, Columns: tablecolumns.Columns{Order: []string{"text", "commit"}}, ColumnsVersion: 6, Text: func(s string) string { return "tr " + s }}
}

func TestViewShowsTheStateUnderTheNamesOfThePage(t *testing.T) {
	s := newHost().page.State.RevealedTo(1)
	v, _ := View(s, frame())
	values := v.Values()
	if values.Scene != "scene" || !values.Ready || values.Selected != 1 || values.Delivery != s.Delivery() {
		t.Error(values)
	}
	want := blameview.Reading{Version: s.Version(), LayoutVersion: 6, Position: stdwidgets.ListPosition{Row: 1, Offset: 2}, Order: []string{"text", "commit"}}
	if got := v.Reading(); got.Version != want.Version || got.LayoutVersion != want.LayoutVersion || got.Position != want.Position || !reflect.DeepEqual(got.Order, want.Order) {
		t.Error(got)
	}
	if v.Document().Values() != (blameview.DocumentValues{ID: "lines", Path: "dir/a.txt", Revision: "rev"}) || v.Document().Len() != 5 {
		t.Error(v.Document().Values(), v.Document().Len())
	}
	if v.Text("basename") != "a.txt" || v.Text("error") != "failed" || v.Text("open") != "tr 定位归因" {
		t.Error(v.Text("basename"), v.Text("error"), v.Text("open"))
	}
}

func TestViewDisablesWhatTheSelectionCannotDo(t *testing.T) {
	s := newHost().page.State
	for name, c := range map[string]struct {
		state                State
		previous, next, open bool
	}{
		"nothing shown": {New(), true, true, true},
		"none selected": {s.WithRow(-1), true, false, true},
		"first group":   {s.WithRow(0), true, false, false},
		"middle":        {s.WithRow(2), false, false, false},
		"not committed": {s.WithRow(3), false, false, true},
		"last":          {s.WithRow(4), false, true, false},
	} {
		v, _ := View(c.state, frame())
		if got := v.Values(); got.PreviousDisabled != c.previous || got.NextDisabled != c.next || got.OpenDisabled != c.open {
			t.Error(name, got.PreviousDisabled, got.NextDisabled, got.OpenDisabled)
		}
	}
}

func TestMenusSearchAndCopyAPerson(t *testing.T) {
	v, actions := View(newHost().page.State, frame())
	if menus, _ := newHost().page.State.menus(frame()); len(menus) != 6 {
		t.Fatal("each person of each commit has one menu", len(menus))
	}
	menu := v.Menu(personKey(oidA, "author"))
	if len(menu) != 5 || !menu[2].Separator {
		t.Fatal(menu)
	}
	var got []Action
	var disabled []bool
	for i, item := range menu {
		if i != 2 {
			got, disabled = append(got, actions[item.Key]), append(disabled, item.Disabled)
		}
	}
	search := cmdexec.Args{Kind: "author", Query: cmdexec.Text("<ann@x>"), Name: "Ann"}
	here, apart := search, search
	here.Mode, apart.Mode = "current", "new"
	want := []Action{{"identity.search", here}, {"identity.search", apart}, {"clipboard.copy", cmdexec.Args{Kind: "author-name", Target: oidA}}, {"clipboard.copy", cmdexec.Args{Kind: "author-email", Target: oidA}}}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(disabled, []bool{true, false, false, false}) || menu[0].Label+menu[1].Label+menu[3].Label+menu[4].Label != "tr 在当前页筛选此身份tr 在新标签页搜索此身份tr 复制姓名tr 复制邮箱" {
		t.Error(got, disabled, menu)
	}
	bob := v.Menu(personKey(oidB, "author"))
	if q := actions[bob[1].Key].Arguments.Query; q == nil || *q != "Bob" || bob[1].Disabled || bob[3].Disabled || !bob[4].Disabled {
		t.Error("a person without an address", bob)
	}
	if nobody := v.Menu(personKey(oidA, "committer")); !nobody[1].Disabled || !nobody[3].Disabled || !nobody[4].Disabled || actions[nobody[3].Key].Arguments.Kind != "committer-name" {
		t.Error("a committer that is not recorded", nobody)
	}
}

func TestWhatTheComponentReportsBecomesOneCommand(t *testing.T) {
	f := frame()
	v, actions := View(newHost().page.State, f)
	key := v.Menu(personKey(oidA, "author"))[3].Key
	for _, c := range []struct {
		in   blameui.Action
		want Action
	}{
		{blameui.Action{Kind: "select", Source: "button", Line: 3, OID: oidB}, Action{"blame.select", cmdexec.Args{Line: "3", Target: oidB, ProjectionToken: "lines", SelectionToken: "selection", Reveal: cmdexec.Bool(false)}}},
		{blameui.Action{Kind: "open", Source: "shortcut", Line: 3, OID: oidB}, Action{"blame.open", cmdexec.Args{Line: "3", Target: oidB}}},
		{blameui.Action{Kind: "next-commit", Source: "shortcut"}, Action{"blame.move", cmdexec.Args{Direction: "next-commit", ProjectionToken: "lines", SelectionToken: "selection"}}},
		{blameui.Action{Kind: "previous-commit", Source: "button"}, Action{"blame.move", cmdexec.Args{Direction: "previous-commit", ProjectionToken: "lines", SelectionToken: "selection"}}},
		{blameui.Action{Kind: "menu", Source: "menu", Key: key}, Action{"clipboard.copy", cmdexec.Args{Kind: "author-name", Target: oidA}}},
	} {
		if got, err := Order(f, v, actions, c.in); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Error(c.in, got, err)
		}
	}
	for reason, in := range map[string]blameui.Action{
		"未知Blame事件来源":   {Kind: "next-commit", Source: "other"},
		"原Blame行不存在":    {Kind: "select", Source: "button", Line: 3, OID: oidA},
		"Blame菜单缺少正式合同": {Kind: "menu", Source: "menu", Key: "other"},
		"未知Blame语义意图":   {Kind: "other", Source: "button"},
	} {
		if got, err := Order(f, v, actions, in); err == nil || !strings.Contains(err.Error(), reason) || got.Command != "" {
			t.Error(reason, got, err)
		}
	}
}

func TestDraggedColumnsNameWhatTheyWereDraggedFrom(t *testing.T) {
	current := tablecolumns.Columns{Order: []string{"line"}}
	got := Arranged(current, blameui.Report{Order: []string{"text"}, Widths: []blameview.ColumnWidth{{ID: "text", Width: 80}}})
	want := cmdexec.Args{ColumnOrder: []string{"text"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "text", Width: "80"}}, ProjectionToken: feature.NewColumnsState(current).Token}
	if got.Command != "blame.columns" || !reflect.DeepEqual(got.Arguments, want) {
		t.Error(got)
	}
	if got = Arranged(current, blameui.Report{}); got.Arguments.Reset == nil || !*got.Arguments.Reset {
		t.Error("nothing arranged is the default", got)
	}
}
