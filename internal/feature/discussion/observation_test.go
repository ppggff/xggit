package discussion

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestObserveWorkingRequiresOpenConnectedWorkingPage(t *testing.T) {
	if !ObserveWorking(pagekind.Working, true, true) || ObserveWorking(pagekind.Todo, true, true) || ObserveWorking(pagekind.Working, false, true) || ObserveWorking(pagekind.Working, true, false) {
		t.Fatal("unrelated working comment lookup")
	}
}
