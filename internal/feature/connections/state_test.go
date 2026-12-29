package connections

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestSSHWindowReceiptAndClosedKey(t *testing.T) {
	v := (State{}).WithWindow(Form{Open: true}, 3)
	panel := v.WindowFact()
	if panel.Panel != "ssh" || !panel.Visible || panel.Session != 3 || panel.Key != cmdkernel.Key(v.Form()) || v.ClosedKey() != cmdkernel.Key(v.ClosedForm()) || v.ClosedForm().Open || !v.Form().Open {
		t.Fatal(panel)
	}
}
