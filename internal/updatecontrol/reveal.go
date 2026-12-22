package updatecontrol

import (
	"context"
	"errors"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

const revealTimeout = 15 * time.Second

// RevealFact is both the receipt and the data of updates.recovery.reveal.
// Accepted means the system took the request, not that the script ran.
type RevealFact struct {
	Target         string `json:"target"`
	Identity       string `json:"identity"`
	TransactionID  string `json:"transactionId"`
	Version        string `json:"version"`
	Path           string `json:"path"`
	SHA256         string `json:"sha256"`
	Bytes          int64  `json:"bytes"`
	Generation     uint64 `json:"generation"`
	TaskGeneration uint64 `json:"taskGeneration"`
	Started        bool   `json:"started"`
	Accepted       bool   `json:"accepted"`
	ProcessID      int    `json:"processId,omitempty"`
}

// RevealFacts add the transaction whose recovery tool is revealed.
type RevealFacts interface {
	BackendFacts
	Transaction() selfupdate.Transaction
}

// RevealHost also runs the work of one admitted reveal in its own task slot.
type RevealHost interface {
	RevealFacts
	Start(work func(context.Context) (publish func(Run[RevealFact, RevealFact]), err error))
}

// Reveal is one admitted request to show a retained recovery tool.
type Reveal struct {
	task        binding
	backend     Backend
	transaction selfupdate.Transaction
}

func (v *Reveal) Scope() selfupdate.Scope { return v.task.scope }
func (v *Reveal) TransactionID() string   { return v.transaction.ID }

// Owns reports whether generation is the task this reveal started.
func (v *Reveal) Owns(generation uint64) bool { return v.task.owns(generation) }

func (v *Reveal) Fact() RevealFact {
	m := v.task.scope.Metadata()
	return RevealFact{Target: m.Target, Identity: m.Identity, TransactionID: v.transaction.ID, Version: v.transaction.Version, Generation: m.Generation, TaskGeneration: v.task.generation}
}

// RevealController belongs to the application's owner goroutine.
type RevealController struct {
	current *Reveal
}

func (c *RevealController) PrepareReveal(h RevealFacts) (*Reveal, error) {
	task, err := bind(h)
	if err != nil {
		return nil, err
	}
	backend := h.Backend()
	if backend == nil || backend.RecoveryRevealer() == nil || backend.RecoveryRevealer().Target() != task.scope.Metadata().Target {
		return nil, fmt.Errorf("缺少原应用的恢复定位执行器")
	}
	return &Reveal{task: task, backend: backend, transaction: h.Transaction()}, nil
}

func (c *RevealController) ValidReveal(h RevealFacts, v *Reveal) bool {
	return v != nil && h.Transaction() == v.transaction && h.Backend() == v.backend && v.task.valid(h, c.current == v)
}

func (c *RevealController) ApplyReveal(h RevealHost, v *Reveal) error {
	if v == nil || v.task.started || !c.ValidReveal(h, v) {
		return fmt.Errorf("缺少有效的正式恢复定位合同")
	}
	v.task.started = true
	c.current = v
	manager, scope, transaction, revealer := v.task.manager, v.task.scope, v.transaction, v.backend.RecoveryRevealer()
	h.Start(func(ctx context.Context) (func(Run[RevealFact, RevealFact]), error) {
		var metadata selfupdate.RecoveryMetadata
		var outcome updateexec.RevealResult
		ctx, release, err := scope.Bind(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		ctx, cancel := context.WithTimeout(ctx, revealTimeout)
		defer cancel()
		location, err := manager.CaptureRecovery(transaction)
		if err == nil {
			metadata = location.Metadata()
			err = location.Validate()
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			outcome, err = revealer.RevealRecovery(ctx, scope.Metadata().Target, metadata.Path)
		}
		if outcome.Accepted && (!outcome.Started || outcome.ProcessID <= 0 || err != nil) {
			outcome.Accepted = false
			err = errors.Join(err, fmt.Errorf("恢复工具定位执行器返回了矛盾的接收结果"))
		}
		if outcome.Started && outcome.ProcessID <= 0 {
			outcome.Started = false
			err = errors.Join(err, fmt.Errorf("恢复工具定位执行器缺少实际进程身份"))
		}
		if err == nil && !outcome.Accepted {
			err = fmt.Errorf("恢复工具定位请求未被接收")
		}
		// Report any actual launch prefix before cancellation/error settlement.
		return func(r Run[RevealFact, RevealFact]) { c.publish(h, r, v, metadata, outcome, err) }, err
	})
	return nil
}

func (c *RevealController) publish(h RevealFacts, r Run[RevealFact, RevealFact], v *Reveal, metadata selfupdate.RecoveryMetadata, outcome updateexec.RevealResult, requestErr error) {
	if !r.Live() || !c.ValidReveal(h, v) {
		return
	}
	before := v.Fact()
	before.Path, before.SHA256, before.Bytes = metadata.Path, metadata.SHA256, metadata.Bytes
	after := before
	after.Started, after.Accepted, after.ProcessID = outcome.Started, outcome.Accepted, outcome.ProcessID
	if outcome.Started {
		kind := "update.recovery.reveal.started"
		if outcome.Accepted {
			kind = "update.recovery.reveal.accepted"
		}
		if r.Commit(kind, before, after, func() { r.Report(after) }) != nil {
			return
		}
	} else {
		r.Report(after)
	}
	if requestErr != nil && !errors.Is(requestErr, context.Canceled) {
		r.Fail("update_reveal_failed", requestErr.Error())
	}
}

// ReleaseReveal drops everything a finished reveal could still reach.
func (c *RevealController) ReleaseReveal(v *Reveal) {
	if c.current == v {
		c.current = nil
	}
	v.task.release()
	v.backend = nil
}
