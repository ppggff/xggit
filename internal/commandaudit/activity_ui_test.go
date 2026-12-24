package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActivityBoundaryCannotRegainWritableOwnersOrNativeExecution(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/activityui/nested/helper.go", `import a "xggit/internal/app";func helper(a *a.App){a.ExecuteUICommand(request)}`, "imports authority"},
		{"internal/activityui/helper.go", `import x "xggit/internal/gitread";var owner *x.Repo`, "imports authority"},
		{"internal/activityui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/activityui/helper.go", `type Hidden map[string]string;func New(hidden Hidden)*Runtime{return nil}`, "API permits hidden"},
		{"internal/activityui/helper.go", `type Callback func()`, "aliases callback"},
		{"internal/activityui/helper.go", `type Carrier struct{Owner error}`, "retains business owner"},
		{"internal/activityui/helper.go", `type Carrier struct{Run chan func()}`, "hides authority carrier"},
		{"internal/activityui/helper.go", `func helper(c *Context){_=c.Services().WriteClipboard}`, "executes outside semantic port"},
		{"internal/activityui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/activityview/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/activityui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/activityui/view.go", `func(r *Runtime)panel(c *Context){ui.Row(c.Key(i))}`, "lacks fixed target identity"},
		{"internal/activityui/view.go", `func(r *Runtime)updateRow(c *Context){ui.ButtonBase(c)}`, "lacks fixed target identity"},
		{"internal/activityview/helper.go", `type Job struct{Run func()}`, "projection leaks authority field"},
		{"internal/activityview/helper.go", `type Values struct{Open bool;Owner *App}`, "projection leaks authority field"},
		{"internal/activityview/snapshot.go", `func New(values Values,jobs []Job,recents []Recent,icons []Icon,labels map[string]string)Snapshot{return Snapshot{values:values,jobs:jobs,recents:recents,icons:icons,labels:labels}}`, "shares constructor container"},
		{"internal/activityview/snapshot.go", `func(s Snapshot)Jobs()[]Job{return s.jobs}`, "returns shared container"},
		{"internal/app/activity_host.go", `func(a *App)activityButton(c *Context,w float32,keep bool){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/activity_host.go", `func(a *App)activityButton(c *Context,w float32,keep bool){a.activity.State=x}`, "assembly writes business"},
		{"internal/app/activity_host.go", `func(a *App)mountActivity(){a.activity=x}`, "assembly writes business"},
		{"internal/app/activity_host.go", `func(a *App)activityButton(c *Context,w float32,keep bool){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/activity_host.go", `func(a *App)consumeActivity(){a.ExecuteUICommand(request)}`, "without its original panel"},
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
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), tc.want) {
			t.Fatal("review concealed activity boundary bypass", tc.source, Check(r, reviewed(r)))
		}
	}
}
