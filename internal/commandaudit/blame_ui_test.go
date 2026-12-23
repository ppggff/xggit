package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlameUIRejectsOwnersExecutorsAndSharedContainers(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/blameui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports business or execution authority"},
		{"internal/blameui/helper.go", `import "xggit/internal/gitread";func helper(){_=gitread.Open}`, "imports business or execution authority"},
		{"internal/blameui/helper.go", `type Report struct{Hidden func()}`, "projection or report leaks authority"},
		{"internal/blameui/helper.go", `func(r *Runtime)Render(c *ui.Context,owner *App)Report{return Report{}}`, "API leaks writable authority"},
		{"internal/blameui/helper.go", `import "github.com/egoist/mygo/ui/editor";func helper(){_=editor.NewBuffer("hidden")}`, "acquires native editor business authority"},
		{"internal/blameui/helper.go", `func helper(c *ui.Context){_=c.Window}`, "executes outside semantic port"},
		{"internal/blameview/helper.go", `type Snapshot struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/blameview/helper.go", `func(d Document)Row(index int)(Row,bool){return d.rows[index],true}`, "detached container guard missing"},
		{"internal/blameview/helper.go", `func(s Snapshot)Menu(key string)[]MenuItem{return s.menus[0].Items}`, "detached container guard missing"},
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
				t.Fatal("review hid Blame boundary violation", r.Violations)
			}
		})
	}
}

func TestBlameHostRejectsNativeOwnersAndMissingLifecycleFences(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/app/owner.go", `type page struct{blameList ui.ListState}`, "Core retains native Blame list"},
		{"internal/app/owner.go", `type resultProjectionIdentity struct{candidate ui.Selection[int]}`, "result identity retains native candidate"},
		{"internal/app/blame_host.go", `func(a *App)consumeBlameReport(f blameFrame,r blameui.Report)error{ui.Table(nil,nil,nil,0,nil);return nil}`, "host renders or writes business state"},
		{"internal/app/helper.go", `func helper(p *page){p.blame.Show(next,content)}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){show:=p.blame.Show;show(next,content)}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.blame=blamestate.New()}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.blame).Select(1)}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){((*p).blame).Select(1)}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.blame)=blamestate.New()}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.blame.Reset()}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.awaitRestore(saved)}`, "content slot changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.blame.MoveTo(top)}`, "content slot changes outside its owner"},
		{"internal/app/blame_result.go", `func(a *App)publishBlameResult(plan *blameRead,result blameReadResult)bool{plan.page.showBlame(plan.next,result.content);return true}`, "publication acts before its admission"},
		{"internal/app/blame_result.go", `func(a *App)blameReadCurrent(p *blameRead)bool{return true}`, "source or lifecycle guard missing"},
		{"internal/blameread/helper.go", `import "xggit/internal/app";func hidden(){_=app.Run}`, "domain imports UI or execution owner"},
		{"internal/blameread/helper.go", `import "github.com/egoist/mygo/ui/editor";func hidden(){_=editor.NewBuffer("hidden")}`, "domain acquires native state"},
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
				t.Fatal("review hid Blame host violation", r.Violations)
			}
		})
	}
}
func TestTypedCommandFactoryDiscoveryDoesNotDependOnFunctionName(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "base.go", fixture)
	writeSource(t, root, "arbitrary.go", `package app
 func arbitraryFactoryName()commandDefinition{return commandDefinition{handler:handleReadLifecycle,admission:admitExplicitOwner,undo:undoNone,UICommandSpec:UICommandSpec{ID:"blame.columns",Title:"columns"}}}`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, command := range r.Commands {
		if command.ID == "blame.columns" {
			found = command.Handler == "handleReadLifecycle" && command.Admission == "admitExplicitOwner" && command.Undo == "undoNone"
		}
	}
	if !found {
		t.Fatal("typed command escaped inventory after factory rename")
	}
}
