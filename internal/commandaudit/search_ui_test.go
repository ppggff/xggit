package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchPackagesRejectWritableOwnersExecutorsAndSharedProjections(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/searchui/key.go", `func hidden(c *ui.Context){c=c.Key("scene").Key("document")}`, "native key overwrites an earlier scope"},
		{"internal/searchui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports writable owner or executor"},
		{"internal/searchui/helper.go", `import "os";func helper(){_=os.WriteFile}`, "imports writable owner or executor"},
		{"internal/searchui/helper.go", `type Report struct{Hidden func()}`, "projection or report leaks authority"},
		{"internal/searchui/helper.go", `func(r *Runtime)Render(c *ui.Context,p *App)Report{return Report{}}`, "API leaks writable authority"},
		{"internal/searchui/helper.go", `func hidden(c *ui.Context){_=c.Services}`, "executes or binds outside semantic port"},
		{"internal/searchui/helper.go", `import "xggit/internal/searchcommand";func hidden(){_=searchcommand.Bind}`, "executes or binds outside semantic port"},
		{"internal/searchview/helper.go", `func(d Document)Row(i int)(Row,bool){return d.rows[i],true}`, "shared projection container"},
		{"internal/searchview/helper.go", `func(m MenuSnapshot)Items()[]MenuItem{return m.items}`, "shared projection container"},
		{"internal/searchview/helper.go", `type Snapshot struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/searchcommand/helper.go", `func Execute(id string,args any)Result{return Result{}}`, "API leaks writable authority"},
		{"internal/searchcommand/helper.go", `type Client struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/searchread/helper.go", `import "github.com/egoist/mygo/ui";func hidden(){_=ui.NewWindow}`, "imports writable owner or executor"},
		{"internal/app/helper.go", `type page struct{matchList ui.ListState}`, "Core retains native search state"},
		{"internal/app/helper.go", `type resultSelected struct{ui.Selection[int]}`, "business state retains native SDK object"},
		{"internal/app/helper.go", `import "xggit/internal/searchcommand";func helper(){_=searchcommand.Bind}`, "command callbacks escape Core assembly"},
		{"internal/app/blame_read_result.go", `func(a *App)publishBlameResult(plan *blameRead,result blameReadResult)bool{_ = cmdkernel.Target{Owner:plan.guard.Owner};return true}`, "publishes without the shared publication"},
		{"internal/app/search_context_result.go", `func(a *App)searchContextReadCurrent(plan *searchContextRead)bool{return true}`, "guard missing searchContextReadCurrent"},
		{"internal/app/search_read_result.go", `func(a *App)publishSearchResult(plan *searchReadPlan,result searchReadResult)bool{installSearchResult(plan,result);return true}`, "publication acts before its admission"},
	} {
		t.Run(tc.want, func(t *testing.T) {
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
				t.Fatal("review hid Search boundary violation", r.Violations)
			}
		})
	}
}
