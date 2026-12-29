package commandaudit

import (
	"strings"
	"testing"
)

func TestAppHostCannotRegainNativeWidgetOrEventAuthority(t *testing.T) {
	for _, source := range []string{
		`import u "github.com/egoist/mygo/ui";func helper(){u.Button(c,"write")}`,
		`import u "github.com/egoist/mygo/ui";var widget=u.ButtonBase`,
		`import . "github.com/egoist/mygo/ui";func helper(){Button(c,"write")}`,
		`import u "github.com/egoist/mygo/ui";func helper(){u.Local(c,"owner",func()*App{return a})}`,
		`func helper(){el.OnClick(func(){a.prefs.FontSize=20})}`,
		`func helper(){consume:=el.Clicked;_ = consume}`,
		`import u "github.com/egoist/mygo/ui";func helper(el u.Element){hook:=el.HandleInput;_ = hook}`,
		`import u "github.com/egoist/mygo/ui";func helper(el u.Element){draw:=el.DrawOver;_ = draw}`,
		`func helper(){el.Draw(func(){a.prefs.FontSize=20})}`,
		`func helper(){menu:=el.ContextMenu;_ = menu}`,
		`func helper(){menu:=el.Menu;_ = menu}`,
		`func helper(){key:=el.Shortcut;_ = key}`,
		`func helper(){slot:=el.Children;_ = slot}`,
		`func helper(){copy:=el.CopyData;_ = copy}`,
		`func helper(){native:=c.Services;_ = native}`,
		`func helper(){c.SetTheme(theme)}`,
		`func helper(){poll:=a.maintainCommandPanelResult;_ = poll}`,
		`func helper(){a.publishCommandPanelObservation(v)}`,
		`import u "github.com/egoist/mygo/ui";func helper(c *u.Context){alias:=c;alias.SetTooltipsEnabled(true)}`,
		`import u "github.com/egoist/mygo/ui";func helper(c *u.Context){var alias=c;f:=alias.Invalidate;_ = f}`,
		`import u "github.com/egoist/mygo/ui";type Hidden=u.Context`,
		`import u "github.com/egoist/mygo/ui";type Hidden=*u.Context`,
		`import u "github.com/egoist/mygo/ui";var saved *u.Context;func keep(c *u.Context){saved=c};func escape(){root:=saved.Root;_ = root}`,
		`import u "github.com/egoist/mygo/ui";func escape(cs []*u.Context){root:=cs[0].Root;_ = root}`,
		`import u "github.com/egoist/mygo/ui";var saved any;func keep(c *u.Context){alias:=c;saved=alias}`,
		`import u "github.com/egoist/mygo/ui";func escape(c *u.Context)*u.Context{return c}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "escape.go", "package app;"+source)
		r, err := Scan(root)
		if err != nil {
			if strings.Contains(source, `import . `) || strings.Contains(err.Error(), "global UI initializer needs named reviewed adapter") {
				continue
			}
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "App UI host") {
			t.Fatal("matching review returned native authority to Core", source)
		}
	}
}

func TestCommandProjectionCannotPollOrPublishThroughHelperReferences(t *testing.T) {
	for _, source := range []string{
		`func(a *App) projectCommandPanel(){a.UICommandResult(id)}`,
		`func(a *App) projectCommandPanel(){poll:=a.UICommandResult;_ = poll}`,
		`func helper(){apply:=a.setCommandPanelResult;_ = apply}`,
		`func helper(){a.ExecuteUICommand(request)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "command_projection.go", "package app;"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "App UI host projection") {
			t.Fatal("projection regained business publication", source)
		}
	}
}

func TestShortcutFieldOnlyInDefinitionVisitor(t *testing.T) {
	file := "internal/feature/palette/specification.go"
	if !appHostValueMember(file, "ShortcutAt", "e.Record.Shortcut") || appHostValueMember(file, "other", "e.Record.Shortcut") || appHostValueMember(file, "ShortcutAt", "element.Shortcut") || appHostValueMember("internal/app/command_definition_shortcuts.go", "userShortcutState", "e.Record.Shortcut") {
		t.Fatal("shortcut slot admitted beyond the definition visitor")
	}
}

func TestHistoryMenuChildrenOnlyInDetachedConversion(t *testing.T) {
	const file = "internal/feature/history/menu.go"
	if !appHostValueMember(file, "MenuValues", "item.Children") || appHostValueMember(file, "other", "item.Children") || appHostValueMember(file, "MenuValues", "widget.Children") || appHostValueMember("internal/app/history_projection.go", "historyMenuValues", "item.Children") {
		t.Fatal("history menu admitted a native slot outside the value conversion")
	}
}

func TestSidebarChildrenOnlyInEnabledItem(t *testing.T) {
	const file = "internal/feature/sidebar/opening.go"
	if !appHostValueMember(file, "EnabledItem", "item.Children") || appHostValueMember(file, "helper", "item.Children") || appHostValueMember(file, "EnabledItem", "widget.Children") || appHostValueMember("internal/app/sidebar_command_port.go", "enabledSidebarMenuItem", "item.Children") {
		t.Fatal("sidebar menu exposed an unowned slot")
	}
}
