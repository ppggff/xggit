package commandaudit

import (
	"strings"
	"testing"
)

func TestOnlyTheOwningLifecycleCanInstallCommandWindowValues(t *testing.T) {
	judgeControllers(t, "internal/app/caller.go", `
 package app
 import (
 "xggit/internal/feature/palette"
 "xggit/internal/feature/sequence"
 )
 func(*App) dismissCommandWindow(string,uint64){}
 func(*App) yieldCommandWindow(string){}
 func(*App) newSequenceFrame(){}
 func(*App) executeSequenceLeaf(){}
 func(*App) finishSequenceRun(){}
 func(*App) showCommandPanel(uint64){}
 func(*App) installCommandReading(string,string,int){}
 type uiCommandPanel struct{palette.State}
 type definitionRuntime struct{palette.Book}
 type sequenceRuntime struct{history sequence.State}
 type App struct{
 panel uiCommandPanel
 library palette.Library
 defs definitionRuntime
 run sequenceRuntime
 change *palette.Change
 driver *sequence.Driver
 }
 `,
		[]string{
			"a.dismissCommandWindow(\"commands\",1)", "a.yieldCommandWindow(\"commands\")",
			"a.newSequenceFrame()", "a.executeSequenceLeaf()", "a.finishSequenceRun()",
			"a.showCommandPanel(2)", "f:=a.showCommandPanel; f(2)",
			"a.installCommandReading(\"definition\",\"x\",0)",
			"a.panel.State=b.panel.State",
			"a.library=b.library",
			"a.defs.Book=b.defs.Book",
			"a.run.history=b.run.history",
			"a.panel=b.panel",
			"a.defs=b.defs",
			"a.run=b.run",
			"p:=&a.panel;*p=b.panel",
			"p:=&a.defs.Book;_=p",
			"_=&a.library",
			"_=&a.run.history",
			"a.panel.Select()", "a.panel.CaptureScroll()", "a.library.CaptureScroll()", "a.panel.WithOutput()", "a.panel.WithResult()",
			"a.defs.WithEntries()", "a.defs.WithDrafts()",
			"a.library.Restore()",
			"a.run.history.WithCompleted()", "a.run.history.WithFinished()",
			"a.driver.Start()", "a.driver.Stop()", "a.driver.Drive()", "a.driver.Capture()", "a.driver.Schedule()", "d:=a.driver;d.Drive()",
			"a.change.Persist()",
			"a.change.Apply()",
		},
		[]string{"a.panel.Open()", "a.library.Save()", "a.run.history.Result()", "a.defs.Draft()"})
}

func TestCommandWindowUsesTheDeclarationForNewIDs(t *testing.T) {
	pkgs := loadControllers(t, map[string]string{
		"internal/app/panel_open_commands.go": `
 package app
 func applyPanelOpen(selected string) bool { return selected == "extension.lookup" }
 `,
		"internal/app/navigation_input_commands.go": `
 package app
 func navigatorActivation(selected string) bool { switch selected {case "extension.lookup":return true};return false }
 `,
		"internal/feature/palette/use.go": `
 package palette
 import text "strings"
 const key="extension.lookup"
 func literal(id string)bool{return id=="extension.lookup"}
 func indirect(id string)bool{return key!=id}
 func family(id string)bool{return text.HasPrefix(id,"extension.")}
 func dispatch(id string){switch id{case key:}}
 func schema(id string,lookup func(string)bool)bool{return lookup(id)}
 func register(add func(string)){add("extension.lookup")}
 func user(id string)bool{return text.HasPrefix(id,"user.")}
 `,
		"internal/feature/sequence/use.go": `
 package sequence
 func hidden(id string)bool{return id=="extension."+"lookup"}
 func valid(id,expected string)bool{return id==expected}
 `,
	})
	var r Report
	r.Commands = []Command{{ID: "extension.lookup"}}
	if err := checkCommandConsumers(&r, t.TempDir(), pkgs); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(r.Violations, "\n")
	for _, name := range []string{"literal", "indirect", "family", "dispatch", "hidden", "applyPanelOpen", "navigatorActivation"} {
		if !strings.Contains(all, ".go:"+name) {
			t.Fatal(name, all)
		}
	}
	if len(r.Violations) != 7 {
		t.Fatal(all)
	}
}

func TestWindowsKeepHistoryAndSectionInstallationAtTheirOwners(t *testing.T) {
	judgeControllers(t, "internal/app/helper.go", `
package app
import "xggit/internal/feature/panels"
type App struct{notes panels.State; section panels.Management; change panels.HistoryChange}
`, []string{
		"a.notes=panels.State{}", "_=&a.notes", "a.notes.Observe()", "a.notes.Restore()", "a.notes.Read()", "a.notes.Feedback()", "a.change.Apply()",
		"a.section=panels.Management{}", "a.section.Show()", "a.section.AfterReport()", "a.section.Failed()",
	}, []string{"a.notes.Active()", "a.notes.Summary()", "a.notes.Save()", "a.change.Effect()", "a.section.Section()"})
}

// A new command cannot add a parallel dispatch decision to the shared
// adapters. Include a typed string constant, not only direct literals.
func TestAdmissionAndActivationUseTheRegisteredPolicy(t *testing.T) {
	names := []string{"executeUICommand", "applyAuxiliary", "applyWindowIntent", "publishWindowIntent", "loadMessageIntent", "OpenMessage", "navigatorCandidateIdentity", "lifecycleInvocation", "buildCommandAvailabilityProfiles"}
	var code strings.Builder
	code.WriteString("package app\nconst newID = \"extension.open\"\n")
	for _, name := range names {
		code.WriteString("func " + name + "(id string) bool {return id==newID}\n")
	}
	pkgs := loadControllers(t, map[string]string{"internal/app/helper.go": code.String()})
	r := Report{Commands: []Command{{ID: "extension.open"}}}
	if err := checkCommandConsumers(&r, t.TempDir(), pkgs); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(r.Violations, "\n")
	for _, name := range names {
		if !strings.Contains(all, "helper.go:"+name) {
			t.Error(name, all)
		}
	}
}

func TestSequenceCallbacksStayWithTheAdmittedDriver(t *testing.T) {
	judgeControllers(t, "internal/app/caller.go", `
 package app
 type App struct{bridge sequenceBridge}
 type sequenceBridge struct{}
 func(sequenceBridge)CancelChild(){}
 func(sequenceBridge)Committed(){}
 func(sequenceBridge)CloseFrame(){}
 func(sequenceBridge)Invoke(){}
 `, []string{"a.bridge.CancelChild()", "a.bridge.Committed()", "f:=a.bridge.CloseFrame;f()", "var h interface{Invoke()}=a.bridge;h.Invoke()"}, nil)
	judgeControllers(t, "internal/feature/sequence/other.go", `
 package sequence
 type Coordinator interface{Invoke();CancelChild();CloseFrame();Complete()}
 type App struct{h Coordinator}
 `, []string{"a.h.Invoke()", "a.h.CancelChild()", "a.h.CloseFrame()", "f:=a.h.Complete;f()"}, nil)
}

func TestActiveSequenceCannotBeOverwrittenThroughAnAlias(t *testing.T) {
	judgeControllers(t, "internal/app/shortcut.go", `
 package app
 import "xggit/internal/feature/sequence"
 type commandSequenceRun struct{ driver *sequence.Driver }
 type App struct{run *commandSequenceRun}
 `, []string{
		"a.run.driver=b.run.driver",
		"*a.run.driver=sequence.Driver{}",
		"p:=a.run.driver;*p=*b.run.driver",
		"type alias=sequence.Driver;var p *alias;*p=alias{}",
		"p:=&a.run.driver;*p=b.run.driver",
		"*a.run=commandSequenceRun{}",
		"a.run=b.run",
	}, []string{"p:=a.run.driver;_ = p", "a.run.driver.Snapshot()"})
}
