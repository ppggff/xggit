package panels

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestOpenKeyIncludesOnlyRelevantOwnersInOrder(t *testing.T) {
	opened := func(id string) feature.PanelSummary {
		return feature.PanelSummary{Panel: id, Visible: true, Session: 2}
	}
	task := DiagnosticJobs{Read: 1, Live: 3, Reading: true, Following: true}
	site := CommandSite{FromPanel: true, Open: true, Loaded: true}
	obs := OpenContext{Panel: opened, Diagnostic: func() DiagnosticJobs { return task }, Commands: func() (uint64, CommandSite, string) { return 7, site, "source" }}
	close := []string{"operations", "diagnostics"}
	previous := cmdkernel.Key(struct {
		Panels                           []feature.PanelSummary
		Draft, Defaults, Source, Catalog string
		Revision                         uint64
		DiagnosticJobs                   string
	}{Panels: []feature.PanelSummary{opened("commands"), opened("operations"), opened("diagnostics")}, Revision: 7, Source: "source",
		Catalog: cmdkernel.Key(struct{ FromPanel, Focus, Open, Loaded bool }{true, false, true, true}) + ":operation-store:test:true",
		DiagnosticJobs: cmdkernel.Key(struct {
			Read, Live         uint64
			Reading, Following bool
		}{1, 3, true, true})})
	key := obs.Key("commands", close, "test", true)
	if key != previous || key == obs.Key("commands", close, "test", false) || key == obs.Key("commands", close, "new", true) || key == obs.Key("commands", []string{"diagnostics", "operations"}, "test", true) {
		t.Fatal("original order, store or key changed")
	}
	task.Live++
	if key == obs.Key("commands", close, "test", true) {
		t.Fatal("stale diagnostic task")
	}
	task.Live--
	site.Focus = true
	if key == obs.Key("commands", close, "test", true) {
		t.Fatal("focus changed")
	}
	draft := "a"
	obs.Settings = func() (string, string) { return draft, "defaults" }
	obs.SSH = func() string { return draft }
	obs.Updates = func() string { return draft }
	for _, id := range []string{"settings", "ssh", "updates"} {
		prior := obs.Key(id, nil, "", false)
		draft += "a"
		if prior == obs.Key(id, nil, "", false) {
			t.Fatal(id)
		}
		plan := Opening{panel: id}
		if plan.FillSettings(false) != (id == "settings") || plan.FillSettings(true) {
			t.Fatal(id)
		}
	}
}

func TestPanelEffectsPublishFormBeforeShowingAndYielding(t *testing.T) {
	current := func(id string) feature.PanelSummary {
		return feature.PanelSummary{Panel: id, Visible: true, Session: 4}
	}
	form := feature.PanelSummary{Panel: "commands", CommandID: "ui.state"}
	v := OpenEffects{Before: feature.PanelSummary{Panel: "commands"}, After: current("commands"), ApplyForm: true,
		Form:        &cmdkernel.Effect{Kind: "command.form.applied", After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&form)}}},
		StopCatalog: true, Generation: 9, Catalog: &feature.PanelSummary{Panel: "catalog", Key: "replacement"},
		Diagnostics: DiagnosticJobs{Read: 2, Live: 4, Reading: true, Following: true}, Site: CommandSite{Open: true, Loaded: true}}
	v.After.CommandID = form.CommandID
	plan := v.Publication([]string{"diagnostics", "catalog"}, current)
	if !plan.FocusVersions || !plan.InstallForm || !plan.StopDiagnostics || plan.RefreshOperations {
		t.Fatal(plan)
	}
	effects := plan.Effects
	want := []string{"panel.task.cancel.requested", "panel.task.cancel.requested", "panel.task.cancel.requested", "panel.focus.deferred", "command.form.applied", "panel.opened", "panel.closed", "panel.closed"}
	if len(effects) != len(want) {
		t.Fatal(effects)
	}
	for i, e := range effects {
		if e.Kind != want[i] {
			t.Fatal(i, e.Kind)
		}
	}
	for i, n := range []uint64{9, 2, 4} {
		if feature.PanelFact.In(effects[i].After).TaskGeneration != n {
			t.Fatal(i)
		}
	}
	if *feature.PanelFact.In(effects[5].Before) != form || *feature.PanelFact.In(effects[7].After) != *v.Catalog {
		t.Fatal("broken receipt chain")
	}
	v.StopCatalog = false
	v.ApplyForm = false
	v.Site.Focus = true
	v.After = form
	if got := v.Publication(nil, current); len(got.Effects) != 0 || got.InstallForm || got.StopDiagnostics || !got.FocusVersions {
		t.Fatal(got)
	}
}

func TestOpeningRequiresThePreparedCatalogClosure(t *testing.T) {
	if CheckDismissals([]string{"activity"}, false, nil) != nil {
		t.Fatal("unrelated closure")
	}
	if err := CheckDismissals([]string{"catalog"}, false, nil); err == nil || err.Error() != "缺少目录关闭合同" {
		t.Fatal(err)
	}
	if err := CheckDismissals([]string{"activity", "catalog"}, true, func() bool { return false }); err == nil || err.Error() != "目录关闭目标已变化，请重新选择" {
		t.Fatal(err)
	}
	if err := CheckDismissals([]string{"catalog"}, true, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if !(OpenEffects{After: feature.PanelSummary{Panel: "commands"}}).Publication(nil, nil).CheckPreview || (OpenEffects{After: feature.PanelSummary{Panel: "operations"}}).Publication(nil, nil).CheckPreview {
		t.Fatal("preview belongs to the command panel")
	}
}
