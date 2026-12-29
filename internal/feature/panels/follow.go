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
	if !v.Navigator || (kind != "theme.imported" && kind != "file.exported") {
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

func navigationPanelCommand(id string) bool {
	switch id {
	case "repo.open", "repo.activate", "worktree.activate", "page.activate", "navigation.recent.open", "history.locate", "file.history", "file.blame", "tag.open", "sidebar.navigate":
		return true
	}
	return false
}

func (f *Follow) DismissActivity(utility bool, id, kind string, live Windows, ready func() bool) bool {
	if !f.admitted.Activity {
		return false
	}
	if !utility {
		if !navigationPanelCommand(id) {
			return false
		}
		switch kind {
		case "page.activated", "repository.activated", "repository.installed", "worktree.activated", "history.location.applied", "page.body.ready", "tag.loaded":
			if !ready() {
				return false
			}
		default:
			return false
		}
	}
	f.admitted.Activity = false
	return live.Activity && live.ActivitySession == f.admitted.ActivitySession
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
	if effect.Kind != "page.body.ready" {
		return false
	}
	body := feature.BodyFact.In(effect.After)
	return body != nil && body.Status == "ready"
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
func (v Submission) CloseAfterApply(success bool, pending int) bool {
	return success && v.fromPalette && !v.opensNavigator && (!v.DismissSource || pending == 0)
}
