package updatecontrol

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

type revealer struct {
	target  string
	calls   int
	path    string
	left    time.Duration
	outcome updateexec.RevealResult
	err     error
}

func (r *revealer) Target() string { return r.target }
func (r *revealer) RevealRecovery(ctx context.Context, _, path string) (updateexec.RevealResult, error) {
	r.calls++
	r.path = path
	if deadline, ok := ctx.Deadline(); ok {
		r.left = time.Until(deadline)
	}
	return r.outcome, r.err
}

// revealHost is both the application and the command's run.
type revealHost struct {
	*host
	transaction selfupdate.Transaction
	publish     func(Run[RevealFact, RevealFact])
	before      RevealFact
	after       RevealFact
	result      RevealFact
}

func (h *revealHost) Transaction() selfupdate.Transaction { return h.transaction }
func (h *revealHost) Start(work func(context.Context) (func(Run[RevealFact, RevealFact]), error)) {
	h.seq++
	h.busy = true
	h.publish, h.workErr = work(context.Background())
}
func (h *revealHost) Commit(kind string, before, after RevealFact, apply func()) error {
	h.calls = append(h.calls, kind)
	h.before, h.after = before, after
	if h.commitErr == nil {
		apply()
	}
	return h.commitErr
}
func (h *revealHost) Report(r RevealFact) { h.result = r; h.calls = append(h.calls, "report") }

// revealFixture saves a finished transaction with its retained recovery tool.
func revealFixture(t *testing.T) (*revealHost, *revealer) {
	t.Helper()
	base, _ := fixture(t)
	m := base.manager.Metadata()
	tx := selfupdate.Transaction{Schema: 1, Architecture: "darwin-test", ID: strings.Repeat("a", 32), Target: m.Target, Identity: m.Identity, From: "0.9.0", Version: "1.0.0", Phase: "healthy"}
	script := base.manager.RecoveryScript(tx)
	data, err := json.Marshal(tx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.StateDir, "updates", "transaction.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if tx, err = base.manager.Load(); err != nil {
		t.Fatal(err)
	}
	client := &revealer{target: m.Target, outcome: updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 42}}
	base.backend.revealer = client
	return &revealHost{host: base, transaction: tx}, client
}

func startReveal(t *testing.T, c *RevealController, h *revealHost) *Reveal {
	t.Helper()
	v, err := c.PrepareReveal(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ApplyReveal(h, v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRevealPublishesTheRetainedTool(t *testing.T) {
	h, client := revealFixture(t)
	c := &RevealController{}
	v := startReveal(t, c, h)
	h.publish(h)
	wantCalls(t, h.host, "update.recovery.reveal.accepted", "report")
	want := h.manager.RecoveryScript(h.transaction)
	if client.left <= 0 || client.left > 15*time.Second {
		t.Fatal("reveal has the wrong deadline", client.left)
	}
	if client.path != want || h.result != h.after || h.after.Path != want || h.after.Bytes != 10 || h.after.SHA256 == "" ||
		h.after.TransactionID != h.transaction.ID || h.after.TaskGeneration != h.seq || h.after.ProcessID != 42 {
		t.Fatal(client.path, h.after, h.result)
	}
	if h.before.Started || h.before.Accepted || h.before.ProcessID != 0 || h.before.Path != want {
		t.Fatal("receipt does not start from the unstarted request", h.before)
	}
	if !v.Owns(h.seq) || v.Owns(h.seq+1) {
		t.Fatal("reveal has the wrong task")
	}
	c.ReleaseReveal(v)
	if c.current != nil || v.task.manager != nil || v.task.backend != nil || v.task.scope.Current() {
		t.Fatal("released reveal kept authority")
	}
}

func TestRevealReportsOnlyWhatStarted(t *testing.T) {
	failed := errors.New("helper failed")
	for name, tc := range map[string]struct {
		outcome updateexec.RevealResult
		err     error
		want    []string
	}{
		"not started":      {updateexec.RevealResult{}, failed, []string{"report", "update_reveal_failed"}},
		"not accepted":     {updateexec.RevealResult{}, nil, []string{"report", "update_reveal_failed"}},
		"started":          {updateexec.RevealResult{Started: true, ProcessID: 42}, failed, []string{"update.recovery.reveal.started", "report", "update_reveal_failed"}},
		"canceled":         {updateexec.RevealResult{Started: true, ProcessID: 42}, context.Canceled, []string{"update.recovery.reveal.started", "report"}},
		"accepted, failed": {updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 42}, failed, []string{"update.recovery.reveal.started", "report", "update_reveal_failed"}},
		"accepted only":    {updateexec.RevealResult{Accepted: true, ProcessID: 42}, nil, []string{"report", "update_reveal_failed"}},
		"no process":       {updateexec.RevealResult{Started: true, Accepted: true}, nil, []string{"report", "update_reveal_failed"}},
	} {
		t.Run(name, func(t *testing.T) {
			h, client := revealFixture(t)
			client.outcome, client.err = tc.outcome, tc.err
			startReveal(t, &RevealController{}, h)
			h.publish(h)
			wantCalls(t, h.host, tc.want...)
			if h.result.Accepted || h.workErr == nil {
				t.Fatal("failed request was accepted", h.result)
			}
		})
	}
}

func TestOldRevealCannotReplaceTheCurrentOne(t *testing.T) {
	h, _ := revealFixture(t)
	c := &RevealController{}
	old := startReveal(t, c, h)
	late := h.publish
	h.busy = false
	next := startReveal(t, c, h)
	// Reusing the old generation leaves only the controller to tell them apart.
	h.seq = old.task.generation
	late(h)
	if len(h.calls) != 0 {
		t.Fatal("old reveal was published", h.calls)
	}
	h.seq = next.task.generation
	c.ReleaseReveal(old)
	h.publish(h)
	wantCalls(t, h.host, "update.recovery.reveal.accepted", "report")
}

func TestRefusedRevealCommitStopsThere(t *testing.T) {
	h, client := revealFixture(t)
	client.outcome.Accepted, client.err = false, errors.New("helper failed")
	h.commitErr = errors.New("refused")
	startReveal(t, &RevealController{}, h)
	h.publish(h)
	wantCalls(t, h.host, "update.recovery.reveal.started")
}

func TestChangedRecoveryToolIsNotRevealed(t *testing.T) {
	h, client := revealFixture(t)
	if err := os.Remove(h.manager.RecoveryScript(h.transaction)); err != nil {
		t.Fatal(err)
	}
	startReveal(t, &RevealController{}, h)
	h.publish(h)
	wantCalls(t, h.host, "report", "update_reveal_failed")
	if client.calls != 0 {
		t.Fatal("missing recovery tool reached the system")
	}
}

func TestLateRevealNeedsOriginalTarget(t *testing.T) {
	for name, change := range map[string]func(*revealHost){
		"manager":     func(h *revealHost) { h.manager = &selfupdate.Manager{} },
		"backend":     func(h *revealHost) { h.backend = &backend{revealer: h.backend.revealer} },
		"transaction": func(h *revealHost) { h.transaction.Error = "changed" },
		"generation":  func(h *revealHost) { h.seq++ },
		"closing":     func(h *revealHost) { h.closing = true },
		"scope":       func(h *revealHost) { h.manager.Close() },
		"run":         func(h *revealHost) { h.dead = true },
	} {
		h, _ := revealFixture(t)
		startReveal(t, &RevealController{}, h)
		change(h)
		h.publish(h)
		if len(h.calls) != 0 {
			t.Fatal("late reveal was published", name, h.calls)
		}
	}
}

func TestPreparedRevealIsRefusedAfterItsStateChanges(t *testing.T) {
	for name, change := range map[string]func(*revealHost){
		"token":       func(h *revealHost) { h.token = "changed" },
		"busy":        func(h *revealHost) { h.busy = true },
		"generation":  func(h *revealHost) { h.seq++ },
		"transaction": func(h *revealHost) { h.transaction = selfupdate.Transaction{} },
	} {
		h, client := revealFixture(t)
		c := &RevealController{}
		v, err := c.PrepareReveal(h)
		if err != nil {
			t.Fatal(err)
		}
		change(h)
		if c.ApplyReveal(h, v) == nil || client.calls != 0 {
			t.Fatal("stale reveal started", name)
		}
	}
	h, client := revealFixture(t)
	c := &RevealController{}
	v := startReveal(t, c, h)
	if c.ApplyReveal(h, v) == nil || c.ApplyReveal(h, nil) == nil || client.calls != 1 {
		t.Fatal("reveal started twice or without preparation")
	}
}

func TestPrepareRevealNeedsTheOriginalTargetsExecutor(t *testing.T) {
	h, client := revealFixture(t)
	c := &RevealController{}
	client.target = "/other.app"
	for name, b := range map[string]*backend{"foreign": h.backend, "missing": {}, "none": nil} {
		h.backend = b
		if _, err := c.PrepareReveal(h); err == nil {
			t.Fatal("reveal accepted another executor", name)
		}
	}
}
