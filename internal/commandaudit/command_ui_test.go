package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandBoundaryRejectsOwnersCallbacksAndOldExecutionUI(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/commandui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/commandui/helper.go", `import d "xggit/internal/commanddefs";var store *d.Store`, "imports authority"},
		{"internal/commandui/helper.go", `func New(owner func())*Runtime{return nil}`, "API permits hidden authority"},
		{"internal/commandui/helper.go", `func(r *Runtime)Panel(c *ui.Context,frame commandview.Snapshot,hidden map[string]string)Report{return Report{}}`, "API permits hidden authority"},
		{"internal/commandui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/commandui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/commandui/helper.go", `type Hidden struct{Owner *editor.State}`, "projection or report leaks authority field"},
		{"internal/commandui/helper.go", `type Report struct{Owner map[string]string}`, "projection or report leaks authority field"},
		{"internal/commandui/helper.go", `type Hidden = App`, "UI aliases authority"},
		{"internal/commandui/helper.go", `func helper(c *Context){_=c.Services().OpenURL}`, "executes outside semantic port"},
		{"internal/commandui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/commandui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/commandui/body.go", `func(r *pane)bodyView(){return editor.View(c,owner)}`, "fixed native identity missing"},
		{"internal/commandui/reading.go", `func(r *Runtime)SourceOutcome(out commandview.SourceOutcome)bool{return true}`, "fixed native identity missing"},
		{"internal/commandview/helper.go", `type Values struct{Owner *App}`, "projection or report leaks authority field"},
		{"internal/commandview/snapshot.go", `func (p Panel) Gesture(kind ActionKind) string { return p.Scene }`, "fixed native identity missing"},
		{"internal/commandui/panel.go", `func(r *Runtime)Panel(c *ui.Context,frame commandview.Snapshot)Report{_=c.Key(panel.Scene);return Report{}}`, "fixed native identity missing"},
		{"internal/app/command_projection.go", `func(a *App)projectCommandPanel(){seen:=a.commandPanelObservation(); expected:=a.uiStateToken()}`, "original owner or native edit guard missing"},
		{"internal/app/command_projection.go", `func(a *App)commandExecutionContext(){
			observed:=a.observeState(observeForPanel)
			form,revision:=state.CommandForm,state.Token
			dependencies:=a.operationTargets(p,state,v.ResultToken,list)
			observed.State=state.commandTargets()
			addressed:=dependencies.scope(&observed)
			v.ChoiceToken=addressed
			return panelProjection{report:dependencies.report,revision:revision}
		}`, "original owner or native edit guard missing"},
		{"internal/feature/palette/actions.go", `func(t *ReportTargets)Accepts(live *ReportTargets, kind commandview.ActionKind)bool{return true}`, "original owner or native edit guard missing"},
		{"internal/feature/palette/actions.go", `func(t *ReportTargets)Current(live *ReportTargets, r *commandui.Report)bool{return t.Library==live.Library}`, "original owner or native edit guard missing"},
		{"internal/commandview/helper.go", `type Hidden struct{Owner *ui.Theme}`, "projection or report leaks authority field"},
		{"internal/commandview/snapshot.go", `func(s Snapshot)Values()Values{return s.values}`, "clone or fixed native identity missing"},
		{"internal/commandview/snapshot.go", `func cloneValues(v Values)Values{return v}`, "clone or fixed native identity missing"},
		{"internal/app/command_host.go", `func(a *App)commandConsoleView(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/command_host.go", `func(a *App)commandConsoleView(c *Context){a.commandPanel.open=false}`, "assembly writes business state"},
		{"internal/app/command_host.go", `func(a *App)commandConsoleView(c *Context){ui.Button(c,"x").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/command_host.go", `func(a *App)consumeCommandReport(){a.ExecuteUICommand(request)}`, "original owner or native edit guard missing"},
		{"internal/app/command_host.go", `func(a *App)acceptCommandSource(){a.invokeCommand("commands.definition.draft","button",args)}`, "original owner or native edit guard missing"},
		{"internal/feature/palette/component_reading.go", `func PlacedReading(){return readingcontrol.Placed(current,observed),nil}`, "command placement guard missing"},
		{"internal/feature/palette/component_reading.go", `func EditOutcome(){out.InputVersion=1;return out}`, "native identity guard missing"},
		{"internal/feature/palette/component_reading.go", `func MatchesEdit(){return body.Identity==original.Identity}`, "native identity guard missing"},
		{"internal/feature/palette/component_reading.go", `func MatchesBody(){return reading.Identity==identity}`, "native identity guard missing"},
		{"internal/app/command_component_reading.go", `func(a *App)installCommandComponentReading(){draft.Reading=value}`, "original owner or native edit guard missing"},
		{"internal/app/command_component_reading.go", `func(a *App)installCommandComponentReading(){a.prefs.Theme="hidden";helper(a)}`, "component installer writes business state"},
		{"internal/app/old.go", `func(a *App)definitionCall(){}`, "retired business text binding"},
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
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := strings.Join(Check(report, reviewed(report)), "\n")
		if !strings.Contains(issues, tc.want) {
			t.Fatal("review concealed command authority", tc.source, issues)
		}
	}
}
