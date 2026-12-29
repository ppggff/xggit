package body

import (
	"strconv"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestSelectionRequestSkipsOldAndUnrelatedCommands(t *testing.T) {
	p := fileFixture().file
	current := &Selection{choice: p.Choice, path: "a", guard: p.Guard, ready: true}
	old := *current
	old.guard.PageIncarnation++
	log := []*Selection{nil, current, current, &old, nil}
	captures := 0
	lookup := func(n int) *UIFileRequest {
		return LatestSelection(n, func(i int) (*Selection, string, string) { return log[i], strconv.Itoa(i), "running" }, func() (Choice, cmdkernel.Guard) { captures++; return p.Choice, p.Guard })
	}
	if lookup(1) != nil || captures != 0 {
		t.Fatal("read a page with no file command")
	}
	if got := lookup(len(log)); got == nil || *got != (UIFileRequest{"2", "a", "running"}) || captures != 1 {
		t.Fatal(got, captures)
	}
	p.Selection++
	if lookup(len(log)) != nil || captures != 2 {
		t.Fatal("stale request")
	}
	if current.PrepareRead(nil) != nil {
		t.Fatal("reused document dispatched a task")
	}
	current.ready = false
	if current.PrepareRead(func(path string) SelectionInput {
		if path != "a" {
			t.Fatal(path)
		}
		return SelectionInput{}
	}) == nil {
		t.Fatal("missing read")
	}
}
func TestSelectionAvailabilityAndExpansion(t *testing.T) {
	if ClosedFilePage().Blocked == "" {
		t.Fatal("closed file available")
	}
	p := FilePage{}.WithAvailability(true, "", "input_blocked", nil)
	if p.Blocked != "仓库暂不可用，请重试" || !p.Failed {
		t.Fatal(p)
	}
	p = p.WithAvailability(false, "", "", func() string { return "waiting" })
	if p.Failed || p.Blocked != "waiting" {
		t.Fatal(p)
	}
	pub := Publication{Expansion: 3}
	if pub.KeepExpansion(3) || !pub.KeepExpansion(4) {
		t.Fatal("lost manual expansion")
	}
}
