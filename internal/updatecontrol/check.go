// Package updatecontrol decides what an update check may start and publish. It
// owns the checked offer; the application supplies the task and its commit.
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

func (o *Offer) Summary() updateexec.Summary { return o.summary }

// InstallCapability is for the admitted installation only.
func (o *Offer) InstallCapability() updateexec.Candidate { return o.capability }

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

// Backend identifies one update executor. Replacing it invalidates its checks
// even when the replacement returns the same checker.
type Backend interface {
	UpdateChecker() updateexec.Checker
}

// Facts are the live application facts a check is bound to.
type Facts interface {
	Closing() bool
	ProjectionToken() string
	Manager() *selfupdate.Manager
	Backend() Backend
	Job() (generation uint64, busy bool)
}

// Host also runs the work of one admitted check in the application's task slot.
type Host interface {
	Facts
	Start(work func(context.Context) (publish func(Run), err error))
	Recorded(version, build string, automatic bool)
	Failed(automatic bool)
}

// Run is the admitted command's own task. Commit runs apply only while the
// original target is still current.
type Run interface {
	Live() bool
	Commit(kind string, before, after Fact, apply func()) error
	Report(Result)
	Fail(code, message string)
}

// Check is one admitted check, bound to the manager, backend and task
// generation it was prepared for.
type Check struct {
	manager         *selfupdate.Manager
	scope           selfupdate.Scope
	backend         Backend
	beforeToken     string
	generation      uint64
	cancelRequested bool
	automatic       bool
	started         bool
}

func (v *Check) Scope() selfupdate.Scope { return v.scope }

// Owns reports whether generation is the task this check started.
func (v *Check) Owns(generation uint64) bool { return v.started && v.generation == generation }

// Controller belongs to the application's owner goroutine.
type Controller struct {
	localRejected bool
	checked       bool
	offer         *Offer
	offerVersion  uint64
	current       *Check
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

// InstallableOffer returns the current offer only when it can be installed.
func (c *Controller) InstallableOffer() (*Offer, bool) {
	o := c.offer
	if !c.HoldsOffer(o) || o.capability == nil || !selfupdate.ValidVersion(o.summary.Version) {
		return nil, false
	}
	return o, true
}

// HoldsOffer reports whether o is still the offer from the latest check.
func (c *Controller) HoldsOffer(o *Offer) bool {
	return o != nil && c.offer == o && o.revision == c.offerVersion
}

// RetireOffer drops o once it is installed or staged. A newer offer stays.
func (c *Controller) RetireOffer(o *Offer) {
	if o != nil && c.offer == o {
		c.offer = nil
		c.offerVersion++
	}
}

// RejectLocalOffer drops the offer after its local build failed verification.
func (c *Controller) RejectLocalOffer() {
	c.localRejected = true
	c.offer = nil
	c.offerVersion++
}

func (c *Controller) PrepareCheck(h Facts, automatic bool) (*Check, error) {
	manager := h.Manager()
	scope, err := manager.Capture()
	if err != nil {
		return nil, err
	}
	backend := h.Backend()
	if backend == nil || backend.UpdateChecker() == nil || backend.UpdateChecker().Target() != scope.Metadata().Target {
		return nil, fmt.Errorf("缺少原应用的更新执行器")
	}
	generation, _ := h.Job()
	return &Check{manager: manager, scope: scope, backend: backend, beforeToken: h.ProjectionToken(), generation: generation + 1, automatic: automatic}, nil
}

func (c *Controller) ValidCheck(h Facts, v *Check) bool {
	if v == nil || h.Closing() || v.manager == nil || h.Manager() != v.manager || h.Backend() != v.backend || !v.scope.Current() {
		return false
	}
	generation, busy := h.Job()
	if !v.started {
		return !busy && h.ProjectionToken() == v.beforeToken && generation+1 == v.generation
	}
	return c.current == v && generation == v.generation
}

func (c *Controller) ApplyCheck(h Host, v *Check) error {
	if v == nil || v.started || !c.ValidCheck(h, v) {
		return fmt.Errorf("缺少有效的正式更新检查合同")
	}
	v.started = true
	c.current = v
	scope, checker := v.scope, v.backend.UpdateChecker()
	h.Start(func(ctx context.Context) (func(Run), error) {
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
		return func(r Run) { c.publish(h, r, v, offered, info, err) }, err
	})
	return nil
}

func (c *Controller) publish(h Host, r Run, v *Check, offered *Offer, info updateexec.CheckInfo, readErr error) {
	if !r.Live() || !c.ValidCheck(h, v) {
		return
	}
	before := c.Fact(v.scope.Metadata())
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

// CurrentCheck reports whether v is the check that has been started.
func (c *Controller) CurrentCheck(v *Check) bool { return v != nil && c.current == v }

func (c *Controller) CheckCancelRequested() bool {
	return c.current != nil && c.current.cancelRequested
}

// RequestCheckCancel marks v before the application stops its task.
func (c *Controller) RequestCheckCancel(v *Check) { v.cancelRequested = true }

// ReleaseCheck drops everything a finished check could still reach.
func (c *Controller) ReleaseCheck(v *Check) {
	if c.current == v {
		c.current = nil
	}
	v.manager = nil
	v.backend = nil
	v.scope = selfupdate.Scope{}
}
