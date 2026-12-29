package sequence

import (
	"testing"
)

func TestInverseAdmissionOnlyFencesOwnWorkspace(t *testing.T) {
	live := map[string]int{"inverse": 1, "forward": 2}
	owner := func(run int) (int, bool) { return run, run == 1 }
	if !InverseBusy(live, 1, owner) || InverseBusy(live, 2, owner) || InverseBusy(live, 3, owner) || InverseBusy(nil, 1, owner) {
		t.Fatal("bad inverse scope")
	}
}
