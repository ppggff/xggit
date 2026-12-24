package app

import (
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestThemeFormalPublishesActualPaletteAndDetachedFacts(t *testing.T) {
	a, s, _ := operationFixture(t)
	installSettingsViewFixture(a)
	a.settingsDraft.Font = "unsubmitted font"
	canceled := 0
	s.undo.cancel = func() { canceled++ }
	r := themeRun(t, a, "theme.editor", cmdexec.Args{Target: "gitweb"})
	if r.Target == nil || themeFact.In(*r.Target) == nil || !themeFact.In(*r.Target).Open || len(r.Receipts) != 1 || a.settings || !a.themeEditor.ReturnSettings || canceled != 0 {
		t.Fatal("missing application theme target", r)
	}
	r = themeRun(t, a, "theme.edit", cmdexec.Args{Role: "ui.Background", Color: "#102030"})
	facts := presentationFacts(r, "theme.state.applied")
	if len(facts) != 1 || themeFact.In(facts[0].After).Color != "#102030" || themeFact.In(facts[0].After).EditorKey != cmdkernel.Key(a.themeEditor) || a.prefs.Theme != "" || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("not actual unsaved palette fact", r)
	}
	copy := facts[0].After.Clone()
	themeFact.In(copy).Color = "#ffffff"
	retained, _ := a.UICommandResult(r.RequestID)
	if themeFact.In(presentationFacts(retained, "theme.state.applied")[0].After).Color != "#102030" || copy.Equal(facts[0].After) {
		t.Fatal("theme target aliases or equality ignores palette")
	}
	r = themeRun(t, a, "theme.save", cmdexec.Args{})
	if !a.settings || a.themeEditor.Open || a.settingsDraft.Font != "unsubmitted font" || a.prefs.Font == "unsubmitted font" || a.settingsDraft.Theme != a.prefs.Theme || len(a.prefs.CustomThemes) != 1 {
		t.Fatal("save did not coordinate original settings draft", r)
	}
	aux := auxiliaryOf(a.commands.executions[r.RequestID])
	if aux.themeEdit != nil || themeFact.In(aux.before) != nil || themeFact.In(aux.after) != nil || canceled != 0 {
		t.Fatal("terminal retained plan or canceled unrelated Undo")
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

func TestThemeFormalRejectsStalePlanCancelAndSaveFailureWithoutPublication(t *testing.T) {
	for _, scenario := range []string{"raw-draft", "settings", "cancel", "closing", "save"} {
		a, _, _ := operationFixture(t)
		themeRun(t, a, "theme.editor", cmdexec.Args{})
		before := cmdkernel.Key(a.prefs)
		v, err := a.resolveAuxiliary("theme.save", cmdexec.Args{})
		if err != nil {
			t.Fatal(err)
		}
		e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: newCommandRequestID(), CommandID: "theme.save"}, v)
		if err != nil {
			t.Fatal(err)
		}
		a.commands.active = e
		switch scenario {
		case "raw-draft":
			a.themeEditor.Hex = "#12"
		case "settings":
			a.settingsDraft.Font = "later edit"
		case "cancel":
			e.Kernel.Cancel("canceled", "test")
		case "closing":
			a.closing = true
		case "save":
			file := filepath.Join(t.TempDir(), "blocked")
			if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XGGIT_STATE_DIR", file)
		}
		if err := a.applyAuxiliary(e); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || !a.themeEditor.Open || cmdkernel.Key(a.prefs) != before {
			t.Fatal("invalidated or failed save published", scenario, err)
		}
	}
}

func TestThemeFormalNoOpAndRetiredDispatchFailClosed(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	r := themeRun(t, a, "theme.preview", cmdexec.Args{Visible: cmdexec.Bool(true)})
	if len(r.Receipts) != 0 {
		t.Fatal("no-op invented actual palette change", r)
	}

}

func TestThemeExternalCASRejectsReopenedIdenticalEditorAndRawDraftABA(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "gitweb"})
	old := a.draftFormState("theme", "")
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "gitweb"})
	now := a.draftFormState("theme", "")
	if now.Key != old.Key || now.Token == old.Token {
		t.Fatal("editor incarnation is missing or persisted key contains runtime revision")
	}
	r := a.invokeCommand("theme.preview", "test", cmdexec.Args{Visible: cmdexec.Bool(false), ProjectionToken: old.Token})
	if r.Status != "rejected" || len(r.Receipts) != 0 || !a.themeEditor.Preview {
		t.Fatal("old external token reached reopened editor", r)
	}
	original := a.themeEditor.Draft.Name
	auxiliaryRun(t, a, "theme.draft", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "name", Value: "temporary"}}})
	auxiliaryRun(t, a, "theme.draft", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "name", Value: original}}})
	if a.draftFormState("theme", "").Key != now.Key || a.draftFormState("theme", "").Token == now.Token {
		t.Fatal("raw draft ABA reused current-run publication identity")
	}
}

func TestThemeRestoreKeepsRawFormTokenWithoutRevivingExecutionIdentity(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	token := a.draftFormState("theme", "").Token
	openTestPanel(t, a, "commands.open", cmdexec.Args{Target: "theme.preview", Fields: []cmdexec.FormField{{Name: "visible", Value: "false"}, {Name: "projectionToken", Value: token}}})
	panels := savedPanels{ThemeEditor: a.themeEditor, Commands: a.snapshotCommandPanel()}
	b, _, _ := operationFixture(t)
	b.resume = &workspaceRuntime{panels: &panels}
	b.restorePanels()
	if b.commands.panel.values["projectionToken"] != token || !b.themeEditor.Open || !b.themeEditor.Preview || len(b.commands.executions) != 0 || b.commands.panel.result.RequestID != "" || b.themeImportEpoch != 0 {
		t.Fatal("snapshot submitted form or revived runtime identity")
	}
	r := b.invokeCommand("theme.preview", "test", cmdexec.Args{Visible: cmdexec.Bool(false), ProjectionToken: b.commands.panel.values["projectionToken"]})
	if r.Status != "rejected" || len(r.Receipts) != 0 || !b.themeEditor.Preview {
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
