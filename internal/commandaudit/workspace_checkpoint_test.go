package commandaudit

import (
	"fmt"
	"go/ast"
	"go/parser"
	"slices"
	"strings"
	"testing"
)

func TestWorkspaceRegistryHoldsTheOnlyInstaller(t *testing.T) {
	cases := []string{
		"_ = checkpoints", "t:=checkpoints.page; t.Install()", "p:=&checkpoints;_=p",
		"checkpoints=registerWorkspace(checkpointParts(0))", "checkpoints.page.Install()",
		"checkpoints.page.Capture()", "checkpoints.page.CaptureReading(1,coveredPage)", "f:=checkpoints.page.Install; f()",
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
 func (Table)CaptureReading(int,func(int)(int,bool)){}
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
 func coveredPage(int)(int,bool){return 0,false}
 func capturePage(p int){checkpoints.page.CaptureReading(p,coveredPage)}`,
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
	packages := loadOwnedSamples(t, map[string]string{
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

func TestWorkspaceFeatureAdaptersRequireDirectFieldsAndRegistration(t *testing.T) {
	const register = `package app
 import (
  ws "xggit/internal/feature/workspace"
  f "xggit/internal/feature/sample"
 )
 type saved struct{ Part f.Saved; X, Y int; Items, Wrong []int }
 func registerWorkspace(){
  ws.Embedded[f.Saved](1,1,nil,nil,func(v *saved)*f.Saved{return &v.Part},f.Encode,f.Decode)
  ws.Member[[]int]("items",2,2,nil,nil,func(v *saved)*[]int{return &v.Items},f.EncodeList,f.DecodeList)
  ws.Projected[f.Fields](3,3,nil,nil,readFields,writeFields,f.Store,f.Load)
 }
 func other(){ }`
	const projections = `package app
 import f "xggit/internal/feature/sample"
 func readFields(v *saved) f.Fields { return f.Fields{X:v.X,Y:v.Y} }
 func writeFields(v *saved,row f.Fields){ v.X,v.Y=row.X,row.Y }`
	const codec = `package sample
 type Saved struct{ URL string }
 type Fields struct{ X,Y int }
 type Wire struct{ URL string; X,Y int; Items []int }
 func Encode(s *Saved,w *Wire){w.URL=s.URL}
 func Decode(w *Wire,s *Saved){s.URL=w.URL}
 func EncodeList(v *[]int,w *Wire){w.Items=*v}
 func DecodeList(w *Wire,v *[]int){*v=w.Items}
 func Store(s Fields,w *Wire){w.X,w.Y=s.X,s.Y}
 func Load(w *Wire)(out Fields){out.X,out.Y=w.X,w.Y;return out}`
	for _, test := range []struct{ label, old, next, want string }{
		{"valid", "", "", ""},
		{"temporary", "return &v.Part", "p:=v.Part; return &p", "workspace member must"},
		{"foreign", "return &v.Part", "return &new(saved).Part", "workspace member must"},
		{"wrong slice", "return &v.Items", "return &v.Wrong", "fields do not match: EncodeList"},
		{"reader swap", "X:v.X,Y:v.Y", "X:v.Y,Y:v.X", "workspace projection must"},
		{"reader partial", "X:v.X,Y:v.Y", "X:v.X", "workspace projection must"},
		{"writer swap", "row.X,row.Y", "row.Y,row.X", "workspace projection must"},
		{"writer duplicate", "v.X,v.Y=row.X,row.Y", "v.X=row.X;v.X=row.X;v.Y=row.Y", "workspace projection must"},
		{"writer effect", "row.X,row.Y }", "row.X,row.Y;other() }", "workspace projection must"},
		{"per direction", "out.X,out.Y=w.X,w.Y", "out.X=w.X", "fields do not match: Store Load"},
		{"escaped function", "other(){ }", "other(){ _=f.Encode }", "adapter escapes registration"},
		{"escaped builder", "other(){ }", "other(){ _=ws.Projected[f.Fields] }", "builders escape registration"},
		{"missing decoder", "f.Store,f.Load", "f.Store,nil", "codec pair missing"},
		{"computed codec", "f.Store,f.Load", "f.Store,func(){}", "binding needs a named adapter"},
	} {
		t.Run(test.label, func(t *testing.T) {
			files := map[string]string{
				"internal/feature/workspace/table.go": `package workspace
  func Embedded[T any](a,b int,c,d,e,f,g any){}
  func Member[T any](name string,a,b int,c,d,e,f,g any){}
  func Projected[T any](a,b int,c,d,e,f,g,h any){}`,
				"internal/feature/sample/checkpoint.go": codec,
				"internal/app/workspace_registry.go":    register,
				"internal/app/sample_checkpoint.go":     projections,
			}
			if test.old != "" {
				changes := 0
				for f, src := range files {
					changes += strings.Count(src, test.old)
					files[f] = strings.ReplaceAll(src, test.old, test.next)
				}
				if changes != 1 {
					t.Fatal("bad test substitution", changes)
				}
			}
			var r Report
			pkgs := loadOwnedSamples(t, files)
			for _, pkg := range pkgs {
				checkWorkspaceAuthority(&r, pkg, pkgs...)
			}
			got := strings.Join(r.Violations, "\n")
			if test.want == "" && got != "" || !strings.Contains(got, test.want) {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestWorkspaceWriterRequiresRegisteredTablesAndOriginalFieldPaths(t *testing.T) {
	const valid = `NewSessionWriter(tables.session,tables.page,func(s *session)*[]page{return &s.Trail.Visits},func(p *page)*[]string{return &p.Query.Tips},func(p *page)**query{return &p.RequestedQuery},func(q *query)*[]string{return &q.Query.Tips})`
	for _, pair := range [][2]string{{"", ""}, {"tables.session", "other.session"}, {"tables.page", "tables.waiting"}, {"s.Trail.Visits", "s.Trail.Other"}, {"p.Query.Tips", "p.Query.Exact"}, {"p.RequestedQuery", "p.FailedQuery"}, {"q.Query.Tips", "q.Query.Exact"}, {"return &q.Query.Tips", "keep(q);return &q.Query.Tips"}} {
		raw := strings.Replace(valid, pair[0], pair[1], 1)
		expr, err := parser.ParseExpr(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := validSessionWriter(expr.(*ast.CallExpr)); got != (pair[0] == "") {
			t.Error(raw, got)
		}
	}
}

func TestWorkspaceChildRequiresMatchingPanelFieldsAndTable(t *testing.T) {
	const template = `package app
 import ws "xggit/internal/feature/workspace"
 type root struct{ Panels,Other int }
 type wire struct{ Panels int }
 type tablesT struct{ panels,readyPanels int }
 func registerWorkspace(){
 var tables tablesT
 ws.Child("PanelRecord",1,1,capture,install,func(v *root)*int{return &v.Panels},func(v *wire)*int{return &v.Panels},tables.panels)
 }`
	for _, test := range [][2]string{{"", ""}, {"tables.panels", "tables.readyPanels"}, {"root)*int{return &v.Panels", "root)*int{return &v.Other"}, {"wire)*int{return &v.Panels", "wire)*int{return new(int)"}} {
		var r Report
		pkgs := loadOwnedSamples(t, map[string]string{
			"internal/feature/workspace/table.go": `package workspace
 func Child(n string,x,y int,a,b,c,d,e any){}`,
			"internal/app/panels_checkpoint.go": `package app
 func capture(){}
 func install(){}`,
			"internal/app/workspace_registry.go": strings.Replace(template, test[0], test[1], 1),
		})
		for _, pkg := range pkgs {
			checkWorkspaceAuthority(&r, pkg, pkgs...)
		}
		if test[0] == "" && len(r.Violations) != 0 || test[0] != "" && !strings.Contains(strings.Join(r.Violations, "\n"), "workspace child must bind") {
			t.Fatal(test, r.Violations)
		}
	}
}

func TestWorkspacePhaseCaptureCannotSwapThePendingReading(t *testing.T) {
	for _, args := range []string{"p, p.primary.Next().saved, capturePage", "p, nil, capturePage", "p, p.primary.Next().saved, restore"} {
		pkgs := loadOwnedSamples(t, map[string]string{
			"internal/app/session.go": `package app
 type page struct{primary primarySlot}; type primarySlot struct{};func(primarySlot)Next()struct{saved *int}{panic(0)}
 type tbl struct{}
 func(tbl) Snapshot(*page,*int,func(*page)int){}
 var checkpoints struct{phases tbl}
 func capturePage(*page)int{return 1}
 func restore(*page)int{return 2}
 func pageSnapshot(p *page){checkpoints.phases.Snapshot(` + args + `)}`})
		var r Report
		for _, pkg := range pkgs {
			if pkg.Path == "xggit/internal/app" {
				checkWorkspaceAuthority(&r, pkg, pkgs...)
			}
		}
		if (len(r.Violations) == 0) != (args == "p, p.primary.Next().saved, capturePage") {
			t.Fatal(args, r.Violations)
		}
	}
}

func TestWorkspaceUndoCodecAndProjectionCannotBeCaptured(t *testing.T) {
	packages := loadOwnedSamples(t, map[string]string{
		"internal/app/workspace_undo_codec.go": `package app
 type undoCodec struct{}
 func (undoCodec) EncodePage(){}
 `,
		"internal/app/undo_receipts.go": `package app
 type undoProjection struct{}
 func undoProjectionOf(e int)*undoProjection{return nil}
 `,
		"internal/app/favorites_host.go": `package app
 func Save(e int){_ = undoProjectionOf(e)}
 `,
		"internal/app/helper.go": `package app
 type alternate=undoCodec
 func method(){var v alternate;_=v.EncodePage}
 func load(e int){_ = undoProjectionOf(e)}
 func escape(){_=undoProjectionOf}
 func retain(p *undoProjection){}
 `})
	var r Report
	for _, pkg := range packages {
		if pkg.Path == "xggit/internal/app" {
			checkWorkspaceAuthority(&r, pkg, packages...)
		}
	}
	got := strings.Join(r.Violations, "\n")
	for _, expected := range []string{"helper.go: undoCodec", "helper.go:method EncodePage", "helper.go:load undoProjectionOf", "helper.go:escape undoProjectionOf", "helper.go:retain undoProjection", "favorites_host.go:Save undoProjectionOf"} {
		if !strings.Contains(got, expected) {
			t.Fatal(expected, got)
		}
	}
	if len(r.Violations) != 6 {
		t.Fatal(got)
	}
}
