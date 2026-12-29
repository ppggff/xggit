package app

// Cross-feature coordination. Describe recent repository and page visits using their saved
// reading targets.

import (
	"xggit/internal/feature/activity"
	"xggit/internal/feature/navigator"
)

// activityRecent keeps the candidate that was checked for a place.
type activityRecent struct {
	activity.Recent
	candidate navCandidate
}

func (a *App) activityRecents() []activityRecent {
	out := []activityRecent{}
	s := a.current()
	if s == nil || s.repo == nil || s.unavailable.Present() {
		return out
	}
	index := recentPageIndex(s, a.prefs.NavigatorRecent)
	common := s.repo.Identity()
	for visit := range a.prefs.NavigatorRecent.Places(common, s.repo.Path, a.prefs.Recent[common]) {
		v := navigator.PlaceCandidate[*session, *page](visit, s, a.tr)
		if visit.Kind == "page" {
			v.Page, v.Disabled = a.recentPageStatus(s, visit, index)
		} else {
			v.Disabled = a.recentOwner(s).Reason(visit)
		}
		if err := a.validateNav(v); err != nil {
			v.Disabled = err.Error()
		}
		id, args := navigatorCommand(v)
		if id == "" {
			continue
		}
		entry := activity.Recent{ID: navigator.ID("activity-recent", visit.Kind, navigator.RecordID(visit)), Kind: visit.Kind, Title: v.Title, Detail: v.Detail, Command: id, Arguments: args, Disabled: a.tr(v.Disabled)}
		entry.PageKind = string(visit.PageKind)
		entry.Icon = navigator.RecentIcon(visit.Kind, visit.PageKind)
		entry.Summary = visit.Summary(a.tr, a.short)
		out = append(out, activityRecent{entry, v})
		if len(out) == activity.RecentLimit {
			break
		}
	}
	return out
}
