package app

import (
	"testing"
	"xggit/internal/feature/palette"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
)

func TestCommandUIExternalABACannotReauthorizeUnpublishedNativeInput(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	source := palette.Source(d)
	a.commandUI = commandui.New()
	consume := true
	tt := ui.NewTester(func(c *ui.Context) {
		frame := a.commandProjection(c, true)
		report := a.commandUI.Library(c, frame.model)
		if consume {
			if err := a.consumeCommandReport(frame, report); err != nil {
				t.Fatal(err)
			}
		}
	}, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	consume = false
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("unpublished old input")
	setDefinitionSource(t, a, d.ID, source+"\n")
	setDefinitionSource(t, a, d.ID, source)
	roots := len(a.commands.order)
	consume = true
	tt.Frame()
	if palette.Source(a.commands.definitions.Draft(d.ID)) != source || len(a.commands.order) != roots {
		t.Fatal("new content identity reauthorized an old native candidate")
	}
}

func TestCommandUIExternalCloseArchivesFinalNativeReading(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	value := definitionReadingForTest(a, d.ID)
	value.Y = 1e9
	installDefinitionReadingForTest(a, d.ID, value)
	a.commandUI = commandui.New()
	tt := ui.NewTester(func(c *ui.Context) {
		frame := a.commandProjection(c, true)
		a.commandUI.Library(c, frame.model)
	}, 1000, 700)
	tt.Frame()
	native, ok := a.commandNativeBody("definition")
	if !ok || native.Reading.Y == value.Y {
		t.Fatal("fixture did not produce a final native clamp", native.Reading.Y)
	}
	roots := len(a.commands.order)
	closed := a.ExecuteUICommand(a.pageCommandRequest("panel.close", `{"panel":"command-library"}`))
	if closed.Status != "completed" || len(a.commands.order) != roots+1 {
		t.Fatal("public close failed", closed)
	}
	saved := a.commands.definitions.snapshotDrafts().Drafts[d.ID]
	if saved.Reading == nil || saved.Reading.Y != native.Reading.Y {
		t.Fatal("external close lost final native pose", saved.Reading, native.Reading.Y)
	}
}

func TestCommandUIExternalCloseArchivesOutputAndRestoresWithoutExecution(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("ui.state")
	a.setCommandPanelResult(cmdexec.Result{CommandID: "ui.state", Status: "completed", Data: "short result"})
	value := palette.ReadingValue(a.commands.panel.Reading())
	value.Y = 1e9
	a.commands.panel.State = a.commands.panel.WithReading(&value)
	a.commands.panel.State = a.commands.panel.WithReaderAction(palette.ReadingValue(a.commands.panel.Reading()), a.commands.panel.Reveal(), false)
	a.commandUI = commandui.New()
	_ = ui.NewTester(func(c *ui.Context) {
		frame := a.commandProjection(c, false)
		a.commandUI.Panel(c, frame.model)
	}, 1000, 700)
	native, ok := a.commandNativeBody("command-output")
	if !ok || native.Reading.Y == value.Y {
		t.Fatal("fixture did not produce final output clamp", native.Reading.Y)
	}
	roots := len(a.commands.order)
	closed := a.ExecuteUICommand(a.pageCommandRequest("panel.close", `{"panel":"commands"}`))
	saved := a.snapshotCommandPanel()
	if closed.Status != "completed" || len(a.commands.order) != roots+1 || saved.Reading == nil || saved.Reading.Y != native.Reading.Y || saved.Open {
		t.Fatal("close lost final output pose", closed.Status, saved.Reading, native.Reading.Y)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(saved)
	if len(b.commands.order) != 0 || b.commands.panel.output != nil || b.snapshotCommandPanel().Reading.Y != native.Reading.Y {
		t.Fatal("closed output restore replayed or lost final pose")
	}
}
