package sequence

import "testing"

func TestReplayNamesOnlyHistoryActions(t *testing.T) {
	if Undo.Label() != "撤销" || Redo.Label() != "重做" || NoReplay.Label() != "" || Replay(99).Label() != "" {
		t.Fatal("replay action labels")
	}
}
