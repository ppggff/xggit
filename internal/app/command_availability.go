package app

// Registration. Combine each declared rule with checks for the current window, repository,
// page and any shared result list.

import (
	"xggit/internal/feature"

	"xggit/internal/pagekind"
)

// The catalog uses the foreground owner. A bound form supplies its own
// resolved page and arguments without temporarily activating that page.
type availabilityContext struct {
	*App
	owner  *session
	page   *page
	args   commandInput
	source string
	before *UIStateSnapshot // Non-nil only while answering a query.
}
type availabilityRule func(availabilityContext, commandDefinition) (bool, string)
type availabilityProfile struct {
	rules            []availabilityRule
	allowUnavailable bool
}

const (
	availableUserSequence feature.AvailabilityID = "user-sequence-plan"
	availableBase         feature.AvailabilityID = feature.AvailableBase
	availableObservation  feature.AvailabilityID = feature.AvailableObservation
	availableOutput       feature.AvailabilityID = "command-output"

	availableResult feature.AvailabilityID = feature.AvailableResult

	availablePresentation feature.AvailabilityID = feature.AvailablePresentation
)

var commandAvailabilityProfiles map[feature.AvailabilityID]availabilityProfile

func availabilityCheck(check func(availabilityContext, commandDefinition) string) availabilityRule {
	return func(a availabilityContext, d commandDefinition) (bool, string) { return false, check(a, d) }
}
func availabilityFinish(check func(availabilityContext, commandDefinition) string) availabilityRule {
	return func(a availabilityContext, d commandDefinition) (bool, string) { return true, check(a, d) }
}
func availableClosing(a availabilityContext, _ commandDefinition) string {
	if a.closing {
		return "应用正在关闭"
	}
	return ""
}
func availableOwner(a availabilityContext, d commandDefinition) string {
	s := a.owner
	if d.repository && (s == nil || s.repo == nil) {
		return "请先打开仓库"
	}
	if d.repository && s.unavailable.Present() && !commandAvailabilityProfiles[d.contract.availability].allowUnavailable {
		return "仓库暂不可用，请重试"
	}
	if d.page && a.page == nil {
		return "没有活动页面"
	}
	return ""
}
func availableWindow(a availabilityContext, d commandDefinition) string {
	if d.async && a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	return ""
}
func buildCommandAvailabilityProfiles(features []registeredFeature) map[feature.AvailabilityID]availabilityProfile {
	closing, owner, window := availabilityCheck(availableClosing), availabilityCheck(availableOwner), availabilityCheck(availableWindow)
	base := func(extra ...availabilityRule) availabilityProfile {
		return availabilityProfile{rules: append(append([]availabilityRule{closing, owner}, extra...), window)}
	}
	terminal := func(check func(availabilityContext, commandDefinition) string) availabilityProfile {
		return availabilityProfile{rules: []availabilityRule{closing, availabilityFinish(check)}}
	}
	rows := map[string]func(availabilityContext, commandDefinition) string{} // of features, by command
	row := base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
		available := rows[d.ID]
		return available(a, d)
	}))
	sharedResults := func(a availabilityContext, d commandDefinition) string {
		if a.workspaceModalOpen() {
			return "请先关闭当前面板"
		}
		if a.page.Kind() == pagekind.Search {
			return a.searchHost().Page().Blocked()
		}
		return historyResultsDisabled(a.page, d.ID)
	}
	profiles := map[feature.AvailabilityID]availabilityProfile{
		availableUserSequence: terminal(func(a availabilityContext, d commandDefinition) string { return a.sequenceDisabled(d.ID) }),
		availableBase:         base(),
		availableObservation:  {rules: []availabilityRule{availabilityFinish(func(availabilityContext, commandDefinition) string { return "" })}},
		availableOutput: {rules: []availabilityRule{availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			return a.commandPanel.OutputDisabled()
		}), closing, owner, window}},
		availableResult: row, availablePresentation: row,
	}
	for _, f := range features {
		for _, rule := range f.rules {
			if rule.id == availableResult || rule.id == availablePresentation {
				if rule.first || rule.windowless {
					panic("rows need a page and a window: " + f.name)
				}
				for _, c := range f.commands {
					if c.Availability == rule.id {
						if rows[c.ID] != nil {
							panic("duplicate availability rules: " + c.ID)
						}
						rows[c.ID] = rule.unavailable
					}
				}
				continue
			}
			if _, exists := profiles[rule.id]; exists {
				panic("duplicate availability rules: " + string(rule.id))
			}
			if rule.windowless {
				profiles[rule.id] = availabilityProfile{rules: []availabilityRule{closing, owner, availabilityCheck(rule.unavailable)}}
				continue
			}
			if rule.first {
				profiles[rule.id] = availabilityProfile{rules: []availabilityRule{closing, availabilityCheck(rule.unavailable), owner, window}}
				continue
			}
			profile := base(availabilityCheck(rule.unavailable))
			profile.allowUnavailable = rule.allowUnavailable
			profiles[rule.id] = profile
		}
	}
	for _, f := range features {
		for _, c := range f.commands {
			if c.SharedResults {
				if c.Availability != availableResult || rows[c.ID] != nil {
					panic("conflicting result rules: " + c.ID)
				}
				rows[c.ID] = sharedResults
			}
			if (c.Availability == availablePresentation || c.Availability == availableResult) && rows[c.ID] == nil {
				panic("missing row rule: " + c.ID)
			}
		}
	}
	return profiles
}

func (a *App) registeredCommandAvailability(d commandDefinition, args commandInput) string {
	owner := a.current()
	var target *page
	if owner != nil {
		target = owner.current()
	}
	return (availabilityContext{App: a, owner: owner, page: target, args: args}).reason(d)
}

func (a availabilityContext) reason(d commandDefinition) string {
	profile, ok := commandAvailabilityProfiles[d.contract.availability]
	if !ok || len(profile.rules) == 0 {
		return "命令缺少可用合同"
	}
	for _, check := range profile.rules {
		if check == nil {
			return "命令缺少可用合同"
		}
		stop, reason := check(a, d)
		if reason != "" || stop {
			return a.tr(reason)
		}
	}
	return ""
}
