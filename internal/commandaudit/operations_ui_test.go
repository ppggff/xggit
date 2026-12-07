package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOperationsBoundaryRejectsBusinessOwnersAndNativeBypasses(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/app/operations_host.go", `func(a *App)consumeOperationsReport(){a.ExecuteUICommand(request)}`, "original owner, reading or inspection guard missing"},
		{"internal/app/operations_projection.go", `func(a *App)operationsReadingValue(){return a.operationsUI.Reading()}`, "original owner, reading or inspection guard missing"},
		{"internal/app/operation_commands.go", `func(a *App)refreshOperationEntries(){a.actionView.entries=a.actions.Snapshot()}`, "original owner, reading or inspection guard missing"},
		{"internal/app/operation_commands.go", `func(a *App)resolveOperationControl(){return plan}`, "original owner, reading or inspection guard missing"},
		{"internal/app/panel_open_commands.go", `func(a *App)panelOpenKey(){return key}`, "original owner, reading or inspection guard missing"},
		{"internal/operationsui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/operationsui/helper.go", `import d "xggit/internal/operation";var records []d.Record`, "imports authority"},
		{"internal/operationsui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/operationsui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/operationsui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/operationsui/helper.go", `type Report struct{Owner *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/operationsui/helper.go", `func helper(c *Context){_=c.Services().OpenURL}`, "executes outside semantic port"},
		{"internal/operationsui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/operationsui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/operationsui/view.go", `func(r *Runtime)resultMenu(c *Context){ui.MenuButton(c,label,build)}`, "fixed native identity missing"},
		{"internal/operationsui/view.go", `func(r *Runtime)listView(c *Context){r.list.Key=func(i int)any{return state}}`, "list identity callback carries authority"},
		{"internal/operationsview/helper.go", `type Values struct{Safe *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/operationsview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/operationsview/snapshot.go", `func(s Snapshot)Rows()[]Row{return s.rows}`, "clone or fixed native identity missing"},
		{"internal/operationsview/snapshot.go", `func cloneRows(rows []Row)[]Row{return rows}`, "clone or fixed native identity missing"},
		{"internal/app/operations_host.go", `func(a *App)operationsView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/operations_host.go", `func(a *App)operationsView(c *Context){a.actionView.filter="x"}`, "assembly writes business state"},
		{"internal/app/operations_host.go", `func(a *App)operationsView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/old.go", `func inspectRecordedCommand(c *Context,value *string){}`, "retired business text binding"},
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
			t.Fatal("review concealed operations authority", tc.source, issues)
		}
	}
}
