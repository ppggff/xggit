package app

import (
	"os"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/theme"
	"xggit/internal/preferences"
)

func TestThemeFormalPublishesActualPaletteAndDetachedFacts(t *testing.T) {
	a, s, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "unsubmitted font" })
	canceled := 0
	s.undoRun.cancel = func() { canceled++ }
	r := themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
	if r.Target == nil || theme.EditorFact.In(*r.Target) == nil || !theme.EditorFact.In(*r.Target).Open || len(r.Receipts) != 1 || a.settings.State.Open() || !themeShown(a).ReturnSettings || canceled != 0 {
		t.Fatal("missing application theme target", r)
	}
	r = themeRun(t, a, "theme.edit", themeExample{Role: "ui.Background", Color: "#102030"})
	facts := presentationFacts(r, "theme.state.applied")
	if len(facts) != 1 || theme.EditorFact.In(facts[0].After).Color != "#102030" || theme.EditorFact.In(facts[0].After).EditorKey != cmdkernel.Key(themeShown(a)) || a.prefs.Theme != "" || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("not actual unsaved palette fact", r)
	}
	copy := facts[0].After.Clone()
	theme.EditorFact.In(copy).Color = "#ffffff"
	retained, _ := a.UICommandResult(r.RequestID)
	if theme.EditorFact.In(presentationFacts(retained, "theme.state.applied")[0].After).Color != "#102030" || copy.Equal(facts[0].After) {
		t.Fatal("theme target aliases or equality ignores palette")
	}
	r = themeRun(t, a, "theme.save", cmdexec.Empty{})
	if !a.settings.State.Open() || a.themes.State.Open() || settingsForm(a).Font != "unsubmitted font" || a.prefs.Font == "unsubmitted font" || settingsForm(a).Theme != a.prefs.Theme || len(a.prefs.CustomThemes) != 1 {
		t.Fatal("save did not coordinate original settings draft", r)
	}
	if canceled != 0 {
		t.Fatal("canceled unrelated Undo")
	}
	data, err := os.ReadFile(prefPath())
	if err != nil || len(data) == 0 {
		t.Fatal("theme not persisted before actual publication", err)
	}
	b := &App{}
	b.load()
	if b.prefs.Theme != a.prefs.Theme || b.prefs.CustomThemes[b.prefs.Theme].Colors["ui.Background"] != "#102030" {
		t.Fatal("saved actual theme not installed")
	}
}

func TestThemeFormalNoOpChangesNothing(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	r := themeRun(t, a, "theme.preview", themeExample{Visible: cmdexec.Bool(true)})
	if len(r.Receipts) != 0 {
		t.Fatal("no-op invented actual palette change", r)
	}

}

func TestThemeExternalCASRejectsReopenedIdenticalEditorAndRawDraftABA(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
	old := a.draftFormState("theme", "")
	themeRun(t, a, "theme.cancel", cmdexec.Empty{})
	themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
	now := a.draftFormState("theme", "")
	if now.Key != old.Key || now.Token == old.Token {
		t.Fatal("editor incarnation is missing or persisted key contains runtime revision")
	}
	r := a.invokeCommand("theme.preview", "test", themeExample{Visible: cmdexec.Bool(false), ProjectionToken: old.Token})
	if r.Status != "rejected" || len(r.Receipts) != 0 || !themeShown(a).Preview {
		t.Fatal("old external token reached reopened editor", r)
	}
	original := themeShown(a).Draft.Name
	auxiliaryRun(t, a, "theme.draft", themeExample{Fields: []cmdexec.FormField{{Name: "name", Value: "temporary"}}})
	auxiliaryRun(t, a, "theme.draft", themeExample{Fields: []cmdexec.FormField{{Name: "name", Value: original}}})
	if a.draftFormState("theme", "").Key != now.Key || a.draftFormState("theme", "").Token == now.Token {
		t.Fatal("raw draft ABA reused current-run publication identity")
	}
}

func TestThemeRestoreKeepsRawFormTokenWithoutRevivingExecutionIdentity(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	token := a.draftFormState("theme", "").Token
	openTestPanel(t, a, "commands.open", formExample{Target: "theme.preview", Fields: []cmdexec.FormField{{Name: "visible", Value: "false"}, {Name: "projectionToken", Value: token}}})
	panels := savedPanels{savedTheme: savedTheme{ThemeEditor: themeShown(a)}, Commands: a.snapshotCommandPanel()}
	b, _, _ := operationFixture(t)
	b.resume = &workspaceRuntime{panels: &panels}
	b.restorePanels()
	if b.commandPanel.Value("projectionToken") != token || !b.themes.State.Open() || !themeShown(b).Preview || b.commands.Count() != 0 || b.commandPanel.result.RequestID != "" {
		t.Fatal("snapshot submitted form or revived runtime identity")
	}
	r := b.invokeCommand("theme.preview", "test", themeExample{Visible: cmdexec.Bool(false), ProjectionToken: b.commandPanel.Value("projectionToken")})
	if r.Status != "rejected" || len(r.Receipts) != 0 || !themeShown(b).Preview {
		t.Fatal("restored raw token reached new run", r)
	}
}

func TestThemeVersionFenceDoesNotChangeArgumentFreeNavigatorIntent(t *testing.T) {
	for _, id := range []string{"theme.save", "theme.cancel"} {
		got, args := navigatorActivation(navCandidate{Kind: "command", Command: id})
		if got != id || args.Target != "" {
			t.Fatal("runtime fence introduced an argument form", id, got, args)
		}
	}
	for _, id := range []string{"theme.role.select", "operations.clear"} {
		got, args := navigatorActivation(navCandidate{Kind: "command", Command: id})
		if got != "commands.open" || args.Target != id {
			t.Fatal("changed existing argument-form policy", id, got, args)
		}
	}
}
