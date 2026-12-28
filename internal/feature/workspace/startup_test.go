package workspace

import (
	"slices"
	"testing"
)

func TestQueueStepsRespectActiveWorkAndManualSelection(t *testing.T) {
	paths := []string{"", "manual"}
	records := []fakeSession{{path: "a"}, {path: "b"}}
	state := Start(records, "a").Steered()
	s, q := state.Queue(paths, nil, "")
	paths[1] = "changed"
	if s.Navigated() || !s.Pending("a") || !s.Pending("b") || s.Active() != "" || !slices.Equal(q, []string{"", "manual"}) {
		t.Fatal(s, q)
	}
	for _, closing := range []bool{false, true} {
		if _, rest, ok := s.Next(q, closing, !closing); ok || !slices.Equal(rest, q) {
			t.Fatal(rest, ok)
		}
	}
	step, left, ok := s.Next(q, false, false)
	if !ok || !step.Read || step.Path != "" || !slices.Equal(left, []string{"manual"}) {
		t.Fatal(step, left, ok)
	}
	if !state.AfterOpen(step, 0, true).Navigated() || !state.AfterOpen(step, 1, false).Navigated() || state.AfterOpen(step, 0, false).Navigated() {
		t.Fatal("navigation reset before dispatch finished")
	}
	s, q = s.Queue(nil, records, "a")
	if !slices.Equal(q, []string{"a", "b"}) {
		t.Fatal(q)
	}
	step, left, ok = s.Next(nil, false, false)
	if !ok || step.Read || step.Focus != "a" || left != nil || s.AfterOpen(step, 0, false).Active() != "" {
		t.Fatal(step, left, ok)
	}
	got, active := s.Captured(records[:1:1], "b", nil)
	if len(got) != 2 || got[1].path != "b" || active != "b" {
		t.Fatal(got, active)
	}
	if _, active = s.Captured(nil, "none", nil); active != "" {
		t.Fatal(active)
	}
	current := "front"
	if _, active = s.Captured(nil, "a", &current); active != "front" {
		t.Fatal(active)
	}
}
func TestOfflineOnlyReusesFirstFailedReading(t *testing.T) {
	at := func(i int) (string, bool) { return "/tmp/sample", i > 0 }
	v := slices.All([]int{0, 1, 2})
	first, found := FirstOffline("/tmp/sample", v, at)
	_, bad := FirstOffline("not found", v, at)
	if !found || bad || first != 1 {
		t.Fatal("wrong tab")
	}
	if r := Placeholder("/tmp/sample"); !r.Bare || r.Location() != "/tmp/sample" {
		t.Fatal(r)
	}
}
func TestPageCaptureChoosesOneBaseAndOneAugmentation(t *testing.T) {
	table := func(label string) Table[testOwner, savedTest, testWire] {
		return Register(NewParts(nil), Coordinate[testOwner, savedTest, testWire](label, 10, 0, func(_ *testOwner, out *savedTest) { out.Value += label }, nil, nil, nil))
	}
	c := PageCapture[testOwner, savedTest, testWire]{Waiting: table("wait"), Ready: table("ready")}
	owner := testOwner{"live"}
	pending := savedTest{"kept"}
	if got := c.Snapshot(&owner, &pending, nil); got.Value != "keptwait" || pending.Value != "kept" {
		t.Fatal(got, pending)
	}
	if got := c.Snapshot(&owner, nil, func(p *testOwner) savedTest { return p.Save() }); got.Value != "liveready" {
		t.Fatal(got)
	}
	type record struct{ live bool }
	type entry struct{ closed *record }
	src := LivePages[record, entry]{Pages: []record{{true}}, WorkPages: []record{{true}}, Visits: []record{{true}}, Undo: []entry{{}, {&record{true}}}, Redo: []entry{{&record{true}}}}
	dst := LivePages[record, entry]{Pages: []record{{}}, WorkPages: []record{{}}, Visits: []record{{}}, Undo: []entry{{}, {&record{}}}, Redo: []entry{{&record{}}}}
	dst.KeepViewports(src, func(c *entry) *record { return c.closed }, func(p *record) *bool { return &p.live })
	if !dst.Pages[0].live || !dst.WorkPages[0].live || !dst.Visits[0].live || dst.Undo[0].closed != nil || !dst.Undo[1].closed.live || !dst.Redo[0].closed.live {
		t.Fatal(dst)
	}
}
