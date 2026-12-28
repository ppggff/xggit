package history

import (
	"testing"
)

func TestHistoryPageReadyAndSettledHaveDifferentPrerequisites(t *testing.T) {
	for _, tc := range []struct {
		v              Availability
		ready, settled bool
	}{
		{Availability{}, false, false}, {Availability{Rows: 1}, true, true},
		{Availability{Published: true}, true, false}, {Availability{Indexed: true}, true, false},
		{Availability{Completed: true}, false, true},
	} {
		if tc.v.Ready() != tc.ready || tc.v.Settled() != tc.settled {
			t.Error(tc)
		}
	}
}
