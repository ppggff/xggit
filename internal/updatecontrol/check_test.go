package updatecontrol

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

type candidate struct{ summary updateexec.Summary }

func (c candidate) Summary() updateexec.Summary { return c.summary }
func (c candidate) Install(context.Context, string, func(int64, int64), selfupdate.InstallTransaction) error {
	return errors.New("a check must not install")
}

type checker struct {
	target string
	info   updateexec.CheckInfo
	offer  updateexec.Candidate
	err    error
}

func (c *checker) Target() string { return c.target }
func (c *checker) Check(context.Context) (updateexec.Candidate, updateexec.CheckInfo, error) {
	return c.offer, c.info, c.err
}

type backend struct {
	checker  updateexec.Checker
	revealer updateexec.Revealer
}

func (b *backend) UpdateChecker() updateexec.Checker     { return b.checker }
func (b *backend) RecoveryRevealer() updateexec.Revealer { return b.revealer }

// host is both the application and the command's run, and records call order.
type host struct {
	closing   bool
	token     string
	manager   *selfupdate.Manager
	backend   *backend
	seq       uint64
	busy      bool
	dead      bool
	commitErr error
	publish   func(Run[Fact, Result])
	workErr   error
	calls     []string
	before    Fact
	after     Fact
	result    Result
}

func (h *host) Closing() bool                { return h.closing }
func (h *host) ProjectionToken() string      { return h.token }
func (h *host) Manager() *selfupdate.Manager { return h.manager }
func (h *host) Job() (uint64, bool)          { return h.seq, h.busy }
func (h *host) Backend() Backend {
	if h.backend == nil {
		return nil
	}
	return h.backend
}
func (h *host) Start(work func(context.Context) (func(Run[Fact, Result]), error)) {
	h.seq++
	h.busy = true
	h.publish, h.workErr = work(context.Background())
}
func (h *host) Recorded(string, string, bool) { h.calls = append(h.calls, "recorded") }
func (h *host) Failed(bool)                   { h.calls = append(h.calls, "failed") }
func (h *host) Live() bool                    { return !h.dead }
func (h *host) Commit(kind string, before, after Fact, apply func()) error {
	h.calls = append(h.calls, kind)
	h.before, h.after = before, after
	if h.commitErr == nil {
		apply()
	}
	return h.commitErr
}
func (h *host) Report(r Result)     { h.result = r; h.calls = append(h.calls, "report") }
func (h *host) Fail(code, _ string) { h.calls = append(h.calls, code) }

func fixture(t *testing.T) (*host, *checker) {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, "owned.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, root, "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	client := &checker{target: m.Metadata().Target}
	return &host{token: "original", manager: m, backend: &backend{checker: client}}, client
}

func start(t *testing.T, c *Controller, h *host) *Check {
	t.Helper()
	v, err := c.PrepareCheck(h, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ApplyCheck(h, v); err != nil {
		t.Fatal(err)
	}
	return v
}

func finish(c *Controller, h *host, v *Check) {
	h.publish(h)
	h.busy = false
	c.ReleaseCheck(v)
}

func check(t *testing.T, c *Controller, h *host) {
	t.Helper()
	h.calls = nil
	finish(c, h, start(t, c, h))
}

func wantCalls(t *testing.T, h *host, want ...string) {
	t.Helper()
	if len(h.calls) != len(want) {
		t.Fatal(h.calls, want)
	}
	for i := range want {
		if h.calls[i] != want[i] {
			t.Fatal(h.calls, want)
		}
	}
}

func TestCheckPublishesOfferAndNoUpdateClearsIt(t *testing.T) {
	h, client := fixture(t)
	c := &Controller{}
	client.offer = candidate{updateexec.Summary{Version: "1.1.0", Build: "7"}}
	check(t, c, h)
	wantCalls(t, h, "update.checked", "recorded", "report")
	offer, ok := c.installableOffer()
	if !ok || offer.capability == nil || offer.summary.Build != "7" || !c.holdsOffer(offer) || !c.Checked() {
		t.Fatal(offer, ok)
	}
	if h.before.Available || !h.after.Available || h.after.OfferVersion != 1 || h.result != (Result{Checked: true, Available: true, Version: "1.1.0", Build: "7"}) {
		t.Fatal(h.before, h.after, h.result)
	}
	client.offer = nil
	check(t, c, h)
	if _, ok := c.Available(); ok || c.holdsOffer(offer) || c.OfferVersion() != 2 {
		t.Fatal("no-update result kept the old offer")
	}
}

func TestFailedCheckKeepsRemoteOfferAndDropsLocalOne(t *testing.T) {
	for _, build := range []string{"", "7"} {
		h, client := fixture(t)
		c := &Controller{}
		client.offer = candidate{updateexec.Summary{Version: "1.1.0", Build: build}}
		check(t, c, h)
		client.offer, client.err, client.info.LocalRejected = nil, errors.New("offline"), true
		check(t, c, h)
		_, kept := c.Available()
		if kept != (build == "") || !c.LocalRejected() || !c.Checked() {
			t.Fatal(build, kept, c.LocalRejected())
		}
		if build == "" {
			wantCalls(t, h, "failed", "update_check_failed")
		} else {
			wantCalls(t, h, "update.offer.invalidated", "failed", "update_check_failed")
		}
	}
}

func TestInvalidVersionIsAFailedCheck(t *testing.T) {
	h, client := fixture(t)
	c := &Controller{}
	client.offer = candidate{updateexec.Summary{Version: "invalid"}}
	check(t, c, h)
	wantCalls(t, h, "failed", "update_check_failed")
	if _, ok := c.Available(); ok || c.Checked() || h.workErr == nil {
		t.Fatal("invalid version was offered")
	}
}

func TestRefusedCommitLeavesStateAndReportsNothingElse(t *testing.T) {
	h, client := fixture(t)
	c := &Controller{}
	client.offer = candidate{updateexec.Summary{Version: "1.1.0", Build: "7"}}
	check(t, c, h)
	h.commitErr = errors.New("refused")
	client.offer, client.err = nil, errors.New("offline")
	check(t, c, h)
	wantCalls(t, h, "update.offer.invalidated")
	client.err = nil
	check(t, c, h)
	wantCalls(t, h, "update.checked")
	if _, ok := c.installableOffer(); !ok || c.OfferVersion() != 1 {
		t.Fatal("refused commit changed the offer")
	}
}

func TestLateResultNeedsOriginalTarget(t *testing.T) {
	for name, change := range map[string]func(*host){
		"manager": func(h *host) { h.manager = &selfupdate.Manager{} },
		// The replacement shares the checker; only the backend identity differs.
		"backend":    func(h *host) { h.backend = &backend{checker: h.backend.checker} },
		"no backend": func(h *host) { h.backend = nil },
		"generation": func(h *host) { h.seq++ },
		"closing":    func(h *host) { h.closing = true },
		"scope":      func(h *host) { h.manager.Close() },
		"run":        func(h *host) { h.dead = true },
	} {
		t.Run(name, func(t *testing.T) {
			h, client := fixture(t)
			c := &Controller{}
			client.offer = candidate{updateexec.Summary{Version: "1.1.0"}}
			start(t, c, h)
			change(h)
			h.publish(h)
			wantCalls(t, h)
			if _, ok := c.Available(); ok {
				t.Fatal("late result was published")
			}
		})
	}
}

func TestPreparedCheckIsRefusedAfterItsStateChanges(t *testing.T) {
	for name, change := range map[string]func(*host){
		"token":      func(h *host) { h.token = "changed" },
		"busy":       func(h *host) { h.busy = true },
		"generation": func(h *host) { h.seq++ },
	} {
		h, _ := fixture(t)
		c := &Controller{}
		v, err := c.PrepareCheck(h, false)
		if err != nil {
			t.Fatal(err)
		}
		change(h)
		if err := c.ApplyCheck(h, v); err == nil || h.publish != nil {
			t.Fatal("stale check started", name)
		}
	}
	h, _ := fixture(t)
	c := &Controller{}
	v := start(t, c, h)
	if c.ApplyCheck(h, v) == nil || c.ApplyCheck(h, nil) == nil {
		t.Fatal("check started twice or without preparation")
	}
}

func TestPrepareNeedsTheOriginalTargetsExecutor(t *testing.T) {
	h, client := fixture(t)
	c := &Controller{}
	client.target = "/other.app"
	if _, err := c.PrepareCheck(h, false); err == nil {
		t.Fatal("another application's executor was accepted")
	}
	h.backend = &backend{}
	if _, err := c.PrepareCheck(h, false); err == nil {
		t.Fatal("missing checker was accepted")
	}
	h.backend = nil
	if _, err := c.PrepareCheck(h, false); err == nil {
		t.Fatal("missing backend was accepted")
	}
}

func running(c *Controller, v *Check) bool {
	current, _ := c.Running()
	return v != nil && current == v
}

func TestCancelMarkEndsWithItsCheck(t *testing.T) {
	h, _ := fixture(t)
	c := &Controller{}
	v := start(t, c, h)
	if !running(c, v) || running(c, nil) || !v.Owns(h.seq) || v.Owns(h.seq+1) || c.CancelRequested() {
		t.Fatal("started check has the wrong identity")
	}
	c.RequestCheckCancel(v)
	if !c.CancelRequested() {
		t.Fatal("cancel request was lost")
	}
	c.ReleaseCheck(v)
	if c.CancelRequested() || running(c, v) || v.backend != nil || v.task != (binding{beforeToken: "original", generation: 1, started: true}) {
		t.Fatal("released check kept authority")
	}
	h.busy = false
	next := start(t, c, h)
	c.ReleaseCheck(v)
	if !running(c, next) {
		t.Fatal("releasing an old check dropped the new one")
	}
}

func TestOfferRetirementOnlyDropsThatOffer(t *testing.T) {
	h, client := fixture(t)
	c := &Controller{}
	client.offer = candidate{updateexec.Summary{Version: "1.1.0"}}
	check(t, c, h)
	old, _ := c.installableOffer()
	check(t, c, h)
	c.retireOffer(old)
	c.retireOffer(nil)
	current, ok := c.installableOffer()
	if !ok || current == old || c.OfferVersion() != 2 {
		t.Fatal("retiring an old offer touched the current one")
	}
	c.retireOffer(current)
	if _, ok := c.Available(); ok || c.OfferVersion() != 3 {
		t.Fatal("installed offer stayed available")
	}
	check(t, c, h)
	c.rejectLocalOffer()
	if _, ok := c.Available(); ok || !c.LocalRejected() || c.OfferVersion() != 5 {
		t.Fatal("rejected offer stayed available")
	}
}

func TestInstallableOfferNeedsCapabilityVersionAndRevision(t *testing.T) {
	valid := updateexec.Summary{Version: "1.1.0"}
	for name, c := range map[string]*Controller{
		"empty":      {},
		"capability": {offer: &Offer{summary: valid, revision: 1}, offerVersion: 1},
		"version":    {offer: &Offer{summary: updateexec.Summary{Version: "bad"}, capability: candidate{}, revision: 1}, offerVersion: 1},
		"revision":   {offer: &Offer{summary: valid, capability: candidate{}, revision: 1}, offerVersion: 2},
	} {
		if _, ok := c.installableOffer(); ok {
			t.Fatal("offer without its contract is installable", name)
		}
	}
}
