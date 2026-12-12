package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogBoundaryRejectsWritableBusinessAndComponentBackdoors(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/logui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/logui/helper.go", `import d "xggit/internal/diagnostic";var owner *d.Store`, "imports authority"},
		{"internal/logui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/logui/helper.go", `type Hidden struct{Run func()}`, "stores callback"},
		{"internal/logui/helper.go", `type Hidden struct{Run chan func()}`, "hides authority carrier"},
		{"internal/logui/helper.go", `func helper(c *Context){_=c.Services().WriteClipboard}`, "executes outside semantic port"},
		{"internal/logui/helper.go", `import e "github.com/egoist/mygo/ui/editor";func helper(){_=e.State{}.Run}`, "executes outside semantic port"},
		{"internal/logui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/logui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/logui/view.go", `func(r *Runtime)listView(c *Context){r.list.Key=func(i int)any{return helper(i)}}`, "list identity callback carries"},
		{"internal/logui/view.go", `func(r *Runtime)button(c *Context){ui.ButtonBase(c)}`, "fixed native identity missing"},
		{"internal/logui/detail.go", `func(r *Runtime)Detail(c *Context){ui.Tabs(c.Key("sections"),&index,names...)}`, "fixed native identity missing"},
		{"internal/logui/detail.go", `func(r *Runtime)bodyView(c *Context){ed.Run(Find)}`, "executes outside semantic port"},
		{"internal/logui/helper.go", `type Report struct{Hidden *editor.State}`, "component report leaks native authority"},
		{"internal/logview/helper.go", `type Body struct{Owner *Store}`, "projection leaks authority field"},
		{"internal/logview/helper.go", `type Body struct{Reading *editor.State}`, "projection leaks authority field"},
		{"internal/logview/helper.go", `type Values struct{Extra map[string]string}`, "projection leaks authority field"},
		{"internal/logview/snapshot.go", `func cloneReading(value ReadingState)ReadingState{return value}`, "clone or fixed native identity missing"},
		{"internal/logview/snapshot.go", `func(s Snapshot)Body()Body{return s.body}`, "clone or fixed native identity missing"},
		{"internal/logview/snapshot.go", `func(s Snapshot)Rows()[]Row{return s.rows}`, "clone or fixed native identity missing"},
		{"internal/app/log_host.go", `func(a *App)diagnosticsView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/log_host.go", `func(a *App)diagnosticDetailView(c *Context){a.diagnostic.query="x"}`, "assembly writes business state"},
		{"internal/app/log_host.go", `func(a *App)diagnosticsView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/log_component_reading.go", `func mergeDiagnosticComponentReading(business,component ReadingState)ReadingState{business.Find=component.Find;return business}`, "component reading writes semantic state"},
		{"internal/app/log_component_reading.go", `func mergeDiagnosticComponentReading(business,component ReadingState)ReadingState{return component}`, "component reading returns semantic payload"},
		{"internal/app/log_component_reading.go", `func(a *App)installDiagnosticComponentReading(r Reading){a.invokeCommand(id,source,args);return nil}`, "component installer calls business helper"},
		{"internal/app/old.go", `func(a *App)diagnosticsList(c *Context){}`, "retired business text binding"},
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
			t.Fatal("review concealed log authority", tc.source, issues)
		}
	}
}
