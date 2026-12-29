package commandaudit

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNavigationBoundaryRejectsOwnersCallbacksAndStalePorts(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/navigationui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/feature/sidebar/events.go", `func(e Event)Interpret(){_ = e.Token}`, "original target or derived read guard missing"},
		{"internal/feature/sidebar/events.go", `func AcceptPosition()bool{return true}`, "original target or derived read guard missing"},
		{"internal/feature/sidebar/opening.go", `func(c Choice)Matches()bool{return true}`, "original target or derived read guard missing"},
		{"internal/feature/sidebar/opening.go", `func(c Choice)Quick(){controls(row)}`, "original target or derived read guard missing"},
		{"internal/feature/sidebar/membership.go", `func(m Membership)Plan(){m.Key()}`, "original target or derived read guard missing"},
		{"internal/app/sidebar_reference_read.go", `func(a *App)sidebarReferenceKey(){p.timeline.Query()}`, "original target or derived read guard missing"},
		{"internal/navigationui/helper.go", `import "os";func read(){os.ReadFile("x")}`, "imports authority"},
		{"internal/navigationui/helper.go", `func(r *Runtime)FilePicker(c *ui.Context,snapshot navigationview.Snapshot,owner *App)Report{return Report{}}`, "API permits hidden authority"},
		{"internal/app/navigation_components.go", `func(a *App)ensureNavigationUI(){if a.navigationUI==nil{a.navigationUI=navigationui.New()};helper(a)}`, "mount executes outside initialization"},
		{"internal/app/versions_host.go", `func(a *App)versionsView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/versions_host.go", `func(a *App)consumeVersions(){a.ExecuteUICommand(request)}`, "original target or derived read guard missing"},
		{"internal/app/versions_host.go", `func(a *App)versionsView(c *Context){a.versions.State=next}`, "assembly writes business state"},
		{"internal/app/sidebar_list.go", `func(a *App)captureSidebarComponentReading(){v.RevisionDraft="hidden"}`, "derived projection writes business state"},
		{"internal/navigationui/helper.go", `func helper(input ui.Element){input.AutoFocus()}`, "renderer requests implicit focus"},
		{"internal/navigationui/helper.go", `func New(callback func())*Runtime{return nil}`, "API permits hidden authority"},
		{"internal/navigationui/helper.go", `func(r *Runtime)Sidebar(c *ui.Context,snapshot navigationview.Snapshot,owner *App)Report{return Report{}}`, "API permits hidden authority"},
		{"internal/navigationui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/navigationui/helper.go", `import n "xggit/internal/navigationcommand";func f(){_=n.BindSidebar}`, "command factory escapes Core assembly"},
		{"internal/navigationcommand/helper.go", `func Execute(id string)Menu{return Menu{}}`, "command port exposes generic execution"},
		{"internal/navigationcommand/helper.go", `type Sidebar struct{Execute func(string)}`, "command port retains extra capability"},
		{"internal/app/sidebar_command_port.go", `func(a *App)resolveSidebarAction(){a.ExecuteUICommand(request)}`, "original target or derived read guard missing"},
		{"internal/navigationui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/navigationui/helper.go", `type Hidden struct{Owner *ui.ListState}`, "projection or report leaks authority field"},
		{"internal/navigationui/helper.go", `type Report struct{Values map[string]string}`, "projection or report leaks authority field"},
		{"internal/navigationui/helper.go", `type Hidden=App`, "UI aliases authority"},
		{"internal/navigationui/helper.go", `func helper(c *Context){_=c.Services().OpenURL}`, "executes outside semantic port"},
		{"internal/navigationui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/navigationui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/navigationui/helper.go", `func helper(){p.list.Key=func(i int)any{return owner}}`, "native list key captures authority"},
		{"internal/navigationui/helper.go", `func(r *Runtime)Release(scene string){r.sidebar=nativePane{}}`, "projection clone or native identity missing"},
		{"internal/navigationview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/navigationview/helper.go", `type Values struct{Owner *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/navigationview/helper.go", `func(s Snapshot)Values()Values{return s.values}`, "projection clone or native identity missing"},
		{"internal/navigationview/helper.go", `type SidebarRows struct {Rows []SidebarRow}`, "sidebar row storage must be private"},
		{"internal/navigationview/helper.go", `type SidebarRows []SidebarRow`, "sidebar row storage must be private"},
		{"internal/navigationview/helper.go", `func(s Snapshot)SidebarRows()[]SidebarRow{return s.values.Sidebar.Rows}`, "API permits hidden authority"},
		{"internal/navigationview/helper.go", `func(s Snapshot)WithSidebarRows(rows SidebarRows)Snapshot{s.values.Sidebar.Rows[0].Key="wrong";return s}`, "API permits hidden authority"},
		{"internal/navigationui/helper.go", `func helper(){_=frame.WithSidebarRows(old.SidebarRows())}`, "renderer cannot replace sidebar rows"},
		{"internal/navigationview/helper.go", `func(s Snapshot)SidebarInfo()(Sidebar,int){return s.values.Sidebar,len(s.values.Sidebar.Rows)}`, "API permits hidden authority"},
		{"internal/navigationview/helper.go", `func(s Snapshot)SidebarRow(index int)SidebarRow{s.values.Sidebar.Rows[index].Key="changed";return s.values.Sidebar.Rows[index]}`, "API permits hidden authority"},
		{"internal/navigationview/helper.go", `func(s Snapshot)Style()Style{s.values=Values{};return s.values.Style}`, "API permits hidden authority"},
		{"internal/navigationview/helper.go", `type SidebarRow struct{Items []string}`, "projection or report leaks authority field"},
		{"internal/navigationview/helper.go", `type Style struct{Names []string}`, "projection or report leaks authority field"},
		{"internal/navigationui/helper.go", `func helper(){p.list.Key=func(i int)any{return frame.SidebarRow(i).Key}}`, "native list key captures authority"},
		{"internal/navigationview/helper.go", `func cloneValues(v Values)Values{return v}`, "projection clone or native identity missing"},
		{"internal/app/sidebar_list.go", `func(a *App)sidebar(c *Context,s *session){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/sidebar_list.go", `func(a *App)sidebar(c *Context,s *session){s.sidebar=s.sidebar.WithFilter("hidden")}`, "assembly writes business state"},
		{"internal/app/navigation_host.go", `func(a *App)paletteView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/navigation_host.go", `func(a *App)paletteView(c *Context){a.navigationUI.Navigator(c,frame);a.navigationUI.Release(scene)}`, "assembly releases live native frame"},
		{"internal/app/navigation_host.go", `func(a *App)prepareNavigatorPresentation(){helper(n)}`, "derived projection calls unbounded helper"},
		{"internal/app/navigation_host.go", `func(a *App)prepareNavigatorPresentation(){n.revision++}`, "derived projection captures or writes hidden authority"},
		{"internal/app/navigation_host.go", `func(a *App)prepareNavigatorPresentation(){n.selectedID="hidden"}`, "derived projection writes business state"},
		{"internal/app/navigator_sources.go", `func(a *App)navigationSource(n *navigatorState){n.selectedID="hidden"}`, "derived projection writes business state"},
		{"internal/app/navigator_sources.go", `func(a *App)navigationSource(n *navigatorState){n.commits.rows[i].subject="hidden"}`, "derived projection writes business state"},
		{"internal/app/navigation_host.go", `func(a *App)prepareNavigatorPresentation(){n.commits.owner.repo.Path="hidden"}`, "derived projection writes business state"},
		{"internal/app/navigator_sources.go", `func(a *App)navigationSource(n *navigatorState){a.ExecuteUICommand(request)}`, "derived projection calls unbounded helper"},
		{"internal/app/navigation_host.go", `func(a *App)consumeNavigatorReport(){a.ExecuteUICommand(request)}`, "original target or derived read guard missing"},
		{"internal/app/navigation_menus.go", `func(a *App)navigationMenuValid(){return true}`, "original target or derived read guard missing"},
		{"internal/app/sidebar_reference_read.go", `func(a *App)installSidebarReferenceRead(){a.current().membership=visible}`, "original target or derived read guard missing"},
		{"internal/app/sidebar_reference_read.go", `func(a *App)helper(){_=a.commands.active;_=a.taskExecutor}`, "derived read borrows user execution"},
		{"internal/app/sidebar_reference_read.go", `func(a *App)maintainSidebarReferenceReads(){a.runTask(a.commands.active,nil,&owner.referenceJob,location,"load-ref-scope",resources,cmdkernel.DiscardCanceledRead,work)}`, "task scheduler omits explicit owner"},
		{"internal/app/view.go", `func(a *App)historyView(){referenceFocus:=scope;_=referenceFocus.Bind(ctx)}`, "update or restart scope bound by the application"},
		{"internal/app/helper.go", `func(a *App)UIState(){a.maintainSidebarReferenceReads()}`, "derived read escapes concrete lifecycle"},
		{"internal/app/workspace_frame.go", `func(a *App)beginWorkspaceFrame(){callback:=a.maintainSidebarReferenceReads}`, "derived read escapes concrete lifecycle"},
		{"internal/app/old.go", `func(a *App)ensureReferenceScope(){}`, "retired business text binding"},
	} {
		t.Run(tc.want+"/"+tc.source, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			path := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := strings.Join(Check(report, reviewed(report)), "\n")
			if !strings.Contains(issues, tc.want) {
				t.Fatal("review concealed navigation authority", tc.source, issues)
			}
		})
	}
}

func TestNavigatorGuardsFollowReportSequence(t *testing.T) {
	for _, src := range []string{
		`func(r *ReportSequence) Interpret(){ r.selection=true }`,
		`func(n Model) ResolveSubmit(){return n.Candidate(n.Row()),true}`,
		`func(n Model) ResolveSubmit(){target:=v.Selected; if sequence.input||sequence.selection{target=n.Row()};if sequence.input&&target>=0&&target<n.Count(){return n.Candidate(target),true};return candidate,true}`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "events.go", "package navigator;"+src, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		navigationUISource(&r, "internal/feature/navigator/events.go", file)
		if !strings.Contains(strings.Join(r.Violations, " "), "missing original candidate guard") {
			t.Fatal("unverified candidate", src)
		}
	}
}
