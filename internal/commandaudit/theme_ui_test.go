package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeBoundaryRejectsBusinessOwnersAndNativeBypasses(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/themeui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/themeui/helper.go", `import d "xggit/internal/themeedit";var draft d.State`, "imports authority"},
		{"internal/themeui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/themeui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/themeui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/themeui/helper.go", `type Report struct{Owner *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/themeui/helper.go", `func helper(c *Context){_=c.Services().OpenURL}`, "executes outside semantic port"},
		{"internal/themeui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/themeui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/themeui/view.go", `func(r *Runtime)more(c *Context){ui.MenuButton(c,label,build)}`, "fixed native identity missing"},
		{"internal/themeui/view.go", `func(r *Runtime)Render(c *Context){ui.ColorWell(c,&state.Color)}`, "fixed native identity missing"},
		{"internal/themeview/helper.go", `type Values struct{Safe *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/themeview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/themeview/snapshot.go", `func(s Snapshot)Rows()[]Row{return s.rows}`, "clone or fixed native identity missing"},
		{"internal/themeview/snapshot.go", `func(s Snapshot)Themes()[]Choice{return s.themes}`, "clone or fixed native identity missing"},
		{"internal/app/theme_host.go", `func(a *App)themeEditorView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/theme_host.go", `func(a *App)themeEditorView(c *Context){a.themeEditor.Hex="x"}`, "assembly writes business state"},
		{"internal/app/theme_host.go", `func(a *App)themeEditorView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/old.go", `func themeSelect(c *Context,value *string){}`, "retired business text binding"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := strings.Join(Check(r, reviewed(r)), "\n")
		if !strings.Contains(issues, tc.want) {
			t.Fatal("review concealed theme authority", tc.source, issues)
		}
	}
}
