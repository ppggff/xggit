package feature

import (
	"fmt"
	"slices"
)

// OwnerStatus describes the resolved target, which may differ from the
// foreground while inspecting a command form.
type OwnerStatus struct {
	Repository, Offline, Page bool
}

func (o OwnerStatus) Reason(repository, page, allowOffline bool) string {
	if repository && !o.Repository {
		return "请先打开仓库"
	}
	if repository && o.Offline && !allowOffline {
		return "仓库暂不可用，请重试"
	}
	if page && !o.Page {
		return "没有活动页面"
	}
	return ""
}

// Check receives the caller's opaque context and definition. Only its
// registered adapter knows how to obtain the feature's scoped host.
type Check[C, D any] func(C, D) (stop bool, reason string)

type Availability[C, D any] struct {
	checks       []Check[C, D]
	allowOffline bool
}

func Checks[C, D any](checks ...Check[C, D]) Availability[C, D] {
	return Availability[C, D]{checks: slices.Clone(checks)}
}

// Prerequisites fixes the exception order once during registration.
type Prerequisites[C, D any] struct{ Closing, Owner, Window Check[C, D] }

func (p Prerequisites[C, D]) ForRule(rule Check[C, D], windowless, first, offline bool) Availability[C, D] {
	if windowless {
		return Checks(p.Closing, p.Owner, rule)
	}
	if first {
		return Checks(p.Closing, rule, p.Owner, p.Window)
	}
	return Availability[C, D]{checks: []Check[C, D]{p.Closing, p.Owner, rule, p.Window}, allowOffline: offline}
}
func (p Availability[C, D]) AllowsOffline() bool { return p.allowOffline }
func (p Availability[C, D]) Validate() error {
	if len(p.checks) == 0 {
		return fmt.Errorf("missing command availability contract")
	}
	for _, check := range p.checks {
		if check == nil {
			return fmt.Errorf("missing command availability rule")
		}
	}
	return nil
}

func (p Availability[C, D]) Reason(context C, definition D, text func(string) string) string {
	if len(p.checks) == 0 {
		return "命令缺少可用合同"
	}
	for _, check := range p.checks {
		if check == nil {
			return "命令缺少可用合同"
		}
		stop, reason := check(context, definition)
		if reason != "" || stop {
			return text(reason)
		}
	}
	return ""
}

// RowRules binds result and presentation commands individually. All other
// availability IDs belong to a whole feature rule.
type RowRules[C, D any] map[string]func(C, D) string

func (id AvailabilityID) PerRow() bool { return id == AvailableResult || id == AvailablePresentation }

func (r RowRules[C, D]) AddRule(id string, check func(C, D) string) {
	if r[id] != nil {
		panic("duplicate availability rules: " + id)
	}
	r[id] = check
}
func (r RowRules[C, D]) Require(id string, availability AvailabilityID, shared bool, fallback func(C, D) string) {
	if shared {
		if availability != AvailableResult || r[id] != nil {
			panic("conflicting result rules: " + id)
		}
		r[id] = fallback
	}
	if availability.PerRow() && r[id] == nil {
		panic("missing row rule: " + id)
	}
}
