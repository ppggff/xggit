package workspace

import (
	"testing"
)

func TestWorktreeArrivalRequiresContinuousFocusAndMatchingSelection(t *testing.T) {
	start := SwitchFocus(nil, 3, 2)
	same := func() (uint64, int) { return 3, 2 }
	for _, arrival := range []WorktreeArrival{
		start.Arrival(false, true, true, true, true, nil),
		start.Arrival(true, false, true, true, true, nil),
		start.Arrival(true, true, false, true, true, nil),
		start.Arrival(true, true, true, false, true, nil),
		start.Arrival(true, true, true, true, true, func() (uint64, int) { return 4, 2 }),
		start.Arrival(true, true, true, true, true, func() (uint64, int) { return 3, 1 }),
		SwitchFocus([]bool{false}, 3, 2).Arrival(true, true, true, true, true, nil),
	} {
		if !arrival.Blocked || arrival.Activate {
			t.Fatal(arrival)
		}
	}
	foreground := start.Arrival(true, true, true, true, true, same)
	if !foreground.Activate || foreground.Blocked || !foreground.Handoff {
		t.Fatal(foreground)
	}
	if restore, load := foreground.Reads(true, true); !restore || load {
		t.Fatal("foreground restore")
	}
	background := start.Arrival(false, false, false, false, true, nil)
	if background.Blocked || background.Activate || !background.Handoff {
		t.Fatal(background)
	}
	if restore, load := background.Reads(true, true); restore || load {
		t.Fatal("background restore")
	}
	if restore, load := background.Reads(false, true); restore || !load {
		t.Fatal("initial load")
	}
	if inactive := start.Arrival(false, true, true, true, false, nil); inactive.Handoff || inactive.Activate || inactive.Blocked {
		t.Fatal(inactive)
	}
}
