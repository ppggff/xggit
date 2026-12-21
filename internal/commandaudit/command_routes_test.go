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
		{"escape.go", `type View struct{Prepared *preparedCommand}`},
		{"escape.go", `func helper(){contract:=e.kernel.effectContract;_ = contract}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){switch d.handler{case handleAuxiliary:a.hidden()}}`},
		{"ui_command_execution.go", `func(a *App)executeUICommand(){if d.handler==handleMissing{hidden()}}`},
		{"escape.go", `func(a *App)validateCommandTarget(){}`},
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
		{"command_contracts.go", `type UICommandStateContract struct{Owner *App}`},
		{"command_contracts.go", `type UICommandResultContract struct{Apply func()}`},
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
	registry := `package app
 type commandHandler string
 const handleQuery commandHandler="query:ui.state"
 type commandAdmission string
 const admitForeground commandAdmission="foreground"
 type commandUndo string
 const undoNone commandUndo="none"
 type commandAvailability string
 const availableObservation commandAvailability="observation"
 type commandStateContract string
 const stateObservation commandStateContract="observation"
 type commandResultContract string
 const resultObservation commandResultContract="observation"
 `
	route := `package app
 func buildFormalCommandRoutes()map[commandHandler]commandRoute{return map[commandHandler]commandRoute{
 handleQuery:{results:[]commandResultContract{resultObservation},accepts:commandIDs("demo.query"),query:func(a *App,before Snapshot,args arguments)(any,*UICommandError){return before,nil}},
 }}
 `
	for _, declaration := range []string{
		`def("demo.query",handleQuery,admitForeground,undoNone,"Missing lifecycle")`,
		`def("demo.query",handleQuery,admitForeground,undoNone,contract(missingAvailability,stateObservation,resultObservation),"Missing availability")`,
		`def("demo.query",handleQuery,admitForeground,undoNone,contract(availableObservation,missingState,resultObservation),"Missing state")`,
		`def("demo.query",handleQuery,admitForeground,undoNone,contract(availableObservation,stateObservation,missingResult),"Missing result")`,
	} {
		root := t.TempDir()
		writeSource(t, root, "command_registry.go", registry)
		writeSource(t, root, "command_routes.go", route)
		writeSource(t, root, "new_commands.go", "package app\nfunc definitions(){"+declaration+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := strings.Join(Check(r, reviewed(r)), "\n")
		if strings.Contains(issues, "lacks an implemented handler") || !strings.Contains(issues, "lacks availability/state/effect/task/recovery contracts") {
			t.Fatal("valid route hid missing lifecycle contract", declaration, issues)
		}
	}
}
