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
		{"internal/app/panel_coordination.go", `func(a *App)closeReplayedSearchRecords(){p.installSearchPanel(p.searchPanel.Showing(false))}`, "Page part changes outside its owner"},
		{"internal/app/helper.go", `type page struct{matchList ui.ListState}`, "Core retains native search state"},
		{"internal/app/helper.go", `type searchFrame struct{chosen ui.Selection[int]}`, "business state retains native SDK object"},
		{"internal/app/helper.go", `import "xggit/internal/searchcommand";func helper(){_=searchcommand.Bind}`, "command callbacks escape Core assembly"},
		{"internal/app/blame_read_result.go", `func(a *App)publishBlameResult(plan *blameRead,result blameReadResult)bool{_ = cmdkernel.Target{Owner:plan.guard.Owner};return true}`, "publishes without the shared publication"},
		{"internal/app/search_context_result.go", `func(a *App)nearbyCurrent(plan *nearbyRead)bool{return true}`, "guard missing nearbyCurrent"},
		{"internal/feature/search/interactions.go", `func MenuCommand(){_=menu[choice.Key]}`, "source or lifecycle guard missing MenuCommand"},
		{"internal/feature/admission.go", `func AddressFields(){args.Repository=owner.Repository}`, "source or lifecycle guard missing AddressFields"},
		{"internal/feature/search/interactions.go", `func Acknowledge(){_=applied()}`, "source or lifecycle guard missing Acknowledge"},
		{"internal/app/search_read_result.go", `func(a *App)publishSearchResult(plan *searchRead,result searchReadResult)bool{plan.page.showResults(plan.next,result.results);return true}`, "publication acts before its admission"},
		{"internal/app/helper.go", `func helper(p *page){p.search=search.New()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.search=p.search.WithResults(next,results)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(*p).searchPanel=search.Panel{}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){v:=&p.searchPanel;*v=search.Panel{}}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){for _,p.search=range all{return}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(q *page)*page{return &page{search:q.search}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p,q *page){p.compare=q.compare}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.compared=&saved}`, "changes outside its owner"},
		{"internal/app/comparison_pages.go", `func(p *page)installComparisonEnds(pair [2]gitread.Commit){p.compare=compare.State{}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func(a *App)helper(p *page,plan *searchRead){a.readNearby(p,nil,plan.resources)}`, "is read outside a search"},
		{"internal/app/helper.go", `func(a *App)helper(p *page,plan *searchRead){start:=a.readNearby; start(p,nil,plan.resources)}`, "is read outside a search"},
		{"internal/app/helper.go", `func(a *App)helper(p *page,plan *searchRead){start:=(*App).readNearby; start(a,p,nil,plan.resources)}`, "is read outside a search"},
		{"internal/app/search_context_result.go", `func(a *App)searchContext(p *page,plan *searchRead){start:=a.readNearby; start(p,nil,plan.resources)}`, "is read outside a search"},
		{"internal/app/helper.go", `func helper(h searchHost){h.SetState(search.New())}`, "changes for a command of its feature only"},
		{"internal/app/search_pages.go", `func(h searchHost)SetState(v search.State){h.page.search=v.WithSelection(1,nil)}`, "changes outside its owner"},
		{"internal/app/search_host.go", `func(a *App)consumeSearchReport(port *searchCommandPort,report searchui.Report)error{a.searchContext(port.frame.page);return nil}`, "host renders or owns business publication"},
		{"internal/app/search_pages.go", `func(a *App)resolveSearchStep(args history.Plan)(*session,search.Host,feature.Intent[search.Host],error){return nil,nil,nil,nil}`, "source or lifecycle guard missing resolveSearchStep"},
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
