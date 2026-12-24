package app

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui/editor"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/readingcontrol"
)

func TestCommandTextLifetimePreservesUndoOwnerAndRejectsABAReader(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	text := definitionSource(d)
	document := a.definitionText(d)
	lifetime, identity := document.lifetime, document.identity
	old := a.bindReader(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"})
	setDefinitionSource(t, a, d.ID, text+"\n")
	setDefinitionSource(t, a, d.ID, text)
	current := a.definitionText(a.commands.definitions.drafts[d.ID])
	if current != document || current.lifetime != lifetime || current.identity == identity || current.index.String() != text {
		t.Fatal("source lifetime or actual content generation lost")
	}
	if result := old.send("find.open", "test", nil); result.Status != "rejected" {
		t.Fatal("old content acquired later equal text", result)
	}
	before := definitionReadingForTest(a, d.ID)
	before.Selections = []editor.Selection{{Anchor: len(text), Head: len(text)}}
	installDefinitionReadingForTest(a, d.ID, before)
	serial := a.commands.definitions.drafts[d.ID].bodyFocusSerial
	setDefinitionSource(t, a, d.ID, `{"name":"short","steps":[{"command":"ui.state"}]}`)
	saved := a.commands.definitions.snapshotDrafts().Drafts[d.ID]
	if saved.Reading == nil || saved.Reading.Selections[0].Head > len(*saved.Source) || a.commands.definitions.drafts[d.ID].bodyFocusSerial != serial {
		t.Fatal("unmounted source saved an invalid pose or requested focus", saved.Reading)
	}
}

func commandTextFixture(path string, data []byte) *commandText {
	return newCommandText(path, string(data))
}
func definitionReadingForTest(a *App, id string) stdreader.ReadingState {
	return commandReadingValue(a.commands.definitions.drafts[id].Reading)
}
func definitionSelectionForTest(a *App, id string) editor.Selection {
	r := definitionReadingForTest(a, id)
	if len(r.Selections) == 0 {
		return editor.Selection{}
	}
	return r.Selections[0]
}
func definitionViewForTest(a *App, id string) readingcontrol.TextView {
	return a.definitionText(a.commands.definitions.drafts[id]).index.View(definitionReadingForTest(a, id))
}
func installDefinitionReadingForTest(a *App, id string, value stdreader.ReadingState) {
	d := a.commands.definitions.drafts[id]
	d.Reading = cloneCommandReading(&value)
	d.readerEpoch++
}

func textCode(path string, b []byte) *stdreader.State {
	buf := editor.NewBuffer(string(b))
	buf.SetLanguage(editor.LanguageFor(path))
	return &stdreader.State{State: editor.State{Buffer: buf, ReadOnly: true, NoScrollPastEnd: true}}
}
