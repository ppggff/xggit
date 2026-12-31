package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/palette"
	undostack "xggit/internal/feature/undo"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

func librarySpec(t *testing.T, a *App, id string) UICommandSpec {
	t.Helper()
	if s, ok := a.commandWindow().CommandsByID(a.UICommands())[id]; ok {
		return s
	}
	t.Fatal("missing library item", id)
	return UICommandSpec{}
}
func TestCommandUsabilitySavedDraftAndShortcutProjection(t *testing.T) {
	a, _, _ := definitionFixture(t)
	source := `{"name":"Saved","shortcut":"cmd+alt+shift+j","steps":[{"command":"ui.state"}]}`
	id := saveSequence(t, a, source)
	spec := librarySpec(t, a, id)
	if spec.Title != "Saved" || spec.Definition.Origin != "user" || spec.Disabled != "" || spec.Definition.Shortcut != "cmd+alt+shift+j" {
		t.Fatal("saved definition shadowed by editor buffer", spec)
	}
	if a.savedDefinitionShortcut(id) != "⌘⌥⇧J" || a.commandWindow().RunDisabled(a.commandBook.Draft(id), a.sequenceDisabled) != "" {
		t.Fatal("saved availability")
	}
	saved := a.commandBook.Draft(id)
	setDefinitionSource(t, a, id, strings.ReplaceAll(source, "Saved", "Changed"))
	if spec := librarySpec(t, a, id); spec.Definition.Origin != "draft" || !strings.Contains(spec.Disabled, "保存") {
		t.Fatal("dirty source looks executable", spec)
	}
	if !strings.Contains(a.commandWindow().RunDisabled(saved, a.sequenceDisabled), "保存") {
		t.Fatal("stale editor projection ignored current draft")
	}
	// Restore this version's own draft, with the saved executable unchanged.
	b := &App{prefs: defaults()}
	b.commandBook.Book = b.commandBook.WithCatalog(a.commandBook.Book)
	b.commandBook.restoreDrafts(a.commandBook.snapshotDrafts())
	if !reflect.DeepEqual(librarySpec(t, a, id), librarySpec(t, b, id)) || b.commands.Len() != 0 || b.savedDefinitionShortcut(id) != "⌘⌥⇧J" {
		t.Fatal("draft restore changed effective command")
	}
	auxiliaryRun(t, a, "commands.definition.discard", formExample{Target: id})
	if librarySpec(t, a, id).Definition.Origin != "user" {
		t.Fatal("discard did not restore saved presentation")
	}
}
func TestCommandUsabilityUnavailableReasonAndCurrentLanguage(t *testing.T) {
	a, _, _ := definitionFixture(t)
	id := loadUnsupportedSequence(t, a)
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: id, Mode: "edit"})
	d, _ := a.formDefinition(id)
	reason := a.commandFormDisabled(d)
	if !strings.Contains(reason, "不支持组合执行") {
		t.Fatal("form lost runtime disabled reason", reason)
	}
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	tt.Frame()
	draft := a.commandBook.Draft(id)
	_, issues := a.checkDefinitionDraft(draft)
	if len(issues) != 1 || issues[0].Location != "steps[1]" || a.commandWindow().IssueText(issues[0].Message) != reason {
		t.Fatal(reason, issues)
	}
	source := palette.Source(draft)
	line := 1 + strings.Count(source[:palette.DiagnosticOffset(source, issues[0])], "\n")
	if _, ok := tt.Find(fmt.Sprintf(a.tr("第 %d 行：%s"), line, reason)); !ok || line <= 1 {
		t.Fatal("editor does not identify the offending step", line, reason)
	}
	a.prefs.Language = "en"
	a.refreshTheme()
	if reason := a.commandFormDisabled(d); !strings.Contains(reason, "does not yet support") {
		t.Fatal("disabled reason not localized", reason)
	}
}
func TestCommandUsabilityRemainingGroupSurvivesCurrentSnapshot(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"mixed","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.CommitID()))
	forward := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if forward.Status != "completed" {
		t.Fatal(forward)
	}
	whole := undoState(s)
	if whole.NextUndo.GroupRemaining != 2 || whole.NextUndo.Group.Count != 2 {
		t.Fatal("whole group count", whole)
	}
	run := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: run.RequestID})
	partial := undoState(s)
	if partial.NextUndo.GroupRemaining != 1 || partial.NextRedo.GroupRemaining != 1 || partial.NextUndo.Group.Count != 2 || partial.Digest == whole.Digest {
		t.Fatal("partial group counted original size", partial)
	}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(undostack.SaveEntries(s.undo.Entries(false))), loadUndo(undostack.SaveEntries(s.undo.Entries(true))))
	s.undo = s.undo.Normalized()
	if !reflect.DeepEqual(partial, undoState(s)) {
		t.Fatal("current payload restore changed derived counts")
	}
	partial.NextUndo.Group.Name = "mutated"
	if undoState(s).NextUndo.Group.Name == "mutated" {
		t.Fatal("group query aliases state")
	}
}
func TestCommandUsabilityResultAndFailedStepAreReadable(t *testing.T) {
	a, _, _ := definitionFixture(t)
	r := cmdexec.Result{CommandID: "history.undo", Status: "partial", RequestID: "internal-request", Data: UISequenceRun{Name: "My group"}}
	caption := a.commandResultCaption(r)
	if !strings.Contains(caption, "My group") || !strings.Contains(caption, "部分完成") || strings.Contains(caption, "internal-request") {
		t.Fatal(caption)
	}
	run := UISequenceRun{Status: "partial", Steps: []UISequenceStep{{CommandID: "favorite.set", Status: "failed"}}}
	if text := run.CurrentStep(registeredStepTitle, a.tr); !strings.Contains(text, "失败步骤") || strings.Contains(text, "favorite.set") {
		t.Fatal(text)
	}
	run.Status = "completed"
	if run.CurrentStep(registeredStepTitle, a.tr) != "" {
		t.Fatal("completed view repeats a secondary description")
	}
}

func TestCommandUsabilityFreshEditPreservesSavedMetadata(t *testing.T) {
	a, _, _ := definitionFixture(t)
	id := saveSequence(t, a, `{"name":"Reopen","shortcut":"cmd+alt+shift+j","undo":"group","steps":[{"command":"ui.state"}]}`)
	// A fresh editor, as after closing/discarding all editing state. The saved
	// definition, not an existing Source buffer, must retain all current fields.
	a.commandBook.Book = a.commandBook.Restore(savedDefinitionDrafts{})
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: id, Mode: "edit"})
	d := a.commandBook.Draft(id)
	compiled, issues := a.checkDefinitionDraft(d)
	if len(issues) > 0 || compiled.Shortcut != "cmd+alt+shift+j" || compiled.Undo != "group" || a.definitionDirty(d) || librarySpec(t, a, id).Definition.Origin != "user" {
		t.Fatal("fresh editor dropped saved metadata", compiled, issues)
	}
	state := a.commandBook.snapshotDrafts()
	b := &App{prefs: defaults()}
	b.commandBook.Book = b.commandBook.WithCatalog(a.commandBook.Book)
	b.commandBook.restoreDrafts(state)
	restored := b.commandBook.Draft(id)
	if b.definitionDirty(restored) || palette.Source(restored) != palette.Source(d) {
		t.Fatal("current restart changed saved editor")
	}
}
