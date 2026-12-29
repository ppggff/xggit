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
		{"internal/blameview/helper.go", `func(s Snapshot)Resolve(key Choice)(*Person,bool){return nil,false}`, "API leaks writable authority"},
		{"internal/blameview/helper.go", `func(s Snapshot)Resolve(key Choice)(Person,bool){return s.document.person(key.Row,key.Role)}`, "detached container guard missing Resolve"},
		{"internal/blameview/helper.go", `type Document struct{People map[string]int}`, "projection or report leaks authority"},
		{"internal/blameview/helper.go", `type Snapshot struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/blameview/helper.go", `func(d Document)Row(index int)(Row,bool){return d.rows[index],true}`, "detached container guard missing"},
		{"internal/blameview/helper.go", `func(s Snapshot)Menu(row int,role string)[]MenuItem{return s.menu}`, "detached container guard missing"},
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
		{"internal/feature/pages/results.go", `type ResultCache struct{candidate ui.Selection[int]}`, "result identity retains native candidate"},
		{"internal/app/blame_host.go", `func(a *App)consumeBlameReport(f blameFrame,r blameui.Report)error{ui.Table(nil,nil,nil,0,nil);return nil}`, "host renders or writes business state"},
		{"internal/app/helper.go", `func helper(p *page){p.blame=p.blame.WithContent(next,content)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.blame=blame.New()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.blame)=blame.New()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){((*p).blame)=p.blame.WithRow(1)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.awaitRestore(saved)}`, "content slot changes outside its owner"},
		{"internal/app/blame_pages.go", `func(p *page)showBlame(next blame.Target,content blame.Content){p.captureBlameComponentPose();p.blame=blame.New()}`, "changes outside its owner"},
		{"internal/app/blame_pages.go", `func(p *page)showBlame(next blame.Target,content blame.Content){p.captureBlameComponentPose();p.blame,q=made()}`, "changes outside its owner"},
		{"internal/app/blame_pages.go", `func(h blameHost)SetState(v blame.State){h.page.blame=v.WithRow(1)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(a *App,p *page,v blame.State){blameHost{featureHost{a},nil,p}.SetState(v)}`, "changes for a command of its feature only"},
		{"internal/app/helper.go", `func helper(h blameHost){put:=h.SetColumns;put(tablecolumns.Columns{})}`, "changes for a command of its feature only"},
		{"internal/app/blame_read_result.go", `func(a *App)publishBlameResult(plan *blameRead,result blameReadResult)bool{plan.page.showBlame(plan.next,result.content);return true}`, "publication acts before its admission"},
		{"internal/app/blame_read_result.go", `func(a *App)blameReadCurrent(p *blameRead)bool{return true}`, "guard missing blameReadCurrent"},
		{"internal/feature/blame/content.go", `func Read(){repo.Blame(ctx,target.Revision,target.Path)}`, "source or lifecycle guard missing Read"},
		{"internal/feature/blame/content.go", `func Lines(){}`, "source or lifecycle guard missing Read"},
		{"internal/feature/blame/content.go", `import "github.com/egoist/mygo/ui/editor";func hidden(){_=editor.NewBuffer("hidden")}`, "content acquires native state"},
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
	source := strings.Replace(sampleFeature, "sample.open", "search.columns", 1)
	source = strings.Replace(source, "func Feature() feature.Feature[Host] { return feature.Feature[Host]{Commands: []feature.Command[Host]{", `func Feature() feature.Feature[Host] {return feature.Feature[Host]{Commands:arbitraryFactoryName()}}
func arbitraryFactoryName() []feature.Command[Host] {return []feature.Command[Host]{`, 1)
	source = strings.Replace(source, "prepare)}} }", "prepare)} }", 1)
	r, issues := scanFeature(t, map[string]string{"internal/feature/sample/sample.go": source})
	if issues != "" {
		t.Fatal(issues)
	}
	found := false
	for _, command := range r.Commands {
		if command.ID == "search.columns" {
			found = command.Handler == "feature:search.columns" && command.Admission == "resolved-target" && command.Undo == "none"
		}
	}
	if !found {
		t.Fatal("typed command escaped inventory after factory rename")
	}
}
