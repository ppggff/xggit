package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdatesBoundaryRejectsBusinessOwnersAndNativeBypasses(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/feature/about/actions.go", `func ResolveAction(){if action.Scene!=v.Scene{return};open(action.Key)}`, "not tied to its original control"},
		{"internal/feature/updates/view.go", `func ResolveAction(){p.Resolve(h,action.Kind,action.Scene,action.Token,action.Key)}`, "not tied to its original control"},
		{"internal/app/updates_host.go", `func(a *App)consumeUpdatesActions(){a.ExecuteUICommand(UICommandRequest{ID: action.Command})}`, "original panel or frozen action guard missing"},
		{"internal/updatesui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/updatesui/helper.go", `import d "xggit/internal/selfupdate";var manager *d.Manager`, "imports authority"},
		{"internal/updatesui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/updatesui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/updatesui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/updatesui/helper.go", `type Report struct{Owner *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/updatesui/helper.go", `func helper(c *Context){_=c.Services().OpenURL}`, "executes outside semantic port"},
		{"internal/updatesui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/updatesui/view.go", `import "github.com/egoist/mygo/ui/markdown";func notes(){markdown.View(c,text,&markdown.Options{LoadImage: loader})}`, "release notes renderer has interactive options"},
		{"internal/updatesui/view.go", `import "github.com/egoist/mygo/ui/markdown";func notes(){render:=markdown.View;render(c,text,nil)}`, "unreviewed Markdown entry"},
		{"internal/updatesui/view.go", `import "github.com/egoist/mygo/ui";func open(){ui.Link(c, "Releases", destination)}`, "link widget bypasses the semantic port"},
		{"internal/updatesui/view.go", `import u "github.com/egoist/mygo/ui";func open(){link:=u.Link;link(c, "Releases", destination)}`, "link widget bypasses the semantic port"},
		{"internal/updatesui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/updatesui/view.go", `func(r *Runtime)button(c *Context){ui.Button(c,label)}`, "fixed native identity missing"},
		{"internal/updatesui/view.go", `func(r *Runtime)Render(c *Context){ui.Modal(c,&state.Open,build)}`, "fixed native identity missing"},
		{"internal/updatesview/helper.go", `type Values struct{Safe *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/updatesview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/updatesview/snapshot.go", `func(s Snapshot)Lines()[]Line{return s.lines}`, "clone or fixed native identity missing"},

		{"internal/app/updates_host.go", `func(a *App)updatesView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/updates_host.go", `func(a *App)updatesView(c *Context){a.updates.open=false}`, "assembly writes business state"},
		{"internal/app/updates_host.go", `func(a *App)updatesView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/about_host.go", `func(a *App)aboutView(c *Context){a.about.open=false}`, "assembly writes business state"},
		{"internal/app/about_host.go", `func(a *App)consumeAboutActions(){a.ExecuteUICommand(request)}`, "About menu or original action guard missing"},
		{"internal/app/old.go", `func canCheckUpdate(c *Context,value *string){}`, "retired business text binding"},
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
			t.Fatal("review concealed updates authority", tc.source, issues)
		}
	}
}
