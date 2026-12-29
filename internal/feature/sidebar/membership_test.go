package sidebar

import (
	"errors"
	"testing"
	"xggit/internal/gitread"
)

func TestMembershipInvalidatesBeforeTheNextHistoryIsReady(t *testing.T) {
	m := StartMembership("old", 1)
	if !m.Leave(false, false) || m.Leave(true, true) || !(State{}.WithMode(References)).WantsReferences(false, true, true) || (State{}).WantsReferences(false, true, true) {
		t.Fatal("wrong owner or scope")
	}
	for _, tc := range []struct {
		key                                      string
		restoring, loading, window, reset, start bool
	}{
		{"new", false, true, true, true, false}, {"old", true, false, true, true, false},
		{"old", false, false, true, false, false}, {"new", false, false, true, true, true},
		{"new", false, false, false, true, false},
	} {
		if got := m.Plan(tc.key, tc.restoring, tc.loading, tc.window); got.Reset != tc.reset || got.Start != tc.start {
			t.Fatal(tc, got)
		}
	}
	pick := func(owner int) int {
		return ReferenceTarget(owner, func(i int) int { return i - 1 }, func(i int) bool { return i == 2 })
	}
	if pick(0) != 0 || pick(1) != 0 || pick(2) != 0 || pick(3) != 2 {
		t.Fatal("wrong page")
	}
	key := func(q gitread.Query, err error) string {
		return ReferenceKey("run", "original", "path", q, nil, gitread.Executor{}, err)
	}
	q := gitread.Query{Tips: []string{"a"}}
	k := key(q, nil)
	q.Limit, q.Skip = 1, 2
	if k != key(q, nil) || k == key(q, errors.New("config")) {
		t.Fatal("read limits leaked or failure ignored")
	}
	q.Tips[0] = "b"
	if key(q, nil) == k {
		t.Fatal("reused old tips")
	}
}
