package commandaudit

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryBoundaryRejectsWritableProjectionCallbacksAndReceiptBypass(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/historyrow/escape.go", `import "xggit/internal/gitread";func load(){_,_=gitread.Open(nil, "x")}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `type Document struct{Rows []graph.Row}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func(d Document)ColorSlot(i int)int{d.layout.Rows[i].Lane=2;return 2}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func ColorIndex(key string)int{publish(key);return 1}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func(d Document)ParentLink(i int) []int{return nil}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func(d Document)FirstRelatedChild(parent int, flags []uint8)int{flags[0]=1;return 0}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func(d Document)HasChildIndex() []int{return nil}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func(d Document)EdgeWithTarget(i, j int)(graph.Edge, *graph.Row){return graph.Edge{},nil}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `type Document struct{Index *graph.CommitIndex}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `type Document struct{owner *graph.Layout}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `type Document struct{Layout graph.Layout}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func unexpected(){_ = graph.IndexCommits(nil)}`, "row document escapes detached values"},
		{"internal/historyrow/escape.go", `func FromPublished(rows []graph.Row, owner *App) Document{return Document{}}`, "row document escapes detached values"},
		{"internal/historyview/commit_rows.go", `func NewCommitRows(d historyrow.Document,style CommitStyle,b map[string][]Badge) Snapshot{style.Shared=maps.Clone(style.Shared);return Snapshot{}}`, "comparison styling shares mutable row state"},
		{"internal/historyview/commit_rows.go", `func NewCommitRows(d historyrow.Document, f func()) Snapshot{return Snapshot{}}`, "API permits hidden authority"},
		{"internal/historyui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/historyui/helper.go", `import "os";func f(){os.ReadFile("x")}`, "imports authority"},
		{"internal/historyui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/historyui/helper.go", `type Hidden struct{Owner *ui.ListState}`, "projection or report leaks authority field"},
		{"internal/historyui/helper.go", `import "xggit/internal/viewui";type pane struct{focus viewui.FocusGroup}`, "projection or report leaks authority field"},
		{"internal/historyui/helper.go", `func(r *Runtime)Source(scene string,owner *App)ReadingSource{return ReadingSource{}}`, "API permits hidden authority"},
		{"internal/historyui/helper.go", `type ReadingSource struct{Runtime *Runtime}`, "projection or report leaks authority field"},
		{"internal/historyui/helper.go", `func(r *Runtime)Render(c *ui.Context,s historyview.Snapshot,callback func())Report{return Report{}}`, "API permits hidden authority"},
		{"internal/historyui/helper.go", `import h "xggit/internal/historycommand";func f(){_=h.Bind}`, "renderer constructs command callbacks"},
		{"internal/historyui/helper.go", `func(p *pane)f(){callback:=p.commands.Select;_=callback}`, "renderer aliases command authority"},
		{"internal/historyui/helper.go", `func(p *pane)f(){_=p.list.Window().Services()}`, "executes outside semantic port"},
		{"internal/historyview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/historyview/helper.go", `func(s Snapshot)Values()Values{return s.values}`, "projection clone missing"},
		{"internal/historyview/snapshot.go", `func(s Snapshot)ReadingIdentity()(string,bool,Reading){return "",false,s.values.Reading}`, "reading identity exposes mutable projection"},
		{"internal/historyview/find.go", `import "regexp";func(s Snapshot)WithFind(m *regexp.Regexp)Snapshot{return s}`, "API permits hidden authority"},
		{"internal/historyview/find.go", `import "xggit/internal/viewui";func f(){_=viewui.TextInput}`, "find model uses unreviewed view primitive"},
		{"internal/historycommand/helper.go", `func Execute(id string,args any)Result{return Result{}}`, "command port exposes generic execution"},
		{"internal/historycommand/helper.go", `type Client struct{Execute func(string)Result}`, "command port retains extra capability"},
		{"internal/app/helper.go", `import h "xggit/internal/historycommand";func f(){_=h.Bind}`, "command factory escapes Core assembly"},
		{"internal/app/history_reading.go", `func(p *page)historyComponentPose(){return report,true}`, "snapshot primitive source guard missing"},
		{"internal/app/history_host.go", `func(a *App)installHistoryComponentReading(){p.historyPosition=report.Reading.Position}`, "original command or receipt guard missing"},

		{"internal/feature/history/resume.go", `func(v SavedReading)WithReport(){v.GraphX=native.GraphX}`, "snapshot primitive version guard missing"},
		{"internal/feature/history/resume.go", `func(v SavedReading)WithReport(){v.Columns=native.Columns}`, "snapshot saves native business preview"},
		{"internal/app/history_checkpoint.go", `func captureHistoryPosition(p *page){v.Columns=native.Reading.Columns}`, "snapshot saves native business preview"},
		{"internal/app/history_reading.go", `func(p *page)captureHistoryComponentPose(){p.draft=hidden}`, "release primitive writes business state"},
		{"internal/app/history_reading.go", `func(a *App)historyView(){helper(a)}`, "assembly calls unbounded helper"},
		{"internal/app/history_reading.go", `func(a *App)historyView(){p.draft=hidden}`, "assembly writes business state"},
		{"internal/app/history_reading.go", `func(a *App)historyView(){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/history_command_port.go", `func(b *historyCommandBridge)selectIntent(){return accepted}`, "original command or receipt guard missing"},
		{"internal/app/history_host.go", `func(a *App)consumeHistoryReport(){a.ExecuteUICommand(request)}`, "original command or receipt guard missing"},
		{"internal/app/escape.go", `func mutate(p *page) { p.timeline = p.timeline.WithRow(1) }`, "Page part changes outside its owner"},
		{"internal/app/escape.go", `func mutate(p *page) { keep:=&p.timeline; *keep=other }`, "Page part escapes its owner"},
		{"internal/app/escape.go", `func mutate() historyPageState { return historyPageState{timeline: replacement} }`, "Page part changes outside its owner"},
		{"internal/app/history_reading.go", `func(p *page)captureHistoryComponentPose(){p.timeline=p.timeline.WithRow(1)}`, "Page part changes outside its owner"},
		{"internal/app/escape.go", `func mutate(h *historyHost){h.InstallSelection(other)}`, "Page part changes for a command"},
		{"internal/feature/history/escape.go", `func bypass(){f:=historyread.ReadWindow;f(ctx,repo,req)}`, "history reader escapes original worker"},
		{"internal/feature/history/location.go", `func(v Location)Read(){scope.Refreshed(ctx,fresh)}`, "history read guard missing location.go:Read: fresh.Identity()"},
		{"internal/feature/history/read.go", `func(s State)PrepareRead(){v.Index.CanReuseSummaries(repo,nil)}`, "history read guard missing read.go:PrepareRead: v.Index.CanReuseSummaries(repo, v.Binding)"},
		{"internal/app/old.go", `func bindHistorySelection(){}`, "retired native business renderer"},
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
				t.Fatal("review concealed history authority", issues)
			}
		})
	}
}

func TestHistoryWorkerChangesRequireTheOriginalOwner(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/feature/history/suspension.go": "package history\ntype Suspension struct{}",
		"internal/app/helper.go": `package app
 import "xggit/internal/feature/history"
 type page struct {scan history.Tracker;messages history.Enrichment;pause history.Suspension;next history.NextRead;versions history.FindVersions}
 func replace(p *page){p.scan=history.Tracker{}}
 func replaceAlias(s *history.Suspension){*s=history.Suspension{}}
 func leak(p *page)*history.Enrichment{return &p.messages}
 func fakeIntent(p *page){p.versions.Requested()}
 func wipeVersion(p *page){p.versions=history.FindVersions{}}
 func advanceNext(p *page){p.next.Advance()}
 func replaceNext(p *page){p.next=history.NextRead{}}
 func leakNext(p *page)*history.NextRead{return &p.next}
 func requeue(p *page){p.scan.WithStep()}
 func interrupt(p *page){p.messages.Interrupted()}
 func bypass(){history.Canceled()}`,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	got := strings.Join(r.Violations, "\n") + "\n"
	for _, fn := range []string{"replace", "replaceAlias", "leak", "fakeIntent", "wipeVersion", "advanceNext", "replaceNext", "leakNext", "requeue", "interrupt", "bypass"} {
		if !strings.Contains(got, ":"+fn+"\n") {
			t.Errorf("unprotected worker operation %s: %s", fn, got)
		}
	}
}

func TestHistoryPoseGuardsFollowTheVersionedValues(t *testing.T) {
	for _, sample := range []string{
		`func(v ReadingVersions) Accept(){_ = reading.Position}`,
		`func(s State) AcceptFrame(){return current.Versions.Accept(model,reading,count,comparing,viewport,current.FindReveal,current.RevealSerial)}`,
		`func(s State) WithLivePose()State{if accepted.List{s=s.WithPosition(reading.Position)};if accepted.Graph{s=s.WithGraphX(reading.GraphX)};if accepted.Conditions{s=s.WithQuery(q)};return s}`,
		`func(s State) WithFinalPose(){s=s.WithQuery(q)}`,
		`func(s State) WithFinalPose() State { if native.Version==versions.List{s=s.WithPosition(native.Position)};if native.GraphVersion==versions.Graph{s=s.WithGraphX(native.GraphX)};if native.ConditionVersion==versions.Conditions{s=s.WithQuery(q)};return s }`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "pose.go", "package history;"+sample, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		historyHostSource(&r, "internal/feature/history/pose.go", file)
		if len(r.Violations) == 0 {
			t.Fatal("unchecked native input", sample)
		}
	}
}

func TestHistoryAcknowledgementGuardsRejectUncheckedResults(t *testing.T) {
	for _, sample := range []string{
		`func(a *Acknowledgements) VerifySelection(){_ = result.Sequence != intent.Sequence}`,
		`func(a *Acknowledgements) VerifyMenu() bool{return true}`,
		`func SelectionReceipt(){result.Accepted = true}`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "acknowledgement.go", "package history;"+sample, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		historyHostSource(&r, "internal/feature/history/acknowledgement.go", file)
		if !strings.Contains(strings.Join(r.Violations, " "), "original command or receipt guard missing") {
			t.Fatal("unchecked history result", sample)
		}
	}
}

func TestHistoryMenuRequiresEnabledKeyAndOriginalSelection(t *testing.T) {
	for _, sample := range []string{
		`func OfferMenu(){keys[item.Key]=true}`,
		`func(s MenuScope)Entry(key string){input,permitted=true,true}`,
		`func(s MenuScope)Matches() bool{return s.token==token}`,
		`func ResolveChoice(){GraphSpacing(choice.Value,tr)}`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "menu.go", "package history;"+sample, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		historyHostSource(&r, "internal/feature/history/menu.go", file)
		if !strings.Contains(strings.Join(r.Violations, " "), "original command or receipt guard missing") {
			t.Fatal("unchecked menu scope", sample)
		}
	}
}

func TestHistoryEventsRequireOriginalRowsAndControls(t *testing.T) {
	for _, sample := range []string{
		`func(a NativeAction) Interpret(){return EventPlan{Registered:true},nil}`,
		`func(a NativeAction) RegisteredInput(){_ = draft.Filter()}`,
		`func ConfirmedFocus()bool{return current==expected}`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "events.go", "package history;"+sample, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		historyHostSource(&r, "internal/feature/history/events.go", file)
		if !strings.Contains(strings.Join(r.Violations, " "), "original command or receipt guard missing") {
			t.Fatal("unchecked history event", sample)
		}
	}
}

func TestHistoryProjectionAndAcknowledgementsCannotBeReplaced(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/app/history_projection.go": `package app
			import "xggit/internal/feature/history"
			type page struct{rows history.RowProjection;patterns history.MatchCache}
			type App struct{historyRows history.RowCache;historyProofs history.Acknowledgements}
			func replace(p *page,old history.RowProjection){p.rows=old}
			func rollback(alias *history.RowProjection,old history.RowProjection){*alias=old}
			func leak(p *page)*history.RowProjection{return &p.rows}
			func reset(a *App){a.historyRows=history.RowCache{}}
			func resetPatterns(p *page){p.patterns=history.MatchCache{}}
			func replaceProofs(a *App,other *App){a.historyProofs=other.historyProofs}`,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	got := strings.Join(r.Violations, "\n") + "\n"
	for _, name := range []string{"replace", "rollback", "leak", "reset", "resetPatterns", "replaceProofs"} {
		if !strings.Contains(got, ":"+name+"\n") {
			t.Errorf("unprotected history cache change %s: %s", name, got)
		}
	}
}
