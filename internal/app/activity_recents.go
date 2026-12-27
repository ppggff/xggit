package app

// Cross-feature coordination. Describe recent repository and page visits using their saved
// reading targets.

import (
	"path/filepath"
	"strings"
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/activity"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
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
	visits := a.prefs.NavigatorRecent.Save()
	// Older ordinary commit/ref visits were saved only by the sidebar. Read
	// those as a legacy tail without silently rewriting or replaying anything.
	for _, b := range a.prefs.Recent[s.repo.Identity()] {
		if b.Kind != "commit" && b.Kind != "branch" && b.Kind != "remote" && b.Kind != "tag" {
			continue
		}
		duplicate := false
		for _, v := range visits {
			if v.Common == s.repo.Identity() && v.Worktree == s.repo.Path && v.Kind == b.Kind && v.Target == b.Target {
				duplicate = true
				break
			}
		}
		if !duplicate {
			visits = append(visits, navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: b.Kind, Target: b.Target, Label: b.Label})
		}
	}
	for _, visit := range visits {
		if visit.Common != s.repo.Identity() || visit.Worktree != s.repo.Path {
			continue
		}
		v := navCandidate{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Common: visit.Common, Worktree: visit.Worktree, SourceID: visit.SourceID, Owner: s, Recent: true}
		if reason := a.recentPageOwnerReason(s, visit); reason != "" {
			v.Disabled = reason
		}
		if visit.Kind == "page" {
			v.RecentID = navigator.RecordID(visit)
			v.Page, v.Disabled = a.recentPageStatus(s, visit, index)
			v.Detail = a.tr(visit.PageKind.Traits().Name) + " · " + navigator.Detail(visit)
			if visit.PageKind.Traits().ByPath {
				v.Title = a.tr(visit.PageKind.Traits().Name) + " · " + filepath.Base(visit.Path)
			}
		} else {
			if visit.Kind != "branch" && visit.Kind != "remote" && visit.Kind != "tag" && visit.Kind != "commit" && visit.Kind != "worktree" {
				continue
			}
			v.Detail = a.tr(navigator.KindLabel(visit.Kind)) + " · " + visit.Target
		}
		if v.Title == "" {
			v.Title = visit.Target
		}
		if err := a.validateNav(v); err != nil {
			v.Disabled = err.Error()
		}
		id, args := navigatorCommand(v)
		if id == "" {
			continue
		}
		entry := activity.Recent{ID: navID("activity-recent", visit.Kind, navigator.RecordID(visit)), Kind: visit.Kind, Title: v.Title, Detail: v.Detail, Command: id, Arguments: args, Disabled: a.tr(v.Disabled)}
		entry.PageKind = string(visit.PageKind)
		entry.Icon = activityRecentIcon(visit.Kind, visit.PageKind)
		entry.Summary = a.activityRecentSummary(visit)
		out = append(out, activityRecent{entry, v})
		if len(out) == 8 {
			break
		}
	}
	return out
}
func activityRecentIcon(kind string, pageKind pagekind.Kind) string {
	if kind != "page" {
		return navigator.Icon(kind)
	}
	return pageKind.Traits().Icon
}
func (a *App) activityRecentSummary(v navVisit) string {
	if v.Kind != "page" {
		if v.Kind == "commit" {
			return a.tr("提交") + " · " + a.short(v.Target)
		}
		return a.tr(navigator.KindLabel(v.Kind)) + " · " + v.Target
	}
	parts := a.tr(v.PageKind.Traits().Name)
	if v.PageKind.Traits().ByPath {
		parts = ""
	}
	rev := v.Target
	if v.PageTarget != nil {
		rev = v.PageTarget.Revision
		if c := v.PageTarget.Comparison; c != nil {
			return parts + " · " + a.short(c.Old) + " → " + a.short(c.New)
		}
	}
	if historyread.FixedRevision(rev) {
		parts += " · " + a.short(rev)
	}
	if dir := filepath.Dir(v.Path); v.Path != "" && dir != "." {
		parts += " · " + dir
	}
	return strings.TrimPrefix(parts, " · ")
}
