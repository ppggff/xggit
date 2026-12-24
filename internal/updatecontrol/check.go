// Package updatecontrol decides what an update check, an installation or a
// recovery reveal may start and publish. It owns the checked offer; the
// application supplies the task slots and their commits.
package updatecontrol

import (
	"context"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

const checkTimeout = 20 * time.Second

// Offer keeps the checker's installation capability with the summary it was
// checked for.
type Offer struct {
	summary    updateexec.Summary
	capability updateexec.Candidate
	revision   uint64
}

// Fact is the copied state recorded in command receipts.
type Fact struct {
	LocalRejected  bool   `json:"localRejected,omitempty"`
	Target         string `json:"target"`
	Identity       string `json:"identity"`
	CurrentVersion string `json:"currentVersion"`
	Generation     uint64 `json:"generation"`
	OfferVersion   uint64 `json:"offerVersion"`
	Version        string `json:"version,omitempty"`
	Build          string `json:"build,omitempty"`
	Available      bool   `json:"available"`
	Checked        bool   `json:"checked"`
}

// Result is the data returned by updates.check.
type Result struct {
	LocalRejected bool   `json:"localRejected,omitempty"`
	Checked       bool   `json:"checked"`
	Available     bool   `json:"available"`
	Version       string `json:"version,omitempty"`
	Build         string `json:"build,omitempty"`
}

// Host also runs the work of one admitted check in the application's task slot.
type Host interface {
	BackendFacts
	Start(work func(context.Context) (publish func(Run[Fact, Result]), err error))
	Recorded(version, build string, automatic bool)
	Failed(automatic bool)
}

// Check is one admitted check.
type Check struct {
	task            binding
	backend         Backend
	cancelRequested bool
	automatic       bool
}

func (v *Check) Scope() selfupdate.Scope { return v.task.scope }

// Owns reports whether generation is the task this check started.
func (v *Check) Owns(generation uint64) bool { return v.task.owns(generation) }

// Controller owns the update slot: the checked offer and the check or
// installation in progress. It belongs to the application's owner goroutine.
type Controller struct {
	localRejected bool
	checked       bool
	offer         *Offer
	offerVersion  uint64
	current       *Check
	install       *Install
	// Numbers of the last installation, kept for display.
	downloaded, total int64
}

func (c *Controller) LocalRejected() bool  { return c.localRejected }
func (c *Controller) Checked() bool        { return c.checked }
func (c *Controller) OfferVersion() uint64 { return c.offerVersion }

// Available copies the current offer's summary for display.
func (c *Controller) Available() (updateexec.Summary, bool) {
	if c.offer == nil {
		return updateexec.Summary{}, false
	}
	return c.offer.summary, true
}

func (c *Controller) Fact(m selfupdate.Metadata) Fact {
	f := Fact{LocalRejected: c.localRejected, Target: m.Target, Identity: m.Identity, CurrentVersion: m.Version, Generation: m.Generation, OfferVersion: c.offerVersion, Checked: c.checked}
	if s, ok := c.Available(); ok {
		f.Available, f.Version, f.Build = true, s.Version, s.Build
	}
	return f
}

// installableOffer returns the current offer only when it can be installed.
func (c *Controller) installableOffer() (*Offer, bool) {
	o := c.offer
	if !c.holdsOffer(o) || o.capability == nil || !selfupdate.ValidVersion(o.summary.Version) {
		return nil, false
	}
	return o, true
}

// holdsOffer reports whether o is still the offer from the latest check.
func (c *Controller) holdsOffer(o *Offer) bool {
	return o != nil && c.offer == o && o.revision == c.offerVersion
}

// retireOffer drops o once it is installed or staged. A newer offer stays.
func (c *Controller) retireOffer(o *Offer) {
	if o != nil && c.offer == o {
		c.offer = nil
		c.offerVersion++
	}
}

// rejectLocalOffer drops the offer after its local build failed verification.
func (c *Controller) rejectLocalOffer() {
	c.localRejected = true
	c.offer = nil
	c.offerVersion++
}

func (c *Controller) PrepareCheck(h BackendFacts, automatic bool) (*Check, error) {
	task, err := bind(h)
	if err != nil {
		return nil, err
	}
	backend := h.Backend()
	if backend == nil || backend.UpdateChecker() == nil || backend.UpdateChecker().Target() != task.scope.Metadata().Target {
		return nil, fmt.Errorf("缺少原应用的更新执行器")
	}
	return &Check{task: task, backend: backend, automatic: automatic}, nil
}

func (c *Controller) ValidCheck(h BackendFacts, v *Check) bool {
	return v != nil && h.Backend() == v.backend && v.task.valid(h, c.current == v)
}

func (c *Controller) ApplyCheck(h Host, v *Check) error {
	if v == nil || v.task.started || !c.ValidCheck(h, v) {
		return fmt.Errorf("缺少有效的正式更新检查合同")
	}
	v.task.started = true
	c.current = v
	scope, checker := v.task.scope, v.backend.UpdateChecker()
	h.Start(func(ctx context.Context) (func(Run[Fact, Result]), error) {
		ctx, release, err := scope.Bind(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		ctx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		candidate, info, err := checker.Check(ctx)
		var offered *Offer
		if err == nil && candidate != nil {
			summary := candidate.Summary()
			if !selfupdate.ValidVersion(summary.Version) {
				err = fmt.Errorf("更新版本格式无效")
			} else {
				offered = &Offer{summary: summary, capability: candidate}
			}
		}
		if ctx.Err() != nil {
			err = ctx.Err()
			offered = nil
		}
		return func(r Run[Fact, Result]) { c.publish(h, r, v, offered, info, err) }, err
	})
	return nil
}

func (c *Controller) publish(h Host, r Run[Fact, Result], v *Check, offered *Offer, info updateexec.CheckInfo, readErr error) {
	if !r.Live() || !c.ValidCheck(h, v) {
		return
	}
	before := c.Fact(v.task.scope.Metadata())
	if readErr != nil {
		if before.Build != "" {
			// An offline fallback must not keep a missing or rejected local offer live.
			after := before
			after.Available, after.Version, after.Build = false, "", ""
			after.OfferVersion++
			after.LocalRejected = info.LocalRejected
			if r.Commit("update.offer.invalidated", before, after, func() {
				c.localRejected = info.LocalRejected
				c.offer = nil
				c.offerVersion = after.OfferVersion
			}) != nil {
				return
			}
		} else {
			c.localRejected = info.LocalRejected
		}
		h.Failed(v.automatic)
		r.Fail("update_check_failed", readErr.Error())
		return
	}
	after := before
	after.LocalRejected = info.LocalRejected
	after.Checked = true
	after.Available = offered != nil
	after.Version, after.Build = "", ""
	after.OfferVersion++
	if offered != nil {
		after.Version, after.Build = offered.summary.Version, offered.summary.Build
		offered.revision = after.OfferVersion
	}
	// The run reports its own commit failure.
	_ = r.Commit("update.checked", before, after, func() {
		c.localRejected = after.LocalRejected
		c.checked = true
		c.offer = offered
		c.offerVersion = after.OfferVersion
		h.Recorded(after.Version, after.Build, v.automatic)
		r.Report(Result{LocalRejected: after.LocalRejected, Checked: true, Available: after.Available, Version: after.Version, Build: after.Build})
	})
}

// Running returns the check or the installation that has been started and not
// released, if there is one.
func (c *Controller) Running() (*Check, *Install) { return c.current, c.install }

// CancelRequested covers whichever task occupies the update slot.
func (c *Controller) CancelRequested() bool {
	if c.install != nil {
		return c.install.cancelRequested
	}
	return c.current != nil && c.current.cancelRequested
}

// RequestCheckCancel marks v before the application stops its task.
func (c *Controller) RequestCheckCancel(v *Check) { v.cancelRequested = true }

// ReleaseCheck drops everything a finished check could still reach.
func (c *Controller) ReleaseCheck(v *Check) {
	if c.current == v {
		c.current = nil
	}
	v.task.release()
	v.backend = nil
}
