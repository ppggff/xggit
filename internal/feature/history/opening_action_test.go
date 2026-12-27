package history

import "testing"

func TestOnlyNewIdentitySearchOpensARevisionTab(t *testing.T) {
	for _, tc := range []struct{ command, mode, action string }{
		{"identity.search", "new", "new-revision-tab"}, {"identity.search", "current", ""}, {"history.related.open", "new", ""}, {"", "", ""},
	} {
		if got := (Plan{Command: tc.command, Mode: tc.mode}).OpeningAction(); got != tc.action {
			t.Error(tc, got)
		}
	}
}
