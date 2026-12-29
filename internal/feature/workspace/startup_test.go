package workspace

import (
	"slices"
	"testing"

	"xggit/internal/gitread"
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

func TestStartupArrivalKeepsLaterForegroundAndEquivalentWorktree(t *testing.T) {
	repo := &gitread.Repo{Path: "/new", Common: "/root"}
	describe := func(id int) (*gitread.Repo, bool) {
		if id == 1 {
			return &gitread.Repo{Path: "/offline", Common: "/root"}, true
		}
		if id == 2 {
			return &gitread.Repo{Path: "/existing", Common: "/root"}, false
		}
		return &gitread.Repo{Path: "/other"}, false
	}
	active := func(s int) int { return 10 + s }
	if !StartupFocus(false, true, 2, 2, 12, active) || StartupFocus(true, true, 2, 2, 12, active) || StartupFocus(false, false, 2, 2, 12, active) || StartupFocus(false, true, 2, 2, 10, active) || StartupFocus(false, true, 2, 3, 12, active) {
		t.Fatal("lost original foreground and page")
	}
	if !StartupFocus[int, int](false, true, 0, 0, 0, nil) {
		t.Fatal("empty startup")
	}
	all := slices.All([]int{1, 3, 2})
	main := func(id int) bool { return id == 2 }
	d := Discovery[int]{Repo: repo, Describe: describe, Foreground: 3}
	if got := d.ArrivalFor(false, 2, all, main); got.Existing != 2 || !got.SwitchWorktree || !got.Blocked || got.Activation != nil {
		t.Fatal(got)
	}
	if got := d.ArrivalFor(true, 2, all, main); got.Blocked || !got.SwitchWorktree || got.Activation == nil || got.Activation.Path != "/existing" {
		t.Fatal(got)
	}
	if got := d.ArrivalFor(false, 3, all, main); got.Blocked || got.Existing != 2 || got.Activation != nil {
		t.Fatal(got)
	}
	d.Foreground = 2
	d.Restoring = true
	if got := d.ArrivalFor(true, 2, all, nil); got.Existing != 0 {
		t.Fatal(got)
	}
	if d.MergedFocus(false, 2) != 2 || d.MergedFocus(false, 1) != 0 || d.MergedFocus(true, 2) != 0 {
		t.Fatal("merged focus")
	}
	d.Restoring = false
	if got := d.ArrivalFor(false, 2, slices.All([]int{1, 3}), nil); got.Existing != 0 {
		t.Fatal(got)
	}
	if d.MergedFocus(false, 2) != 0 {
		t.Fatal("merged on manual open")
	}
	d.Repo = &gitread.Repo{Path: "/existing", Common: "/root"}
	if got := d.ArrivalFor(false, 2, all, nil); got.Activation != d.Repo || got.SwitchWorktree || got.Blocked {
		t.Fatal(got)
	}
}

func TestFocusTargetUsesFirstMatchingTabAfterLastRead(t *testing.T) {
	tabs := []string{"other", "target", "target"}
	n := 0
	name := func(i int) string { n++; return tabs[i] }
	all := slices.All([]int{0, 1, 2})
	for _, step := range []Opening{{}, {Read: true, Focus: "target"}} {
		if _, ok := FocusTarget(step, all, name); ok || n != 0 {
			t.Fatal(step, n)
		}
	}
	if got, ok := FocusTarget(Opening{Focus: "target"}, all, name); !ok || got != 1 || n != 2 {
		t.Fatal(got, ok, n)
	}
	if _, ok := FocusTarget(Opening{Focus: "absent"}, all, name); ok || n != 5 {
		t.Fatal(ok, n)
	}
}
