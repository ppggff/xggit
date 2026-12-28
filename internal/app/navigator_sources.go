package app

// Cross-feature coordination. Build one detached source from the open pages, catalog, history
// windows, bookmarks, settings, recents and command registry.

import (
	"path/filepath"
	"strings"
	"xggit/internal/feature/navigator"

	"xggit/internal/bookmark"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/refname"
	"xggit/internal/sourceaccess"
)

type navigatorCommitScope uint8

const (
	navigatorSavedOnly navigatorCommitScope = iota
	navigatorSearchable
	navigatorExpanded
)

func (a *App) navigationSource(commits bool) navigatorSource {
	mode := navigatorSavedOnly
	if commits {
		mode = navigatorSearchable
	}
	return a.collectNavigatorSources(mode)
}

func (a *App) collectNavigatorSources(mode navigatorCommitScope) navigatorSource {
	s := a.current()
	var published history.Series
	if mode == navigatorSearchable {
		published = publishedNavigatorWindow(s)
	}
	var commits []history.Item
	if !published.Loaded() {
		commits = a.navigatorCommitRows(s, mode != navigatorSavedOnly)
	}
	count := published.Len() + len(commits)
	capacity := count
	var saved map[string]bool
	if mode == navigatorSearchable && count > navigatorVisibleLimit {
		saved = a.savedNavigatorCommits(s)
		capacity = min(capacity, len(saved))
	}
	capacity += commandObservationCount() + a.commandBook.EntryCount() + a.sessions.Len()
	for _, owner := range a.sessions.All() {
		capacity += owner.pages.Len()
	}
	if s != nil {
		capacity += len(s.refs) + len(s.worktrees)
	}
	builder := navigator.NewBuilder[*session, *page](capacity)
	sourceIDs := map[*session]string{}
	add := func(v navCandidate) {
		if v.Owner != nil {
			v.Common = v.Owner.repo.Identity()
			v.Worktree = v.Owner.repo.Path
			sourceID, known := sourceIDs[v.Owner]
			if !known {
				ref, _ := a.catalogLookup(v.Owner.repo.Location())
				sourceID = ref.SourceID
				sourceIDs[v.Owner] = sourceID
			}
			v.SourceID = sourceID
		}
		if v.ID == "" {
			v.ID = candidateID(v)
		}
		builder.Add(v)
	}
	open := map[string]bool{}
	for _, s := range a.sessions.All() {
		open[s.repo.Location()] = true
		for _, w := range s.worktrees {
			open[s.repo.At(w.Path)] = true
		}
		add(navCandidate{Kind: "repo", Title: repoName(s), Detail: s.repo.Path + a.tr(" · 已打开"), Target: s.repo.Location(), Owner: s, Default: true, Current: s == a.current(), Rank: 100})
		for _, p := range s.pages.All() {
			detail := repoName(s) + " · " + p.repo.Path + " · " + a.tr(p.Kind().Traits().Name)
			if p.CurrentPath() != "" {
				detail += " · " + p.CurrentPath()
			}
			if p.SourceRevision() != "" {
				detail += " @ " + a.short(p.SourceRevision())
			} else if p.CommitID() != "" {
				detail += " @ " + a.short(p.CommitID())
			}
			add(navCandidate{Kind: "page", Title: a.pageTitle(p), Detail: detail, Owner: s, Page: p, Default: true, Current: s == a.current() && p == s.current(), Rank: 150})
		}
	}
	if a.catalog.Store() != nil {
		catalog := a.catalog.Store().Snapshot()
		for i, e := range a.catalog.Home() {
			s := e.Sources[e.DefaultSourceID]
			location := sourceaccess.Location(catalog, s)
			isOpen := false
			for _, session := range a.sessions.All() {
				if a.catalogSessionMatches(session, e.ID) {
					isOpen = true
					break
				}
			}
			if !isOpen {
				add(navCandidate{Kind: "repo", Title: e.Label(), Detail: location + " · " + e.Group, Target: location, Star: e.Favorite, Recent: e.LastOpened > 0, Rank: 90 - i})
			}
		}
	} else {
		for i, path := range a.prefs.RecentRepos {
			canonical := path
			if !strings.HasPrefix(path, "ssh:") {
				canonical = filepath.Clean(path)
				if resolved, err := filepath.EvalSymlinks(path); err == nil {
					canonical = resolved
				}
			}
			if !open[canonical] {
				add(navCandidate{Kind: "repo", Title: filepath.Base(path), Detail: path + a.tr(" · 最近仓库"), Target: path, Recent: true, Rank: 90 - i})
			}
		}
	}
	if s != nil {
		context := repoName(s) + " · " + s.repo.Path
		for _, w := range s.worktrees {
			add(navCandidate{Kind: "worktree", Title: filepath.Base(w.Path), Detail: context + " · " + w.Path + " · " + w.Branch + " @ " + a.short(w.Head), Target: w.Path, Owner: s, Current: w.Path == s.repo.Path})
		}
		for _, r := range s.refs {
			state := ""
			if s.current().timeline.Excludes(r.Name) {
				state = a.tr(" · 已隐藏")
			} else if s.current().timeline.IncludedCount() > 0 && !s.current().timeline.Includes(r.Name) {
				state = a.tr(" · 范围外")
			}
			add(navCandidate{Kind: r.Kind, Title: refname.Label(r.Name), Detail: context + " · " + r.Name + " @ " + a.short(r.OID) + state, Target: r.Name, Owner: s})
		}
		if saved != nil {
			builder.BeginCommits(s, s.repo.Identity(), s.repo.Path, sourceIDs[s], context+" · ", preferences.HashLength(a.prefs.HashLength), count)
		}
		for i := range count {
			var co gitread.Commit
			if published.Loaded() {
				co = published.Item(i).Metadata()
			} else {
				co = commits[i].Metadata()
			}
			if saved != nil && !saved[co.OID] && navigator.IsHash(co.OID) {
				builder.AddCommit(&co)
				continue
			}
			add(navCandidate{Kind: "commit", Title: a.short(co.OID) + " " + co.Subject(), Detail: context + " · " + co.OID + " · " + co.Author, Target: co.OID, Owner: s})
		}
		bookmarks := func(xs []bookmark.Bookmark, star bool) {
			for i, b := range xs {
				v := navCandidate{Kind: b.Kind, Title: b.Label, Detail: context + " · " + b.Target + " · " + b.Path, Target: b.Target, Path: b.Path, Owner: s, Star: star, Recent: !star, Rank: 400 - i}
				if star {
					v.Rank = 250 - i
				}
				if b.Kind == "commit" && !strings.HasPrefix(v.Title, a.short(b.Target)) {
					v.Title = a.short(b.Target) + " " + v.Title
				}
				if b.Kind == "file" || b.Kind == "blame" {
					target := navVisit{PageKind: pagekind.Kind(b.Kind), Common: s.repo.Identity(), Worktree: s.repo.Path, Target: b.Target, Path: b.Path}
					if p := recentPageMatch(s, target); p != nil {
						v.Kind, v.Page, v.Title = "page", p, a.pageTitle(p)
					}
					if v.Page == nil {
						for _, visit := range a.prefs.NavigatorRecent.All() {
							if visit.Kind == "page" && visit.PageKind == target.PageKind && visit.Common == s.repo.Identity() && visit.Worktree == s.repo.Path && visit.Target == b.Target && visit.Path == b.Path {
								v.Kind, v.RecentID = "page", navigator.RecordID(visit)
								v.Title = a.tr(visit.PageKind.Traits().Name) + " · " + filepath.Base(visit.Path)
								v.ID = navID("recent-page", v.RecentID)
								if _, err := a.recentPageVisit(s, v.RecentID); err != nil {
									v.Disabled = a.tr(err.Error())
								}
								break
							}
						}
					}
				}
				if b.Kind == "branch" || b.Kind == "remote" || b.Kind == "tag" {
					v.Title = refname.Label(b.Target)
					exists := false
					for _, r := range s.refs {
						if r.Name == b.Target {
							v.Kind = r.Kind
							exists = true
							break
						}
					}
					if !exists {
						v.Disabled = a.tr("引用已不存在；可在侧栏管理收藏")
					}
				}
				if v.Title == "" {
					v.Title = v.Target
				}
				add(v)
			}
		}
		bookmarks(a.prefs.Stars[s.repo.Identity()], true)
		bookmarks(a.prefs.Recent[s.repo.Identity()], false)
		pageIndex := recentPageIndex(s, a.prefs.NavigatorRecent)
		for i, visit := range a.prefs.NavigatorRecent.All() {
			if visit.Common != s.repo.Identity() || (visit.Kind != "worktree" && visit.Worktree != s.repo.Path) {
				continue
			}
			v := navCandidate{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Detail: context + " · " + visit.Target + " · " + visit.Path, Owner: s, Recent: true, Rank: 500 - i}
			if visit.Kind == "page" {
				v.RecentID = navigator.RecordID(visit)
				v.ID = navID("recent-page", v.RecentID)
				v.Detail = context + " · " + a.tr(visit.PageKind.Traits().Name) + " · " + navigator.Detail(visit)
				if visit.PageKind.Traits().ByPath {
					v.Title = a.tr(visit.PageKind.Traits().Name) + " · " + filepath.Base(visit.Path)
				}
				p, reason := a.recentPageStatus(s, visit, pageIndex)
				v.Disabled = a.tr(reason)
				if p != nil {
					v.Page = p
					v.RecentID, v.ID = "", ""
				}
			}
			add(v)
		}
	}

	choices := a.commandObservationSpecs()
	for i := range choices.Count() {
		id, title, disabled := choices.Choice(i)
		if strings.HasPrefix(id, "navigation.files.") && id != "navigation.files.open" && !a.versions.State.Open() {
			continue
		}
		if strings.HasPrefix(id, "diagnostics.") && id != "diagnostics.open" && !a.logs.State.Shown() {
			continue
		}
		if id == "ui.commands" || id == "ui.result" {
			continue
		}
		var d commandDefinition
		if i < len(choices.Builtins) {
			d = commandObservationDefinition(i)
		} else {
			d, _ = findCommand(id)
		}
		owner := s
		if !d.repository {
			owner = nil
		}
		command := navigator.CommandName(id)
		detail := id
		if owner != nil {
			detail += " · " + repoName(owner)
		}
		add(navCandidate{Kind: "command", Title: title, Keywords: id + " " + d.Title + " " + localize("en", d.Title), Detail: detail, Command: command, Owner: owner, Default: true, Rank: 10, Disabled: disabled})
	}

	return builder.Publish()
}

func (a *App) savedNavigatorCommits(s *session) map[string]bool {
	wanted := map[string]bool{}
	for _, bookmarks := range [][]bookmark.Bookmark{a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()]} {
		for _, bookmark := range bookmarks {
			if bookmark.Kind == "commit" {
				wanted[bookmark.Target] = true
			}
		}
	}
	for _, visit := range a.prefs.NavigatorRecent.All() {
		if visit.Kind == "commit" && visit.Common == s.repo.Identity() && visit.Worktree == s.repo.Path {
			wanted[visit.Target] = true
		}
	}

	return wanted
}

// If every nonempty tab is a prefix of the same immutable array, the
// longest prefix already has the required order. A published, complete
// position index proves uniqueness without building a second set of IDs.
// The caller only borrows the array while it formats detached candidates.
func publishedNavigatorWindow(s *session) history.Series {
	if s == nil {
		return history.Series{}
	}
	var longest *page
	for _, p := range s.pages.All() {
		if p.timeline.Len() == 0 {
			continue
		}
		if longest != nil && longest.timeline.CommitKey() != p.timeline.CommitKey() {
			return history.Series{}
		}
		if longest == nil || p.timeline.Len() > longest.timeline.Len() {
			longest = p
		}
	}
	if longest == nil || longest.timeline.Len() <= navigatorVisibleLimit {
		return history.Series{}
	}
	if !longest.timeline.Indexed() {
		return history.Series{}
	}
	return longest.timeline.Series()
}

// Borrow rows for the duration of candidate construction only. Find the
// first occurrence before formatting strings or sizing the full result.
func (a *App) navigatorCommitRows(s *session, includeAll bool) []history.Item {
	if s == nil {
		return nil
	}
	var wanted map[string]bool
	if !includeAll {
		wanted = a.savedNavigatorCommits(s)
		if len(wanted) == 0 {
			return nil
		}
	}

	// A second tab can expose a longer prefix of the same backing array.
	// Keep just its new tail, without changing precedence across windows.
	prefix := map[history.CommitKey]int{}
	type span struct {
		series history.Series
		start  int
	}
	var windows []span
	capacity := len(wanted)
	for _, p := range s.pages.All() {
		if p.timeline.Len() == 0 {
			continue
		}
		first := p.timeline.CommitKey()
		start := prefix[first]
		if start >= p.timeline.Len() {
			continue
		}
		prefix[first] = p.timeline.Len()
		windows = append(windows, span{p.timeline.Series(), start})
		if includeAll {
			capacity = max(capacity, p.timeline.Len())
		}
	}
	var seen map[string]bool
	if includeAll && (len(windows) > 1 || capacity > navigatorVisibleLimit) {
		seen = make(map[string]bool, capacity)
	}
	out := make([]history.Item, 0, capacity)
	for _, window := range windows {
		for i := window.start; i < window.series.Len(); i++ {
			co := window.series.Item(i)
			if !includeAll {
				if !wanted[co.ID()] {
					continue
				}
				delete(wanted, co.ID())
			} else if seen != nil {
				if seen[co.ID()] {
					continue
				}
				seen[co.ID()] = true
			}
			out = append(out, co)
			if !includeAll && len(wanted) == 0 {
				return out
			}
		}
	}
	return out
}

// Derive a stable ID from the live owner, never its address.
func candidateID(v navCandidate) string {
	if v.Owner != nil {
		v.Common, v.Worktree = v.Owner.repo.Identity(), v.Owner.repo.Path
	}
	if v.Page != nil {
		return v.Key(v.Page.repo.Path, v.Page.ID())
	}
	return v.Key("", "")
}
