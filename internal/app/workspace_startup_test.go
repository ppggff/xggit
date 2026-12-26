package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/versions"
	"xggit/internal/workspacenav"
)

func TestStartupPanelRestoreCannotOverwriteAcceptedDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	old := a.prefs.Form()
	old.Font = "saved-old-draft"
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}, panels: &savedPanels{Settings: true, SettingsDraft: old}}
	a.openJob.Busy = true
	a.openQueue = []string{"pending repository"}
	// Startup installs application panels before exposing input or automation.
	a.restorePanels()
	// Repository recovery can still be slow when the first edit arrives.
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "font", Value: "new-accepted-draft"}, {Name: "fontSize", Value: "1e"}}})
	if a.resume.panels != nil || settingsForm(a).Font != "new-accepted-draft" {
		t.Fatal("application drafts were not installed before command admission")
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Panels.SettingsDraft.Font != "new-accepted-draft" {
		t.Fatal("checkpoint replaced accepted draft")
	}
	a.openJob.Busy, a.openQueue = false, nil
	a.restorePanels()
	if settingsForm(a).Font != "new-accepted-draft" || a.settings.State.Numbers(a.tr)["fontSize"].Text != "1e" {
		t.Fatal("delayed recovery replaced accepted draft")
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}, openQueue: []string{"slow again"}}
	b.restorePanels()
	if settingsForm(b).Font != "new-accepted-draft" || b.settings.State.Numbers(b.tr)["fontSize"].Text != "1e" || len(b.commands.executions) != 0 {
		t.Fatal("cold recovery lost drafts or replayed an operation")
	}
}

func TestStartupPickerRestoreUsesOriginalEpoch(t *testing.T) {
	for _, changed := range []bool{false, true} {
		a, s, _ := operationFixture(t)
		old := versions.Saved{Present: true, Open: true, Common: s.repo.Identity(), Worktree: s.repo.Path, Source: versionsRepository{a, s}.Source().Catalog, Query: "saved query"}
		a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}, panels: &savedPanels{VersionFiles: old}}
		a.resume.restoreInputs = map[string]inputPosition{"version-files/query": {Anchor: 3, Caret: 8}}
		a.resume.inputs["version-files/query"] = inputPosition{Anchor: 3, Caret: 8}
		a.resume.restoreFocus, a.resume.focus = "version-files/query", "version-files/query"
		a.openJob.Busy = true
		a.restorePanels()
		if _, ok := a.resume.versionFiles.Current(a.versions.State.Epoch()); !ok {
			t.Fatal("picker not deferred")
		}
		if changed {
			auxiliaryRun(t, a, "navigation.files.open", cmdexec.Args{})
		}
		raw, err := a.workspaceSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		var checkpoint workspaceState
		if err := json.Unmarshal(raw, &checkpoint); err != nil {
			t.Fatal(err)
		}
		if !changed && checkpoint.Panels.VersionFiles.Query != "saved query" {
			t.Fatal("lost pending picker checkpoint")
		}
		if changed {
			if _, exists := checkpoint.Inputs["version-files/query"]; exists || checkpoint.Focus == "version-files/query" || len(a.resume.restoreInputs) != 0 {
				t.Fatal("new picker inherited old recovery input pose")
			}
		}
		a.openJob.Busy = false
		a.restorePanels()
		if changed && versionWindow(a).Query == "saved query" {
			t.Fatal("late picker replaced new interaction")
		}
		if !changed && (!versionWindow(a).Open || versionWindow(a).Query != "saved query") {
			t.Fatal("picker did not restore original owner")
		}
	}
}

func TestQueriesAndRejectedCommandsNeverInstallPendingWorkspace(t *testing.T) {
	a, _, _ := operationFixture(t)
	pending := &savedPanels{Settings: true, Diagnostics: true}
	a.resume = &workspaceRuntime{panels: pending}
	for _, id := range []string{"ui.state", "ui.commands", "unknown.command"} {
		a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
		if a.resume.panels != pending || a.settings.State.Open() || a.logs.State.Open() || logTask(a).Busy {
			t.Fatal("observation or rejected request installed workspace", id)
		}
	}
}

func TestStartupNavigatorBindsContextWithoutReplacingDrafts(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		a, owner, _ := operationFixture(t)
		a.sessions = workspacenav.Tabs[*session]{}
		a.resume = &workspaceRuntime{panels: &savedPanels{savedNavigator: savedNavigator{Palette: true, NavigatorQuery: "abcdef123", NavigatorCategory: "全部"}}}
		a.openQueue = []string{"slow repository"}
		a.restorePanels()
		if a.navigator.Context() != nil || !a.navigator.Open() {
			t.Fatal("bad early navigator installation")
		}
		if reopen {
			auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "navigator"})
			auxiliaryRun(t, a, "navigation.open", cmdexec.Args{})
		}
		a.sessions = workspacenav.Of(owner)
		a.openQueue = nil
		a.restorePanels()
		if reopen {
			if a.navigator.Context() != nil || a.navigator.Query() != "" {
				t.Fatal("old restore rebound a newly opened navigator")
			}
			continue
		}
		if a.navigator.Context() != owner || a.navigator.Query() != "abcdef123" {
			t.Fatal("lost deferred context or restored draft")
		}
		found := false
		for _, candidate := range navDynamicCandidates(nil, a.navigator.Query(), a.navigator.Context()) {
			if candidate.Kind == "commit" && candidate.Owner == owner {
				found = true
			}
		}
		if !found {
			t.Fatal("restored navigator lost short SHA lookup")
		}
	}
}

func TestStartupPickerSameFrameInputCannotConsumeOldPose(t *testing.T) {
	a, _, _ := operationFixture(t)
	const key = "version-files/query"
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}, restoreInputs: map[string]inputPosition{key: {Anchor: 3, Caret: 8}}, restoreFocus: key}
	a.resume.awaitPicker(versions.Saved{}, versionWindow(a).Epoch)
	a.openJob.Busy = true
	mounted := false
	_ = ui.NewTester(func(c *ui.Context) {
		a.beginKeyboardInputs()
		if !mounted {
			auxiliaryRun(t, a, "navigation.files.open", cmdexec.Args{})
			mounted = true
		}
		input := renderTextValueForTest(c, a, key, "new picker text").Element.Width(220).Label("new picker")
		a.installWorkspaceInputReading() // Same-frame mount; no snapshot or next frame cleanup.
		anchor, caret := input.TextAnchorCaret()
		if anchor == 3 && caret == 8 || input.Focused() || a.resume.restoreFocus != "" || len(a.resume.restoreInputs) != 0 {
			t.Fatal("new picker consumed previous picker pose", anchor, caret)
		}
	}, 260, 70)
}
