package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/versions"
)

func TestRegisteredContractsRejectMissingLifecycleAndUnknownFamilyIDs(t *testing.T) {
	for _, change := range []func(*commandDefinition){
		func(d *commandDefinition) { d.contract = commandContract{} },
		func(d *commandDefinition) { d.contract.availability = "missing" },
		func(d *commandDefinition) { d.contract.state = "missing" },
		func(d *commandDefinition) { d.contract.result = "missing" },
		func(d *commandDefinition) { d.contract.result = feature.ResultObservation },
		func(d *commandDefinition) { d.handler = featureHandler("ui.state"); d.ID = "ui.state" },
	} {
		d := registryTestDefinition()
		change(&d)
		if _, err := registerCommands([]commandDefinition{d}); err == nil {
			t.Fatal("missing or wrong lifecycle contract was registered", d.ID)
		}
	}
	for _, id := range []string{"content.missing", "commands.definition.missing", "history.missing", "unknown.query"} {
		source := "history.select"
		if strings.HasPrefix(id, "content.") {
			source = "content.find"
		} else if strings.HasPrefix(id, "commands.definition.") {
			source = "commands.definition.new"
		} else if id == "unknown.query" {
			source = "ui.state"
		}
		d, _ := findCommand(source)
		d.ID = id
		if _, err := registerCommands([]commandDefinition{d}); err == nil || !strings.Contains(err.Error(), "does not implement ID") {
			t.Fatal("metadata-only ID entered a family dispatcher", id, err)
		}
	}
}
func TestRegisteredContractQueryIsDetachedAndFieldPathsAreReal(t *testing.T) {
	a, _, _ := operationFixture(t)
	original := a.UICommands()
	for i := range original {
		c := &original[i].Definition.Contract
		if c.Availability == "" || c.State.ID == "" || c.Result.ID == "" {
			t.Fatal("incomplete published contract", original[i].ID)
		}
		for _, path := range c.State.Fields {
			if !commandStateFieldExists(reflect.TypeFor[UIStateSnapshot](), strings.Split(path, ".")) {
				t.Fatal(path)
			}
		}
		if len(c.Ancillary) > 0 {
			c.Ancillary[0].Owners[0] = "mutated"
			c.Ancillary[0].Fields[0] = "mutated"
		}
		c.State.Owners[0] = "mutated"
		c.State.Fields[0] = "mutated"
		if len(c.Result.Effects) > 0 {
			c.Result.Effects[0] = "mutated"
		}
		if len(c.Result.TaskPolicies) > 0 {
			c.Result.TaskPolicies[0] = "mutated"
		}
	}
	for _, spec := range a.UICommands() {
		c := spec.Definition.Contract
		if len(c.Ancillary) > 0 && (c.Ancillary[0].Owners[0] == "mutated" || c.Ancillary[0].Fields[0] == "mutated") {
			t.Fatal("projection lends ancillary contract", spec.ID)
		}
		if c.State.Owners[0] == "mutated" || c.State.Fields[0] == "mutated" || len(c.Result.Effects) > 0 && c.Result.Effects[0] == "mutated" || len(c.Result.TaskPolicies) > 0 && c.Result.TaskPolicies[0] == "mutated" {
			t.Fatal("projection lends registry containers", spec.ID)
		}
	}
}
func TestRegisteredActualEffectAndTaskContractPrecedeStateReplacement(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("First|Second"), Kind: "message", Regexp: cmdexec.Bool(true)})
	before, roots := p.commit.OID, len(a.commands.order)
	// Deliberately misbind a real registered action in this test only. The
	// production registry is restored before cleanup and no parallel test uses it.
	i := builtinCommandRegistry.byID["search.navigate"]
	saved := builtinCommandRegistry.definitions[i]
	defer func() { builtinCommandRegistry.definitions[i] = saved }()
	builtinCommandRegistry.definitions[i].contract.result = feature.ResultReader
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("search.navigate", `{"direction":"next"}`)))
	if result.Status != "failed" || p.commit.OID != before || len(result.Receipts) != 0 || len(a.commands.order) != roots+1 {
		t.Fatal("undeclared effect mutated actual selection", result.Status, result.Error)
	}
	// A policy mismatch is rejected before stopping or replacing an existing job.
	d, _ := findCommand("history.search")
	contract := d.contract.info().Result
	contract.TaskPolicies = []string{}
	e := testUICommandExecution(t, "history.search")
	e = cmdexec.New(e.Result, e.Kernel, &readLifecycleIntent{})
	e.Kernel.EffectContract = &contract
	canceled := false
	j := cmdexec.Slot{Busy: true, Seq: 47, Cancel: func() { canceled = true }}
	a.runTask(e, nil, &j, "", "load-history", taskResources{}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) { t.Fatal("undeclared work started"); return nil, nil })
	if canceled || !j.Busy || j.Seq != 47 || e.Kernel.Result.Error == nil || e.Kernel.Pending != 0 {
		t.Fatal("missing task contract replaced existing job")
	}
}

func TestAllToolbarOpenersKeepRegisteredFactsAndDiskStateTogether(t *testing.T) {
	for _, id := range settings.OpenerIDs() {
		t.Run(id, func(t *testing.T) {
			a, _, q := diagnosticLifetimeFixture(t)
			catalogLoadForTest(t, a)
			closed := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("diagnostics.close", `{}`)))
			if closed.Status != "completed" {
				t.Fatal("fixture close", closed.Status, closed.Error)
			}
			roots := len(a.commands.order)
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
			if r.Status != "completed" || len(presentationFacts(r, "titlebar.usage.saved")) != 1 || a.prefs.ToolbarUsage[id].Count != 1 || len(a.commands.order) != roots+1 {
				t.Fatal("opener lost original actual use", id, r.Status, r.Error)
			}
			data, err := os.ReadFile(prefPath())
			var disk prefs
			if err != nil || json.Unmarshal(data, &disk) != nil || !reflect.DeepEqual(disk.ToolbarUsage, a.prefs.ToolbarUsage) {
				t.Fatal("opener split disk and memory", id, err)
			}
			for _, receipt := range r.Receipts {
				if receipt.ExecutionID != r.RequestID {
					t.Fatal("opener companion changed root")
				}
			}
		})
	}
}
func TestMissingCompanionEffectFailsBeforeExternalPreferenceWrite(t *testing.T) {
	a, _, _ := operationFixture(t)
	catalogLoadForTest(t, a)
	a.save()
	before, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	original := commandAncillaryEffects
	defer func() { commandAncillaryEffects = original }()
	commandAncillaryEffects = []string{"panel.closed", "panel.focus.deferred", "settings.closed", "task.cancel.requested", "panel.task.cancel.requested"}
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.open", `{}`))
	after, err := os.ReadFile(prefPath())
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "missing_effect_contract" || len(presentationFacts(r, "panel.opened")) != 1 || len(presentationFacts(r, "titlebar.usage.saved")) != 0 || len(a.prefs.ToolbarUsage) != 0 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("undeclared companion wrote disk or lost actual primary prefix", r.Status, r.Error, err)
	}
}
func TestVersionFileDeclarationsNameTheirActualSavedState(t *testing.T) {
	count := 0
	for _, d := range commandDefinitions() {
		if strings.HasPrefix(d.ID, "navigation.files.") {
			count++
			info := commandDefinitionInfo(d).Contract
			if info.State.ID != string(versions.StateID) || !slices.Contains(info.State.Fields, "versionFiles") {
				t.Fatal("version-file contract describes unrelated navigator", d.ID, info.State)
			}
		}
	}
	if count != 8 {
		t.Fatal("version-file declaration audit needs update", count)
	}
}
