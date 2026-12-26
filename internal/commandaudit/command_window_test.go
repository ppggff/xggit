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
 type uiCommandPanel struct{palette.State}
 type definitionRuntime struct{palette.Book}
 type sequenceRuntime struct{history sequence.State}
 type App struct{
 panel uiCommandPanel
 library palette.Library
 defs definitionRuntime
 run sequenceRuntime
 change *palette.Change
 }
 `,
		[]string{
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
			"a.panel.Select()",
			"a.defs.WithEntries()", "a.defs.WithDrafts()",
			"a.library.Restore()",
			"a.run.history.WithCompleted()",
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
