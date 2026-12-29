package updates

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestWindowFactNamesCurrentTransaction(t *testing.T) {
	v := (State{}).WithOpen(true, 7)
	fact := v.WindowFact()
	if fact.Panel != "updates" || fact.Session != 7 || !fact.Visible || fact.Key != cmdkernel.Key(v.Transaction()) {
		t.Fatal(fact)
	}
}
