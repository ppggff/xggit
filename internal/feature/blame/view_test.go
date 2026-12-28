package blame

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/gitread"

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
	v := View(s, frame())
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
		v := View(c.state, frame())
		if got := v.Values(); got.PreviousDisabled != c.previous || got.NextDisabled != c.next || got.OpenDisabled != c.open {
			t.Error(name, got.PreviousDisabled, got.NextDisabled, got.OpenDisabled)
		}
	}
}

func TestMenusSearchAndCopyAPerson(t *testing.T) {
	v := View(newHost().page.State, frame())
	menus := map[blameview.Choice]bool{}
	for i := range v.Document().Len() {
		row, _ := v.Document().Row(i)
		for _, role := range []string{"author", "committer"} {
			items := v.Menu(row.PersonRow, role)
			if len(items) != 5 || items[1].Key.OID != row.OID || items[1].Key.Role != role {
				t.Fatal(i, role, items)
			}
			menus[items[1].Key] = true
		}
	}
	if len(menus) != 6 || v.Menu(-1, "author") != nil || v.Menu(0, "unknown") != nil || v.Menu(1, "author") != nil {
		t.Fatal("each person of each commit has one menu", menus)
	}
	menu := v.Menu(0, "author")
	if len(menu) != 5 || !menu[2].Separator {
		t.Fatal(menu)
	}
	var got []Action
	var disabled []bool
	for _, item := range menu {
		if item.Separator {
			continue
		}
		action, ok := menuAction(v, item.Key)
		if item.Disabled == ok {
			t.Fatal("menu availability disagrees", item, action)
		}
		if ok {
			got = append(got, action)
		}
		disabled = append(disabled, item.Disabled)
	}
	apart := ControlInput{Kind: "author", Query: cmdexec.Text("<ann@x>"), Name: "Ann", Mode: "new"}
	want := []Action{{"identity.search", apart}, {"clipboard.copy", ControlInput{Kind: "author-name", Target: oidA}}, {"clipboard.copy", ControlInput{Kind: "author-email", Target: oidA}}}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(disabled, []bool{true, false, false, false}) || menu[0].Label+menu[1].Label+menu[3].Label+menu[4].Label != "tr 在当前页筛选此身份tr 在新标签页搜索此身份tr 复制姓名tr 复制邮箱" {
		t.Error(got, disabled, menu)
	}
	bob := v.Menu(2, "author")
	search, ok := menuAction(v, bob[1].Key)
	if q := search.Arguments.Query; !ok || q == nil || *q != "Bob" || bob[1].Disabled || bob[3].Disabled || !bob[4].Disabled {
		t.Error("a person without an address", bob)
	}
	nobody := v.Menu(0, "committer")
	if !nobody[1].Disabled || !nobody[3].Disabled || !nobody[4].Disabled {
		t.Error("a committer that is not recorded", nobody)
	}
	// Even a displayed choice with an unrecognized slot is not a command.
	foreign := blameview.New(v.Values(), v.Options(), v.Document(), v.Reading(), nil, []blameview.MenuItem{{Key: blameview.Choice{Slot: "foreign"}}})
	if _, ok := menuAction(foreign, foreign.Menu(0, "author")[0].Key); ok {
		t.Fatal("unrecognized menu choice became a command")
	}
	for _, key := range []blameview.Choice{menu[0].Key, {}, {Slot: "invented", Role: "author", OID: oidA}, {Slot: blameview.CopyName, Role: "author", OID: oidB}, {Slot: blameview.CopyName, Role: "author", OID: oidA, Row: 1}, nobody[1].Key, nobody[3].Key, bob[4].Key} {
		if _, err := Order(frame(), v, blameui.Action{Kind: "menu", Source: "menu", Key: key}); err == nil {
			t.Fatal("accepted disabled or unknown item", key)
		}
	}
}

func TestBlameMenusUseFirstIdentityAndTheCurrentLanguage(t *testing.T) {
	lines := []gitread.BlameLine{
		{Line: 1, OID: oidA, Author: "  ", Email: " ", Committer: "First", CommitterEmail: "first@x"},
		{Line: 2, OID: oidB},
		{Line: 3, OID: oidA, Author: "Other", Committer: "Changed"},
	}
	s := New().WithContent(Target{}, ContentOf("a.txt", lines))
	f := frame()
	old := View(s, f)
	f.Text = func(s string) string { return s }
	v := View(s, f)
	row, _ := v.Document().Row(2)
	if row.Committer != "Changed" || !v.Menu(row.PersonRow, "author")[1].Disabled || v.Menu(row.PersonRow, "author")[3].Disabled {
		t.Fatal("lost the row text or the first identity", row)
	}
	items := v.Menu(row.PersonRow, "committer")
	if old.Menu(row.PersonRow, "committer")[3].Label != "tr 复制姓名" || items[3].Label != "复制姓名" {
		t.Fatal("frame reused another translation", items)
	}
	for i, want := range map[int]Action{
		1: {"identity.search", ControlInput{Kind: "committer", Query: cmdexec.Text("<first@x>"), Name: "First", Mode: "new"}},
		3: {"clipboard.copy", ControlInput{Kind: "committer-name", Target: oidA}},
		4: {"clipboard.copy", ControlInput{Kind: "committer-email", Target: oidA}},
	} {
		in := blameui.Action{Kind: "menu", Source: "menu", Key: items[i].Key}
		got, err := Order(f, v, in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(i, got, err)
		}
		if i == 1 {
			*got.Arguments.Query = "replaced"
			if again, err := Order(f, v, in); err != nil || !reflect.DeepEqual(again, want) {
				t.Fatal("command mutated the document", again, err)
			}
		}
		if _, err := Order(f, View(New(), f), in); err == nil {
			t.Fatal("action escaped its document", i)
		}
	}
}

func TestWhatTheComponentReportsBecomesOneCommand(t *testing.T) {
	f := frame()
	v := View(newHost().page.State, f)
	key := v.Menu(0, "author")[3].Key
	for _, c := range []struct {
		in   blameui.Action
		want Action
	}{
		{blameui.Action{Kind: "select", Source: "button", Line: 3, OID: oidB}, Action{"blame.select", ControlInput{Line: "3", Target: oidB, ProjectionToken: "lines", SelectionToken: "selection", Reveal: cmdexec.Bool(false)}}},
		{blameui.Action{Kind: "open", Source: "shortcut", Line: 3, OID: oidB}, Action{"blame.open", ControlInput{Line: "3", Target: oidB}}},
		{blameui.Action{Kind: "next-commit", Source: "shortcut"}, Action{"blame.move", ControlInput{Direction: "next-commit", ProjectionToken: "lines", SelectionToken: "selection"}}},
		{blameui.Action{Kind: "previous-commit", Source: "button"}, Action{"blame.move", ControlInput{Direction: "previous-commit", ProjectionToken: "lines", SelectionToken: "selection"}}},
		{blameui.Action{Kind: "menu", Source: "menu", Key: key}, Action{"clipboard.copy", ControlInput{Kind: "author-name", Target: oidA}}},
	} {
		if got, err := Order(f, v, c.in); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Error(c.in, got, err)
		}
	}
	for reason, in := range map[string]blameui.Action{
		"未知Blame事件来源":   {Kind: "next-commit", Source: "other"},
		"原Blame行不存在":    {Kind: "select", Source: "button", Line: 3, OID: oidA},
		"Blame菜单缺少正式合同": {Kind: "menu", Source: "menu", Key: blameview.Choice{Slot: "other"}},
		"未知Blame语义意图":   {Kind: "other", Source: "button"},
	} {
		if got, err := Order(f, v, in); err == nil || !strings.Contains(err.Error(), reason) || got.Command != "" {
			t.Error(reason, got, err)
		}
	}
}

func TestDraggedColumnsNameWhatTheyWereDraggedFrom(t *testing.T) {
	current := tablecolumns.Columns{Order: []string{"line"}}
	got := Arranged(current, blameui.Report{Order: []string{"text"}, Widths: []blameview.ColumnWidth{{ID: "text", Width: 80}}})
	want := ControlInput{ColumnOrder: []string{"text"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "text", Width: "80"}}, ProjectionToken: feature.NewColumnsState(current).Token}
	if got.Command != "blame.columns" || !reflect.DeepEqual(got.Arguments, want) {
		t.Error(got)
	}
	if got = Arranged(current, blameui.Report{}); got.Arguments.Reset == nil || !*got.Arguments.Reset {
		t.Error("nothing arranged is the default", got)
	}
}

func TestBlameFrameWorkAndNavigationAcrossGroups(t *testing.T) {
	for _, ids := range []string{"", "a", "aaaaaaaaaaaa", "aabbbbaacdd", "abcdefghi"} {
		lines := make([]gitread.BlameLine, len(ids))
		for i, id := range ids {
			lines[i] = gitread.BlameLine{Line: i + 1, OID: string(id)}
		}
		s := New().WithContent(Target{}, ContentOf("a.txt", lines))
		for row := -1; row <= len(lines); row++ {
			s = s.WithRow(row)
			calls := 0
			f := frame()
			f.Text = func(text string) string { calls++; return text }
			got := View(s, f).Values()
			if calls != len(labels)+4 {
				t.Fatal("expected exactly one translation per label", ids, row, calls)
			}
			prev, next := row < 0 || s.GroupRow(-1) == row, s.Count() == 0 || s.GroupRow(1) == row
			if got.PreviousDisabled != prev || got.NextDisabled != next {
				t.Fatal(ids, row, got, prev, next)
			}
		}
	}
}

// Separate document preparation from the work repeated on scroll. The
// application benchmark also covers Git reads and native rendering.
func BenchmarkBlameProjection(b *testing.B) {
	for _, count := range []int{1, 20, 2500, 50000} {
		ids := make([]string, count)
		for i := range ids {
			ids[i] = fmt.Sprintf("%040x", i+1)
		}
		lines := make([]gitread.BlameLine, 50000)
		for i := range lines {
			lines[i] = gitread.BlameLine{Line: i + 1, OID: ids[i%count], Author: "Ann", Email: "ann@x", Committer: "Bob", CommitterEmail: "bob@x", Text: "one line"}
		}
		b.Run(fmt.Sprintf("read-%d", count), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				ContentOf("a.txt", lines)
			}
		})
		b.Run(fmt.Sprintf("frame-%d", count), func(b *testing.B) {
			s := New().WithContent(Target{Row: 25000}, ContentOf("a.txt", lines))
			f := frame()
			b.ReportAllocs()
			for b.Loop() {
				View(s, f)
			}
		})
	}
}
