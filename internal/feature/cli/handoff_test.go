package cli

import (
	"slices"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

func TestHandoffOnlyBindsTheSelectedEffects(t *testing.T) {
	var effects []string
	note := func(name string) { effects = append(effects, name) }
	admission := &Admission{}
	saved := Saved{Enabled: true}
	state := State{}.WithReport(3)
	if Configure.Inputs(state, saved, nil, nil).Saved != saved || Set.Inputs(state, Saved{}, admission, nil).Admission != admission || Clear.Inputs(state, Saved{}, admission, nil).Admission != admission {
		t.Fatal("wrong command inputs")
	}
	in := Report.Inputs(state, Saved{}, nil, func() ReportSession { return ReportSession{true, false, true, 3} })
	if !in.Connection || !in.Usage || in.Feedback || !in.State.ReportVisible(true, in.Session) {
		t.Fatal(in)
	}
	same := true
	h := CommandBindings{
		Settings: func(v Saved) (func() error, func()) {
			if v != saved {
				t.Fatal(v)
			}
			return func() error { note("save"); return nil }, func() { note("install") }
		},
		Report: func() (bool, State, bool, uint64) { return same, state, true, 3 },
		ClearReport: func(usage, feedback bool) error {
			if !usage || feedback {
				t.Fatal("report settings")
			}
			note("clear")
			return nil
		},
		Publish: func() { note("publish") }, Live: func(MarkGroup) bool { return false }, Text: func(s string) string { return s },
	}
	p, err := (Change{action: Configure, access: Restore(saved)}).Auxiliary(h)
	if err != nil || p.Validate != nil || len(effects) != 0 || p.Persist() != nil {
		t.Fatal(err, effects)
	}
	p.Install()
	p, err = (Change{action: Report, clear: true, usage: true, visible: true, session: 3}).Auxiliary(h)
	if err != nil || p.Validate() != nil {
		t.Fatal(err)
	}
	same = false
	if p.Validate() == nil {
		t.Fatal("server replaced")
	}
	same = true
	if p.Persist() != nil {
		t.Fatal("clear")
	}
	p.Install()
	if !slices.Equal(effects, []string{"save", "install", "clear", "publish"}) {
		t.Fatal(effects)
	}
	if p, err := (Change{action: Set}).Auxiliary(h); err != nil || p.Validate() == nil {
		t.Fatal("inactive mark")
	}
	if p, err := (Change{action: Clear}).Auxiliary(h); err != nil || p.Validate != nil || p.Persist != nil {
		t.Fatal("unexpected effect")
	}
	if _, err := (Change{action: Show}).Auxiliary(h); err == nil {
		t.Fatal("wrong coordinator")
	}
	yes := func() bool { return true }
	view := func() string { return "v" }
	c := Change{action: Show, location: Location{ProjectionToken: "v"}}
	if !c.location.Matches(true, yes, view) || c.location.Matches(false, nil, nil) {
		t.Fatal("match")
	}
	if _, err := c.ShowCommand(nil, true, nil, nil); err == nil {
		t.Fatal("missing ticket")
	}
	if id, err := c.ShowCommand(&ShowTicket{originalView: "v"}, true, yes, view); err != nil || id != "ui.show" {
		t.Fatal(id, err)
	}
}

func TestPublicResultKeepsRunAndProjectsOriginalExecution(t *testing.T) {
	req := automation.Request{RequestID: "r", Run: "live"}
	if res := PublicResult(req, "other", nil, nil); res.Error.Code != "stale_run" {
		t.Fatal(res)
	}
	if res := PublicResult(req, "live", func(string) (cmdexec.Result, bool) { return cmdexec.Result{}, false }, nil); res.Error.Code != "unknown_request" {
		t.Fatal(res)
	}
	res := PublicResult(req, "live", func(id string) (cmdexec.Result, bool) {
		return cmdexec.Result{RequestID: id, Status: "accepted", Data: "original"}, true
	}, func(data any) *SequenceProgress {
		if data != "original" {
			t.Fatal(data)
		}
		return &SequenceProgress{Completed: 1, Total: 3}
	})
	if res.Ready || ObjectMap(res)["sequence"] == nil || ObjectMap(res)["requestId"] != "r" {
		t.Fatal(string(res.Data))
	}
}
