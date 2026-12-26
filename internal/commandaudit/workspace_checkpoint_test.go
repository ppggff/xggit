package commandaudit

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestWorkspaceRegistryHoldsTheOnlyInstaller(t *testing.T) {
	cases := []string{
		"_ = checkpoints", "t:=checkpoints.page; t.Install()", "p:=&checkpoints;_=p",
		"checkpoints=registerWorkspace(checkpointParts(0))", "checkpoints.page.Install()",
		"checkpoints.page.Capture()", "f:=checkpoints.page.Install; f()",
		"installChoice()", "f:=installChoice; f()", "go installChoice()",
		"applyPageInputs()", "g:=applyPageInputs;g()", "a.restoreSession()", "h:=(*App).restoreSession;h(a)",
		"a.queueWorkspaceStartup()", "a.finishStartupPaths()", "w.takeNavigator()",
		"w.confirmWorkspaceSave()", "w.installFocusRecord()", "w.replaceResumeToken()",
		"_ = registerWorkspace", "_ = checkpointParts", "other.Register()", "_=other.Coordinate",
	}
	var sample strings.Builder
	sample.WriteString("package app\nimport other \"xggit/internal/feature/workspace\"\n")
	for i, body := range cases {
		fmt.Fprintf(&sample, "func bad%d(a *App,w *workspaceRuntime){%s}\n", i, body)
	}
	packages := loadControllers(t, map[string]string{
		"internal/feature/workspace/table.go": `package workspace
 type Table struct{}
 func (Table)Install(){}
 func (Table)Capture(){}
 func Register(){}
 func Coordinate(name string,x,y int,a,b,c,d func()){}
 `,
		"internal/app/workspace_registry.go": `package app
 import ws "xggit/internal/feature/workspace"
 type tables struct{page ws.Table}
 var checkpoints tables
 func registerWorkspace(v int)tables{
  ws.Register()
  ws.Coordinate("choice",1,1,nil,installChoice,nil,nil)
  return tables{}
 }`,
		"internal/app/command_registry.go": `package app
 func init(){features:=0;checkpoints=registerWorkspace(checkpointParts(features))}`,
		"internal/app/choice_checkpoint.go": `package app
 func installChoice(){}`,
		"internal/app/restore.go": `package app
 func applyPageInputs(){checkpoints.page.Install()}
 func capturePage(){checkpoints.page.Capture()}`,
		"internal/app/base.go": `package app
 type App struct{}
 type workspaceRuntime struct{}
 func (*App)restoreSession(){}
 func (*App)queueWorkspaceStartup(){}
 func (*App)finishStartupPaths(){}
 func (*workspaceRuntime)installFocusRecord(){}
 func (*workspaceRuntime)takeNavigator(){}
 func (*workspaceRuntime)replaceResumeToken(){}
 func (*workspaceRuntime)confirmWorkspaceSave(){}
 func checkpointParts(v int)int{return v}
 `,
		"internal/app/widget.go": sample.String(),
	})
	var r Report
	for _, p := range packages {
		checkWorkspaceAuthority(&r, p)
	}
	for i, b := range cases {
		if !slices.ContainsFunc(r.Violations, func(reason string) bool { return strings.Contains(reason, fmt.Sprintf("widget.go:bad%d ", i)) }) {
			t.Errorf("unprotected %s", b)
		}
	}
	for _, v := range r.Violations {
		if !strings.Contains(v, "widget.go:bad") {
			t.Error("valid registration or installation rejected", v)
		}
	}
}

func TestWorkspaceStateAndDelayedRecordsHaveOnlyTheirPublishers(t *testing.T) {
	var src strings.Builder
	src.WriteString(`package app
 import w "xggit/internal/feature/workspace"
 type host struct{order w.State; offline w.Offline; next w.Deferred}
 `)
	bad := []string{"h.order=w.State{}", "h.offline=w.Offline{}", "h.next=w.Deferred{}", "x:=h; _=&x.order", "v:=&h.offline;_=v", "p:=&h.next;_=p", "h.order.Done()", "h.order.Remember()", "h.offline.WithReason()", "f:=h.next.Take;f()", "h.next.Discard()"}
	for i, b := range bad {
		fmt.Fprintf(&src, "func foreign%d(h *host){%s}\n", i, b)
	}
	src.WriteString("func read(h *host){h.order.Pending();h.order.Navigated();h.offline.Present();h.offline.SameRecord();h.next.Current()}\n")
	var r Report
	checkFeatureControllers(&r, loadControllers(t, map[string]string{"internal/app/widget.go": src.String()}))
	for i, b := range bad {
		if !slices.ContainsFunc(r.Violations, func(v string) bool { return strings.HasSuffix(v, fmt.Sprintf("widget.go:foreign%d", i)) }) {
			t.Error("unguarded", b)
		}
	}
	for _, v := range r.Violations {
		if strings.Contains(v, "widget.go:read") {
			t.Error("read rejected", v)
		}
	}
}

func TestWorkspacePlanningEditsOnlyValueParameters(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/workspacenav/nav.go": `package workspacenav
 type Tabs struct{}
 func (*Tabs)Select(){}
 func (*Tabs)CloseAt(){}
 func (*Tabs)Reopen(){}`,
		"internal/feature/workspace/tabs.go": `package workspace
 import nav "xggit/internal/workspacenav"
 type T=nav.Tabs
 type host struct{live T}
 func Next(repositories T,pages T,p *T,h *host){
 repositories.Select();pages.Select()
 p.Select();h.live.Select()
 func(){pages.Select()}()
 go repositories.Select()
 defer pages.Select()
 f:=repositories.Select;f()
 pages.CloseAt()
 }
 func Remove(tabs T) {tabs.CloseAt()}
 func Reopened(tabs T) {tabs.Reopen()}
 func Closed(tabs *T) {tabs.CloseAt()}
 func elsewhere(tabs T) {tabs.CloseAt()}`,
		"internal/app/base.go": "package app\n",
	})
	var r Report
	for _, pkg := range packages {
		if pkg.Path != checkpointPackage {
			continue
		}
		shapes := workspaceRosterShapes(pkg)
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				checkRosterDecl(&r, pkg, shapes, d)
			}
		}
	}
	got := strings.Join(r.Violations, "\n")
	if strings.Count(got, "Next: Tabs.Select") != 6 || strings.Count(got, "Next: Tabs.CloseAt") != 1 || !strings.Contains(got, "Closed: Tabs.CloseAt") || !strings.Contains(got, "elsewhere: Tabs.CloseAt") || len(r.Violations) != 9 {
		t.Fatal(got)
	}
}

func TestWorkspaceCodecsCoverEachWireFieldExactlyOnce(t *testing.T) {
	var report Report
	packages := loadControllers(t, map[string]string{
		"internal/feature/workspace/table.go": `package workspace
 func SavedPart[T any](a,b int,c,d func(),e,f any){}
 func Coordinate(name string,a,b int,c,d func(),e,f any){}`,
		"internal/app/workspace_registry.go": `package app
 import ws "xggit/internal/feature/workspace"
 type first struct{First string}
 type second struct{Second string}
 type row struct{First,Second,Lost string}
 func registerWorkspace(){
 ws.SavedPart[first](1,1,nil,nil,encodeFirst,decodeFirst)
 ws.SavedPart[second](2,2,nil,nil,encodeOther,decodeOther)
 ws.Coordinate("mismatch",3,3,nil,nil,encodeSecond,decodeDifferent)
 }`,
		"internal/app/fields_checkpoint.go": `package app
 func encodeFirst(v,out *row){out.First=v.First}
 func decodeFirst(v,out *row){out.First=v.First}
 func encodeOther(v,out *row){out.First=v.First}
 func decodeOther(v,out *row){out.First=v.First}
 func encodeSecond(v,out *row){out.Second=v.Second}
 func decodeDifferent(v,out *row){out.Second=v.First}`,
	})
	for _, pkg := range packages {
		checkWorkspaceAuthority(&report, pkg)
	}
	text := strings.Join(report.Violations, "\n")
	for _, want := range []string{"duplicate owner: xggit/internal/app.row.First", "saved fields disagree with encodeOther", "fields do not match: encodeSecond decodeDifferent", "missing field: xggit/internal/app.row.Lost"} {
		if !strings.Contains(text, want) {
			t.Error("missing", want, text)
		}
	}
	if len(report.Violations) != 4 {
		t.Fatal(text)
	}
}
