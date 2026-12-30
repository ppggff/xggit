package workspacecodec

import (
	"reflect"
	"testing"

	"xggit/internal/preferences"
)

// A checkpoint keeps explicit choices even when the current values happen
// to equal their defaults. Normalizing an edit is a different operation.
func TestSettingsDraftKeepsPresenceAndOwnsItsChoices(t *testing.T) {
	empty := preferences.Form{}
	if got := DecodeReadingPreferences(EncodeReadingPreferences(empty)); !reflect.DeepEqual(got, empty) {
		t.Fatal("invented settings", got)
	}
	yes, no, source, slots := true, false, false, 0
	draft := preferences.Form{
		LegacyAutomation: &yes, CLIUsageRecording: &no, SourceWrap: &source,
		ToolbarSlots: &slots, ListHoverDisabled: []string{},
	}
	saved := EncodeReadingPreferences(draft)
	yes, no, source, slots = false, true, true, 4
	current := DecodeReadingPreferences(saved)
	if saved.LegacyAutomation == nil || saved.CLIUsageRecording == nil || saved.SourceWrap == nil || saved.ToolbarSlots == nil {
		t.Fatal("encoding dropped explicit choices")
	}
	*saved.LegacyAutomation, *saved.CLIUsageRecording, *saved.SourceWrap, *saved.ToolbarSlots = false, true, true, 5
	if current.LegacyAutomation == nil || !*current.LegacyAutomation || current.AutomationEnabled != nil ||
		current.CLIUsageRecording == nil || *current.CLIUsageRecording || current.CLIFeedback != nil ||
		current.SourceWrap == nil || *current.SourceWrap || current.ToolbarSlots == nil || *current.ToolbarSlots != 0 ||
		current.ListHoverDisabled == nil || len(current.ListHoverDisabled) != 0 {
		t.Fatal("draft shares storage or lost field presence", current)
	}
	if current.Clone().SourceWrap != nil || current.SourceWrap == nil {
		t.Fatal("editing and restoring must have separate wrap semantics")
	}
}
