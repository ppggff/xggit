package body

import (
	"testing"
	"xggit/internal/gitread"
)

func TestModulePresenceDoesNotRequireACopy(t *testing.T) {
	if (State{}).HasModule() || !(State{module: &gitread.SubmoduleInfo{}}).HasModule() {
		t.Fatal("module presence")
	}
}
