package commandaudit

import (
	"strings"
	"testing"
)

func TestCommandRoutesCannotLeakToUIRestoreOrHelpers(t *testing.T) {
	for _, tc := range []struct{ file, source string }{
		{"escape.go", `var route=formalCommandRoutes[key]`},
		{"escape.go", `func helper(){run:=d.formalRoute.prepare;_ = run}`},
		{"restore.go", `func restore(){prepareTypedCommand(a,intent,start,apply,invocation)}`},
		{"escape.go", `type Copy struct{Action *preparedAction}`},
		{"escape.go", `type View struct{Prepared *preparedCommand}`},
		{"escape.go", `func helper(){contract:=e.Kernel.EffectContract;_ = contract}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){switch d.handler{case handleAuxiliary:a.hidden()}}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){if d.handler==handleMissing{hidden()}}`},
		{"escape.go", `func(a *App)validateCommandTarget(){}`},
		{"ui_commands.go", `func replace() { _ = commandRoute{prepare: other} }`},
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
