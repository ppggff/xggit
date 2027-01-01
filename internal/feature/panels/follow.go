package panels

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Windows is a point-in-time observation. A receipt may dismiss a window
// only while both its admission and its live identity still agree.
type Windows struct {
	Navigator, Settings, Activity                       bool
	NavigatorRevision, SettingsSession, ActivitySession uint64
	Query, Category                                     string
}

// Follow is a single execution's cursor, never included in saved UI state.
// Consume a trigger before publishing its dismissal: the publication can
// synchronously append another receipt and re-enter the coordinator.
type Follow struct {
	admitted Windows
	through  int
}

func Admit(v Windows, dismissSource bool) Follow {
	v.Navigator = v.Navigator && dismissSource
	return Follow{admitted: v}
}
func (f *Follow) Next(receipts []cmdkernel.Receipt) ([]cmdkernel.Effect, bool) {
	if f.through >= len(receipts) {
		return nil, false
	}
	effects := receipts[f.through].Effects
	f.through++
	return effects, true
}
func (f *Follow) DismissNavigator(kind string, live Windows) bool {
	v := &f.admitted
	if !v.Navigator || (kind != "theme.imported" && kind != feature.FileExported) {
		return false
	}
	v.Navigator = false
	return live.Navigator && live.NavigatorRevision == v.NavigatorRevision && live.Query == v.Query && live.Category == v.Category
}
func OpenedUtility(id string, after cmdkernel.Target, consoleOpen bool) bool {
	p := feature.PanelFact.In(after)
	return p != nil && p.Visible && (p.Panel == "updates" || p.Panel == "diagnostics") || id == "diagnostics.open" && consoleOpen
}
func (f *Follow) DismissSettings(utility bool, live Windows) bool {
	if !f.admitted.Settings || !utility {
		return false
	}
	f.admitted.Settings = false
	return live.Settings && live.SettingsSession == f.admitted.SettingsSession
}

func (w Windows) SameActivity(live Windows) bool {
	return live.Activity && live.ActivitySession == w.ActivitySession
}

func (f *Follow) HasActivity(live Windows) bool {
	return f.admitted.Activity && f.admitted.SameActivity(live)
}

// DismissActivity consumes one successful arrival or utility opening.
// Its command, page lifetime and readiness are resolved by the original
// execution. A window opened in the interim never inherits that intent.
func (f *Follow) DismissActivity(arrived bool, live Windows) bool {
	if !f.admitted.Activity || !arrived {
		return false
	}
	f.admitted.Activity = false
	return f.admitted.SameActivity(live)
}

type Replay struct {
	guard    cmdkernel.Guard
	revision uint64
	filter   string
}

func FollowReplay(id string) bool { return id == "search.replay" }
func BindReplay(guard cmdkernel.Guard, revision uint64, filter string) Replay {
	return Replay{guard: guard, revision: revision, filter: filter}
}
func ReplayReady(effect cmdkernel.Effect) bool {
	page := feature.PublishedPage(effect)
	return page.Delivery == feature.BodyDelivery && page.Ready
}
func (r Replay) Match(open bool, revision uint64, filter string) (cmdkernel.Guard, bool) {
	return r.guard, open && r.revision == revision && r.filter == filter
}

// Submission separates a palette command's immediate dismissal from
// asynchronous receipt-driven dismissal. A command opening the navigator
// itself keeps the new window visible.
type Submission struct {
	fromPalette, opensNavigator bool
	DismissSource               bool
}

func PlanSubmission(source string, opens, dismiss bool) Submission {
	palette := source == "palette"
	return Submission{fromPalette: palette, opensNavigator: opens, DismissSource: palette && dismiss}
}

// Only an actual submission via the navigator may dismiss that source.
// Keep this privilege on the invocation, not in every public command.
func (v Submission) Result(r cmdkernel.ResultContract) cmdkernel.ResultContract {
	if !v.fromPalette || v.opensNavigator {
		return r
	}
	return r.WithRelatedEffect(cmdkernel.Related{Source: "navigator", Effect: "panel.closed"})
}
func (v Submission) CloseAfterApply(success bool, pending int) bool {
	return success && v.fromPalette && !v.opensNavigator && (!v.DismissSource || pending == 0)
}
