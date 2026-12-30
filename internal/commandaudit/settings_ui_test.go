package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsBoundaryRejectsOwnersExecutorsCallbacksAndSharedContainers(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/settingsui/nested/helper.go", `import a "xggit/internal/app";func helper(a *a.App){}`, "imports authority"},
		{"internal/settingsui/helper.go", `import x "xggit/internal/gitread";var owner *x.Repo`, "imports authority"},
		{"internal/settingsui/helper.go", `func(a Action)Gesture(fn func())string{return ""}`, "API permits hidden"},
		{"internal/settingsui/helper.go", `func(a Action)UsesReport()func(){return nil}`, "API permits hidden"},
		{"internal/settingsui/helper.go", `func Render(c *Context,s Snapshot,hidden func())Report{return Report{}}`, "API permits hidden"},
		{"internal/settingsui/helper.go", `type Hidden map[string]string;func New(hidden Hidden)*Runtime{return nil}`, "API permits hidden"},
		{"internal/settingsui/helper.go", `type Carrier struct{Run func();Owner error}`, "stores callback"},
		{"internal/settingsui/helper.go", `type Callback func()`, "aliases callback"},
		{"internal/settingsui/helper.go", `type Carrier struct{Run chan func()}`, "hides authority carrier"},
		{"internal/settingsui/helper.go", `func helper(c *Context){_=c.Services().WriteClipboard}`, "executes outside semantic port"},
		{"internal/settingsui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/settingsui/helper.go", `func helper(c *Context){_=c.Value(key)}`, "executes outside semantic port"},
		{"internal/settingsui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/settingsui/search.go", `func(r *Runtime)searchBar(c *Context){r.pendingSearchKey="activate"}`, "lacks fixed form identity"},
		{"internal/settingsui/view.go", `func(r *Runtime)menu(c *Context){ui.MenuButton(c,name,build)}`, "lacks fixed form identity"},
		{"internal/settingsview/helper.go", `type Field struct{Hidden []string}`, "projection leaks authority"},
		{"internal/settingsview/helper.go", `type Values struct{CLIReportVersion *ReportVersion}`, "projection leaks authority"},
		{"internal/settingsview/helper.go", `type ReportVersion struct{Listener uint64; Owner []string}`, "projection leaks authority"},
		{"internal/settingsview/helper.go", `type Hidden struct{Owner *App}`, "projection leaks authority"},
		{"internal/settingsview/snapshot.go", `func cloneField(f Field)Field{return f}`, "shares nested options"},
		{"internal/settingsview/snapshot.go", `func(s Snapshot)Fields()[]Field{return s.fields}`, "returns shared container"},
		{"internal/settingsview/snapshot.go", `func New(v Values,f []Field,l map[string]string)Snapshot{return Snapshot{v,f,l}}`, "shares constructor container"},
		{"internal/app/settings_host.go", `func(a *App)settingsView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/settings_host.go", `func(a *App)settingsView(c *Context){a.managementSection="bad"}`, "assembly writes business"},
		{"internal/app/settings_host.go", `func(a *App)settingsView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/old.go", `func(a *App)settingDraftNumber(){}`, "retired business text binding"},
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
			t.Fatal("review concealed settings authority", tc.source, Check(r, reviewed(r)))
		}
	}
}
