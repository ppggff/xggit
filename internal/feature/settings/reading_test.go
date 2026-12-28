package settings

import (
	"testing"
	"xggit/internal/diagnostic"
	"xggit/internal/preferences"
)

func TestReadingEffectsUseOnlyInstalledPreferences(t *testing.T) {
	prefs := preferences.Values{Language: "zh", Diagnostics: &diagnostic.Config{FileMiB: 3}}
	if v := AppliedReading(prefs, false); v.Diagnostics != nil || !v.RecordOperations || v.Language != "zh" {
		t.Fatal(v)
	}
	prefs.OperationsDisabled = true
	v := AppliedReading(prefs, true)
	if v.RecordOperations || v.Diagnostics == nil || v.Diagnostics.FileMiB != 3 {
		t.Fatal(v)
	}
	v.Diagnostics.FileMiB = 7
	if prefs.Diagnostics.FileMiB != 3 {
		t.Fatal("shared diagnostic configuration")
	}
	if AppliedReading(preferences.Values{}, true).Diagnostics != nil {
		t.Fatal("invented configuration")
	}
}
