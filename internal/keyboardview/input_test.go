package keyboardview

import "testing"

func TestInputInstallationOwnsItsPositionValues(t *testing.T) {
	positions := []InputPose{{Key: "query", Anchor: 1, Caret: 4}}
	install := NewInputInstall("query", true, positions)
	positions[0].Caret = 9
	install.Positions()[0].Caret = 8
	if install.Positions()[0].Caret != 4 || install.Focus() != "query" || !install.AllowWorkspace() {
		t.Fatal("installation leaked a shared mutable position")
	}
}
