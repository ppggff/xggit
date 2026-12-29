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
type availabilityRule = feature.Check[availabilityContext, commandSummary]
type availabilityProfile = feature.Availability[availabilityContext, commandSummary]

const (
	availableUserSequence feature.AvailabilityID = "user-sequence-plan"
	availableBase         feature.AvailabilityID = feature.AvailableBase
	availableObservation  feature.AvailabilityID = feature.AvailableObservation
	availableOutput       feature.AvailabilityID = "command-output"

	availableResult feature.AvailabilityID = feature.AvailableResult

	availablePresentation feature.AvailabilityID = feature.AvailablePresentation
)

var commandAvailabilityProfiles map[feature.AvailabilityID]availabilityProfile

func availabilityCheck(check func(availabilityContext, commandSummary) string) availabilityRule {
	return func(a availabilityContext, d commandSummary) (bool, string) { return false, check(a, d) }
}
func availabilityFinish(check func(availabilityContext, commandSummary) string) availabilityRule {
	return func(a availabilityContext, d commandSummary) (bool, string) { return true, check(a, d) }
}
func availableClosing(a availabilityContext, _ commandSummary) string {
	if a.closing {
		return "应用正在关闭"
	}
	return ""
}
func availableOwner(a availabilityContext, d commandSummary) string {
	s := a.owner
	owner := feature.OwnerStatus{Repository: s != nil && s.repo != nil, Offline: s != nil && s.unavailable.Present(), Page: a.page != nil}
	return owner.Reason(d.repository, d.page, commandAvailabilityProfiles[d.availability].AllowsOffline())
}
func availableWindow(a availabilityContext, d commandSummary) string {
	if d.async && a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	return ""
}
func buildCommandAvailabilityProfiles(features []registeredFeature) map[feature.AvailabilityID]availabilityProfile {
	closing, owner, window := availabilityCheck(availableClosing), availabilityCheck(availableOwner), availabilityCheck(availableWindow)
	order := feature.Prerequisites[availabilityContext, commandSummary]{Closing: closing, Owner: owner, Window: window}
	rows := feature.RowRules[availabilityContext, commandSummary]{}
	row := feature.Checks(closing, owner, availabilityCheck(func(a availabilityContext, d commandSummary) string {
		available := rows[d.ID]
		return available(a, d)
	}), window)
	sharedResults := func(a availabilityContext, d commandSummary) string {
		if a.workspaceModalOpen() {
			return "请先关闭当前面板"
		}
		if a.page.Kind() == pagekind.Search {
			return a.searchHost().Page().Blocked()
		}
		return historyConditionsFor(a.page).Disabled(d.ID, "")
	}
	profiles := map[feature.AvailabilityID]availabilityProfile{
		availableUserSequence: feature.Checks(closing, availabilityFinish(func(a availabilityContext, d commandSummary) string { return a.sequenceDisabled(d.ID) })),
		availableBase:         feature.Checks(closing, owner, window),
		availableObservation:  feature.Checks(availabilityFinish(func(availabilityContext, commandSummary) string { return "" })),
		availableOutput:       feature.Checks(availabilityCheck(func(a availabilityContext, _ commandSummary) string { return a.commandPanel.OutputDisabled() }), closing, owner, window),
		availableResult:       row, availablePresentation: row,
	}
	for _, f := range features {
		for _, rule := range f.rules {
			if rule.id.PerRow() {
				if rule.first || rule.windowless {
					panic("rows need a page and a window: " + f.name)
				}
				for _, c := range f.commands {
					if c.Availability == rule.id {
						rows.AddRule(c.ID, rule.unavailable)
					}
				}
				continue
			}
			if _, exists := profiles[rule.id]; exists {
				panic("duplicate availability rules: " + string(rule.id))
			}
			profiles[rule.id] = order.ForRule(availabilityCheck(rule.unavailable), rule.windowless, rule.first, rule.allowUnavailable)
		}
	}
	for _, f := range features {
		for _, c := range f.commands {
			rows.Require(c.ID, c.Availability, c.SharedResults, sharedResults)
		}
	}
	return profiles
}

func (a *App) registeredCommandAvailability(d commandSummary, args commandInput) string {
	owner := a.current()
	var target *page
	if owner != nil {
		target = owner.current()
	}
	return (availabilityContext{App: a, owner: owner, page: target, args: args}).reason(d)
}

func (a availabilityContext) reason(d commandSummary) string {
	return commandAvailabilityProfiles[d.availability].Reason(a, d, a.tr)
}
