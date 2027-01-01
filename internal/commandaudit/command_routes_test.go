package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandRoutesCannotLeakToUIRestoreOrHelpers(t *testing.T) {
	for _, tc := range []struct{ file, source string }{
		{"escape.go", `var route=formalCommandRoutes[key]`},
		{"escape.go", `var forge = UICommandRequest.asUserIntent`},
		{"escape.go", `func helper(){e.CommitRelated("activity",old,now,changes,install)}`},
		{"escape.go", `func helper(){_=r.WithRelatedEffect(x)}`},
		{"escape.go", `func helper(){e.BeforeSuccess=apply}`},
		{"escape.go", `func helper(){e.RequireRelated("toolbar",effect)}`},
		{"ui_command_panel.go", `func restore(){r.asUserIntent()}`},
		{"escape.go", `func restore(){x:=commandCapture{userIntent:true}}`},
		{"escape.go", `func restore(){r.IntentID="old"}`},
		{"escape.go", `func restore(){x:=authenticatedCommand}`},
		{"escape.go", `func restore(){x:=commandCapture{caller:other}}`},
		{"escape.go", `func restore(){x:=commandCapture{true,other,nil,r}}`},
		{"escape.go", `func restore(){r.capture.caller = other}`},
		{"escape.go", `func helper(){run:=d.formalRoute.prepare;_ = run}`},
		{"restore.go", `func restore(){prepareTypedCommand(a,intent,start,apply,invocation)}`},
		{"escape.go", `type Copy struct{Action *preparedAction}`},
		{"escape.go", `type View struct{Prepared *preparedCommand}`},
		{"escape.go", `func helper(){contract:=e.Kernel.EffectContract;_ = contract}`},
		{"command_form_reading.go", `func historyForms(r commandForms){r["history.load"]=commandForm{}}`},
		{"escape.go", `func bypass(){forms:=buildCommandForms();_ = forms}`},
		{"escape.go", `var escaped addForm`},
		{"ui_command_panel.go", `func change(){d.form=commandForm{direct:true}}`},
		{"command_form_tools.go", `func adjust(){d.form=commandForm{reversible:true}}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){switch d.handler{case handleAuxiliary:a.hidden()}}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){if d.handler==handleMissing{hidden()}}`},
		{"escape.go", `func(a *App)validateCommandTarget(){}`},
		{"ui_commands.go", `func replace(){_=commandSummary{ID:"forged"}}`},
		{"command_registry.go", `func commandObservationDefinition(){_=commandDefinition{handler:h}}`},
		{"ui_commands.go", `func replace() { _ = commandRoute{prepare: other} }`},
		{"command_domain_route.go", `func commandTarget(){pages.OtherCommand()}`},
		{"command_routes.go", `func lifecycleInvocation(){pages.Open()}`},
		{"command_domain_route.go", `func replace() { _ = commandRoute{query: other} }`},
		{"command_registry.go", `func init(){ _ = commandRoute{query: other} }`},
		{"command_routes.go", `var later *App`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){return a,nil}}}`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){return a.UICommandResult,nil}}}`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){return a.actions,nil}}}`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){return func(){a.UICommandResult(id)},nil}}}`},
		{"command_routes.go", `import "os";func hidden(){os.WriteFile(path,data,0600)}`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){a.ExecuteUICommand(request);return before,nil}}}`},
		{"command_routes.go", `func buildFormalCommandRoutes(){route{query:func(a *App,before Snapshot,args arguments)(any,error){apply:=a.ExecuteUICommand;apply(request);return before,nil}}}`},
		{"command_availability.go", `func availableNew(a *App,d definition)string{a.prefs.Sidebar=false;return ""}`},
		{"command_availability.go", `func availableNew(a *App,d definition)string{hiddenWriter(a);return ""}`},
		{"command_availability.go", `func availableNew(){p.historyFilter()}`},
		{"command_availability.go", `func buildCommandAvailabilityProfiles(){other.historyFilter()}`},
		{"command_availability.go", `func buildCommandAvailabilityProfiles(){p.historyFilter(args)}`},
		{"command_contracts.go", `type UICommandContract struct{Owner *App}`},
		{"command_contracts.go", `type resultContracts struct{Apply func()}`},
		{"command_contracts.go", `func info(){hiddenBusiness()}`},
	} {
		root := t.TempDir()
		writeSource(t, root, tc.file, "package app\n"+tc.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "registered route") {
			t.Fatal("matching reviews authorized escaped registry", tc)
		}
	}
}

func TestRegisteredLifecycleContractsCannotBeOmittedBehindValidRoute(t *testing.T) {
	for _, declaration := range []string{
		strings.Replace(sampleFeature, "Availability: rules, State: StateID, Result: feature.ResultAuxiliary", "", 1),
		strings.Replace(sampleFeature, "Availability: rules", "Availability: missing", 1),
		strings.Replace(sampleFeature, "State: StateID", "State: missing", 1),
		strings.Replace(sampleFeature, "Result: feature.ResultAuxiliary", "Result: missing", 1),
	} {
		r, _ := scanFeature(t, map[string]string{"internal/feature/sample/sample.go": declaration})
		issues := strings.Join(Check(r, reviewed(r)), "\n")
		if strings.Contains(issues, "lacks an implemented handler") || !strings.Contains(issues, "lacks availability/state/effect/task/recovery contracts") {
			t.Fatal("valid route hid missing lifecycle contract", declaration, issues)
		}
	}
}

func TestContractValidatorsReceiveValuesOnly(t *testing.T) {
	for _, src := range []string{"var commandStateContracts map[string]string", "func helper(){go read()}", "func helper(){s.Run()}", "type C struct{Owner *App}", "import \"os\""} {
		root := t.TempDir()
		writeSource(t, root, "valid.go", fixture)
		if err := os.MkdirAll(filepath.Join(root, "internal", "feature"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "internal", "feature", "contract_validation.go"), []byte("package feature\n"+src), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), "registered route") {
			t.Fatal(src, Check(report, reviewed(report)))
		}
	}
}

func TestAvailabilityChecksCannotExecuteOrWrite(t *testing.T) {
	for _, src := range []string{
		"import \"os\"",
		"func trial(){x.Run()}",
		"func AddRule(){storage[1]=check}",
		"func Reason(){x.value=1}",
		"var cache = map[string]string{}",
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		if err := os.MkdirAll(filepath.Join(root, "internal", "feature"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "internal", "feature", "availability.go"), []byte("package feature\n"+src), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), "registered route") {
			t.Fatal(src, Check(report, reviewed(report)))
		}
	}
}
