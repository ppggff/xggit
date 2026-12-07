package commandaudit

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestNativeFocusCannotReceiveBusinessAuthority(t *testing.T) {
	for _, source := range []string{
		`type FocusGroup struct{value *string}`,
		`type FocusGroup struct{Selected string}`,
		`func(g *FocusGroup)Bind(c *ui.Context,run func())ui.Element{return run()}`,
		`func(g *FocusGroup)Begin(c *ui.Context,s string){helper(g)}`,
		`var run func()`,
		`func(g *FocusGroup)End(){go helper()}`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "focus.go", "package viewui\n"+source, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		focusComponentSource(&r, "internal/viewui/focus.go", file)
		if !strings.Contains(strings.Join(r.Violations, "\n"), "component focus carries authority") {
			t.Fatal("focus permitted business authority", source)
		}
	}
}
