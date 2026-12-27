package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
)

// A sequence resolves only its repository and page context. The actual
// command owns the schema of fields whose spelling is shared across features.
func TestSequenceSettingsRevealUsesTheSettingsFieldName(t *testing.T) {
	a, _, _ := definitionFixture(t)
	id := saveSequence(t, a, `{"name":"Find font size","steps":[{"command":"settings.edit","arguments":{"reveal":"fontSize"}}]}`)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	before := a.settings.State.Form()
	result := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	run := sequenceView(t, result)
	if result.Status != "completed" || result.Error != nil || run.Completed != 1 || len(run.Steps) != 1 || run.Steps[0].CommandID != "settings.edit" || run.Steps[0].Status != "completed" {
		t.Fatalf("settings reveal in a sequence: status=%s, error=%v, steps=%+v", result.Status, result.Error, run.Steps)
	}
	if got := a.UIState().SettingsForm.RevealedField; got != "fontSize" || !reflect.DeepEqual(before, a.settings.State.Form()) {
		t.Fatal("must reveal the setting without modifying its value", got)
	}
}
