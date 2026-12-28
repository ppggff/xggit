package settings

import (
	"xggit/internal/diagnostic"
	"xggit/internal/preferences"
)

// ReadingEffects is built from the installed preferences. The diagnostics
// service receives its own copy, and only when a native window is present.
type ReadingEffects struct {
	RecordOperations bool
	Diagnostics      *diagnostic.Config
	Language         string
}

func AppliedReading(v preferences.Values, window bool) ReadingEffects {
	out := ReadingEffects{RecordOperations: !v.OperationsDisabled, Language: v.Language}
	if window && v.Diagnostics != nil {
		config := *v.Diagnostics
		out.Diagnostics = &config
	}
	return out
}
