package commandaudit

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestCLIStateAndDispatchStayWithTheirOwners(t *testing.T) {
	refused := []string{
		"a.automation.state=other.State{}", "copy:=a;copy.commands.revision=other.Revision{}",
		"ptr:=&a.automation.state;_=ptr", "ptr:=&a.commands.revision;_=ptr",
		"var ptr *other.State; *ptr=other.State{}", "var ptr *other.Revision;*ptr=other.Revision{}",
		"a.automation.refs=other.ReferenceBook{}", "ptr:=&a.automation.refs;_=ptr",
		"a.automation.refs.Selection()", "f:=a.automation.refs.Remember; f()", "a.automation.refs.Reference()", "a.automation.refs.Sources()",
		"var r other.SourceRead; r.Prepare()", "var r other.SourceRead; r.Read()", "var r other.SourceRead; r.Respond()",
		"var p other.Excerpts; p.Prepare()", "var p other.Excerpts; p.Read()", "var p other.Excerpts; p.Publish()",
		"var todo other.Todos;todo.Execute()",
		"a.automation=automationRuntime{}", "a.commands=uiCommandRuntime{}",
		"a.automation.state.WithReport()", "alias:=a.automation.state;alias.WithoutContent()",
		"a.commands.revision.Observe()", "f:=a.change.Apply;f()", "a.change.Apply()",
		"a.observeRevision()", "fn:=a.observeRevision;fn()",
		"_=observations", "_=&observations.page", "observations=stateSummaries{}",
		"observations.page=other.Register()", "observations.page.Fill()", "f:=observations.page.Fill;f()",
		"automationRoutes=other.NewDispatcher()", "automationRoutes.Read()", "_=&automationRoutes",
		"automationUI=other.RegisterUI()", "f:=automationUI.Execute;f()", "automationUI.Execute()",
		"_=cliViewSummaries", "cliViewSummaries.Fill()", "t:=other.Table{};t.Fill()",
		"_=other.Register", "_=other.NewDispatcher", "_=other.RegisterUI", "_=other.Table.Fill",
		"var d other.Dispatcher;d.Query()", "var u other.UIRoutes;u.Execute()",
	}
	allowed := []string{"a.automation.state.Groups()", "a.automation.state.Mark()", "a.automation.state.ReportVisible()"}
	var code strings.Builder
	code.WriteString(`package app
 import other "xggit/internal/feature/cli"
 type automationRuntime struct{state other.State; refs other.ReferenceBook}
 type uiCommandRuntime struct{revision other.Revision}
 type App struct{automation automationRuntime;commands uiCommandRuntime;change other.Change}
 `)
	for i, body := range slices.Concat(refused, allowed) {
		fmt.Fprintf(&code, "func case%d(a *App){%s}\n", i, body)
	}
	var report Report
	// The State, Revision and Change fixtures are supplied by the controller
	// inventory. The registry fixture exercises aliases and ownership by object.
	sources := map[string]string{
		"internal/feature/cli/records.go": `package cli
 type Table struct{}
 func(Table)Fill(){}
 func Register()Table{return Table{}}
 type UIRoutes struct{}
 func(UIRoutes)Execute(){}
 func RegisterUI()UIRoutes{return UIRoutes{}}
 type Dispatcher struct{}
 func(Dispatcher)Read(){}
 func(Dispatcher)Query(){}
 func NewDispatcher()Dispatcher{return Dispatcher{}}
 `,
		"internal/app/automation_routes.go": `package app
 import protocol "xggit/internal/feature/cli"
 var automationRoutes protocol.Dispatcher
 var automationUI protocol.UIRoutes
 var cliViewSummaries protocol.Table
 func init(){
  automationRoutes=protocol.NewDispatcher()
  automationUI=protocol.RegisterUI()
  cliViewSummaries=protocol.Register()
 }
 `,
		"internal/app/ui_summaries.go": `package app
 import protocol "xggit/internal/feature/cli"
 type stateSummaries struct{ page protocol.Table }
 var observations stateSummaries
 func init(){observations.page=protocol.Register()}
 `,
		"internal/app/ui_state.go": `package app
 func(a *App)observeState(){observations.page.Fill();a.observeRevision()}
 `,
		"internal/app/ui_command_types.go": `package app
 func(a *App)observeRevision(){a.commands.revision.Observe()}
 `,
		"internal/app/automation.go": `package app
 func(a *App)queryAutomation(){automationRoutes.Query()}
 func(a *App)readAutomation(){automationRoutes.Read()}
 `,
		"internal/app/cli_ui.go": `package app
 func(a *App)executeCLIUI(){automationUI.Execute()}
 `,
		"internal/app/cli_ui_state.go": `package app
 func(a *App)cliUIState(){cliViewSummaries.Fill()}
 `,
		"internal/app/widget.go": code.String(),
	}
	checkFeatureControllers(&report, loadControllers(t, sources))
	issues := strings.Join(report.Violations, "\n") + "\n"
	for i, body := range slices.Concat(refused, allowed) {
		if strings.Contains(issues, fmt.Sprintf("widget.go:case%d\n", i)) != (i < len(refused)) {
			t.Error("unexpected authority for", body)
		}
	}
	for _, issue := range report.Violations {
		if !strings.Contains(issue, "widget.go:case") {
			t.Error(issue)
		}
	}
}
func TestCLIRegistryRejectsEscapesInsideApprovedFunctions(t *testing.T) {
	const source = `package cli
 type Table struct{}
 func (Table) Fill(){}
 func Register()Table{return Table{}}
 type Dispatcher struct{}
 func(Dispatcher)Query(){}
 func(Dispatcher)Read(){}
 func NewDispatcher()Dispatcher{return Dispatcher{}}
 `
	files := map[string]string{
		"internal/feature/cli/registration.go": source,
		"internal/app/automation_routes.go": `package app
   import bridge "xggit/internal/feature/cli"
   var automationRoutes bridge.Dispatcher
   func init(){
    automationRoutes=bridge.Dispatcher{}
    extra:=bridge.NewDispatcher()
    _=extra
   }`,
		"internal/app/automation.go": `package app
   func (a *App)queryAutomation(){automationRoutes.Read()}
   func (a *App)readAutomation(){f:=automationRoutes.Read; f()}`,
		"internal/app/ui_summaries.go": `package app
   import bridge "xggit/internal/feature/cli"
   type stateSummaries struct{page bridge.Table}
   var observations stateSummaries
   func init(){observations.page=bridge.Table{}}`,
		"internal/app/ui_state.go": `package app
   type App struct{}
   func(*App)observeRevision(){}
   func(a *App)observeState(){
    go observations.page.Fill()
    defer observations.page.Fill()
    f:=func(){ observations.page.Fill() };f()
    observe:=a.observeRevision;observe()
    go a.observeRevision()
   }`,
	}
	var report Report
	checkFeatureControllers(&report, loadControllers(t, files))
	for key, count := range map[string]int{"automation_routes.go:init": 2, "automation.go:*App.queryAutomation": 1, "automation.go:*App.readAutomation": 1, "ui_summaries.go:init": 1, "ui_state.go:*App.observeState": 5} {
		seen := 0
		for _, issue := range report.Violations {
			if strings.HasSuffix(issue, key) {
				seen++
			}
		}
		if seen < count {
			t.Errorf("accepted a CLI registry escape in %s: %v", key, report.Violations)
		}
	}
}
