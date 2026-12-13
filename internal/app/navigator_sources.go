package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"xggit/internal/gitread"
)

type navigatorCommitScope uint8

const (
	navigatorSavedOnly navigatorCommitScope = iota
	navigatorSearchable
	navigatorExpanded
)

func (a *App) refreshNavigatorSource(n *navigatorState) {
	query := strings.TrimSpace(n.query)
	needsCommits := !strings.HasPrefix(query, ">") && (query != "" || n.category == "提交")
	if !n.dirty && (!needsCommits || n.sourceIncludesCommits) {
		return
	}
	mode := navigatorSavedOnly
	if needsCommits {
		mode = navigatorSearchable
	}
	n.source, n.commits = a.collectNavigatorSources(mode)
	n.sourceIncludesCommits = needsCommits
	n.results = nil
	n.dirty = false
}

func (a *App) collectNavigatorSources(mode navigatorCommitScope) ([]navCandidate, *navigatorCommitSource) {
	var history *navigatorCommitSource
	s := a.current()
	var published []gitread.Commit
	if mode == navigatorSearchable {
		published = publishedNavigatorWindow(s)
	}
	var commits []*gitread.Commit
	if published == nil {
		commits = a.navigatorCommitRows(s, mode != navigatorSavedOnly)
	}
	count := len(published) + len(commits)
	capacity := count
	var saved map[string]bool
	if mode == navigatorSearchable && count > navigatorVisibleLimit {
		saved = a.savedNavigatorCommits(s)
		capacity = min(capacity, len(saved))
	}
	capacity += commandObservationCount() + len(a.commands.definitions.entries) + a.sessions.Len()
	for _, owner := range a.sessions.All() {
		capacity += owner.pages.Len()
	}
	if s != nil {
		capacity += len(s.refs) + len(s.worktrees)
	}
	out := make([]navCandidate, 0, capacity)
	indices := make(map[string]int, capacity)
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
		if i, ok := indices[v.ID]; ok {
			old := &out[i]
			old.Star = old.Star || v.Star
			old.Recent = old.Recent || v.Recent
			old.Default = old.Default || v.Default
			old.Rank = max(old.Rank, v.Rank)
			// A recent target merged into a live page still represents the
			// captured target; do not follow later query/endpoint changes.
			if old.Page != nil && old.Page == v.Page && v.Target != "" {
				old.Target, old.Path = v.Target, v.Path
				old.SourceID = v.SourceID
			}
			return
		}
		indices[v.ID] = len(out)
		out = append(out, v)
	}
	open := map[string]bool{}
	for _, s := range a.sessions.All() {
		open[s.repo.Location()] = true
		for _, w := range s.worktrees {
			open[s.repo.At(w.Path)] = true
		}
		add(navCandidate{Kind: "repo", Title: repoName(s), Detail: s.repo.Path + a.tr(" · 已打开"), Target: s.repo.Location(), Owner: s, Default: true, Current: s == a.current(), Rank: 100})
		for _, p := range s.pages.All() {
			detail := repoName(s) + " · " + p.repo.Path + " · " + a.tr(navPageType(p.kind))
			if p.currentPath != "" {
				detail += " · " + p.currentPath
			}
			if p.sourceRev != "" {
				detail += " @ " + a.short(p.sourceRev)
			} else if p.commit.OID != "" {
				detail += " @ " + a.short(p.commit.OID)
			}
			add(navCandidate{Kind: "page", Title: a.pageTitle(p), Detail: detail, Owner: s, Page: p, Default: true, Current: s == a.current() && p == s.current(), Rank: 150})
		}
	}
	if a.catalog.store != nil {
		catalog := a.catalog.store.Snapshot()
		for i, e := range a.catalogHomeEntries() {
			s := e.Sources[e.DefaultSourceID]
			location := catalogSourceLocation(catalog, s)
			isOpen := false
			for _, session := range a.sessions.All() {
				if a.catalogSessionMatches(session, e.ID) {
					isOpen = true
					break
				}
			}
			if !isOpen {
				add(navCandidate{Kind: "repo", Title: catalogName(e), Detail: location + " · " + e.Group, Target: location, Star: e.Favorite, Recent: e.LastOpened > 0, Rank: 90 - i})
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
			if s.current().hidden[r.Name] {
				state = a.tr(" · 已隐藏")
			} else if len(s.current().included) > 0 && !s.current().included[r.Name] {
				state = a.tr(" · 范围外")
			}
			add(navCandidate{Kind: r.Kind, Title: refLabel(r.Name), Detail: context + " · " + r.Name + " @ " + a.short(r.OID) + state, Target: r.Name, Owner: s})
		}
		if saved != nil {
			history = &navigatorCommitSource{
				owner: s, common: s.repo.Identity(), worktree: s.repo.Path, sourceID: sourceIDs[s],
				prefix: context + " · ", short: hashLength(a.prefs.HashLength),
				rows: make([]navigatorCommit, 0, count),
			}
		}
		for i := range count {
			var co *gitread.Commit
			if published != nil {
				co = &published[i]
			} else {
				co = commits[i]
			}
			if saved != nil && !saved[co.OID] && isNavigatorHash(co.OID) {
				history.append(co)
				continue
			}
			add(navCandidate{Kind: "commit", Title: a.short(co.OID) + " " + co.Subject(), Detail: context + " · " + co.OID + " · " + co.Author, Target: co.OID, Owner: s})
		}
		bookmarks := func(xs []Bookmark, star bool) {
			for i, b := range xs {
				v := navCandidate{Kind: b.Kind, Title: b.Label, Detail: context + " · " + b.Target + " · " + b.Path, Target: b.Target, Path: b.Path, Owner: s, Star: star, Recent: !star, Rank: 400 - i}
				if star {
					v.Rank = 250 - i
				}
				if b.Kind == "commit" && !strings.HasPrefix(v.Title, a.short(b.Target)) {
					v.Title = a.short(b.Target) + " " + v.Title
				}
				if b.Kind == "file" || b.Kind == "blame" {
					for _, p := range s.pages.All() {
						if p.kind == b.Kind && p.repo.Identity() == s.repo.Identity() && p.repo.Path == s.repo.Path && navPageLocator(p) == b.Target && navPagePath(p) == b.Path {
							v.Kind = "page"
							v.Page = p
							v.Title = a.pageTitle(p)
							break
						}
					}
					if v.Page == nil {
						for _, visit := range a.prefs.NavigatorRecent {
							if visit.Kind == "page" && visit.PageKind == b.Kind && visit.Common == s.repo.Identity() && visit.Worktree == s.repo.Path && visit.Target == b.Target && visit.Path == b.Path {
								v.Kind, v.RecentID = "page", recentPageID(visit)
								v.Title = a.tr(navPageType(visit.PageKind)) + " · " + filepath.Base(visit.Path)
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
					v.Title = refLabel(b.Target)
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
		for i, visit := range a.prefs.NavigatorRecent {
			if visit.Common != s.repo.Identity() || (visit.Kind != "worktree" && visit.Worktree != s.repo.Path) {
				continue
			}
			v := navCandidate{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Detail: context + " · " + visit.Target + " · " + visit.Path, Owner: s, Recent: true, Rank: 500 - i}
			if visit.Kind == "page" {
				v.RecentID = recentPageID(visit)
				v.ID = navID("recent-page", v.RecentID)
				v.Detail = context + " · " + a.tr(navPageType(visit.PageKind)) + " · " + recentTargetDetail(visit)
				if visit.PageKind == "file" || visit.PageKind == "blame" {
					v.Title = a.tr(navPageType(visit.PageKind)) + " · " + filepath.Base(visit.Path)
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

	legacy := map[string]string{"repo.open": "open", "settings.open": "settings", "app.restart": "restart", "app.updates": "updates", "diagnostics.open": "diagnostics", "operations.open": "operations", "history.undo": "undo", "history.redo": "redo", "workspace.open": "working", "history.main": "history", "page.refresh": "refresh", "navigation.back": "back", "navigation.forward": "forward"}
	choices := a.commandObservationSpecs()
	for i := range choices.count() {
		id, title, disabled := choices.choice(i)
		if strings.HasPrefix(id, "navigation.files.") && id != "navigation.files.open" && !a.versionFiles.Open {
			continue
		}
		if strings.HasPrefix(id, "diagnostics.") && id != "diagnostics.open" && !a.diagnostic.open && !a.diagnostic.detailOpen {
			continue
		}
		if id == "ui.commands" || id == "ui.result" {
			continue
		}
		var d commandDefinition
		if i < len(choices.builtins) {
			d = commandObservationDefinition(i)
		} else {
			d, _ = findCommand(id)
		}
		owner := s
		if !d.repository {
			owner = nil
		}
		command := id
		if old := legacy[id]; old != "" {
			command = old
		}
		detail := id
		if owner != nil {
			detail += " · " + repoName(owner)
		}
		add(navCandidate{Kind: "command", Title: title, Keywords: id + " " + d.Title + " " + localize("en", d.Title), Detail: detail, Command: command, Owner: owner, Default: true, Rank: 10, Disabled: disabled})
	}

	if history != nil && len(history.rows) == 0 {
		history = nil
	}
	return out, history
}

func (a *App) savedNavigatorCommits(s *session) map[string]bool {
	wanted := map[string]bool{}
	for _, bookmarks := range [][]Bookmark{a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()]} {
		for _, bookmark := range bookmarks {
			if bookmark.Kind == "commit" {
				wanted[bookmark.Target] = true
			}
		}
	}
	for _, visit := range a.prefs.NavigatorRecent {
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
func publishedNavigatorWindow(s *session) []gitread.Commit {
	if s == nil {
		return nil
	}
	var longest *page
	for _, p := range s.pages.All() {
		if len(p.commits) == 0 {
			continue
		}
		if longest != nil && &longest.commits[0] != &p.commits[0] {
			return nil
		}
		if longest == nil || len(p.commits) > len(longest.commits) {
			longest = p
		}
	}
	if longest == nil || len(longest.commits) <= navigatorVisibleLimit {
		return nil
	}
	positions := longest.graph.PublishedCommitIndex(longest.commits)
	if !positions.MatchesOrder(longest.commits) {
		return nil
	}
	return longest.commits
}

// Borrow rows for the duration of candidate construction only. Find the
// first occurrence before formatting strings or sizing the full result.
func (a *App) navigatorCommitRows(s *session, includeAll bool) []*gitread.Commit {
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
	prefix := map[*gitread.Commit]int{}
	var windows [][]gitread.Commit
	capacity := len(wanted)
	for _, p := range s.pages.All() {
		if len(p.commits) == 0 {
			continue
		}
		first := &p.commits[0]
		start := prefix[first]
		if start >= len(p.commits) {
			continue
		}
		prefix[first] = len(p.commits)
		windows = append(windows, p.commits[start:])
		if includeAll {
			capacity = max(capacity, len(p.commits))
		}
	}
	var seen map[string]bool
	if includeAll && (len(windows) > 1 || capacity > navigatorVisibleLimit) {
		seen = make(map[string]bool, capacity)
	}
	out := make([]*gitread.Commit, 0, capacity)
	for _, window := range windows {
		for i := range window {
			co := &window[i]
			if !includeAll {
				if !wanted[co.OID] {
					continue
				}
				delete(wanted, co.OID)
			} else if seen != nil {
				if seen[co.OID] {
					continue
				}
				seen[co.OID] = true
			}
			out = append(out, co)
			if !includeAll && len(wanted) == 0 {
				return out
			}
		}
	}
	return out
}

func navPageType(kind string) string {
	switch kind {
	case "history":
		return "历史"
	case "revision":
		return "引用历史"
	case "file":
		return "文件历史"
	case "blame":
		return "Blame"
	case "working":
		return "未提交"
	case "compare":
		return "比较"
	case "search":
		return "代码搜索"
	default:
		return "页面"
	}
}

// Typed hashes allow uppercase and abbreviations. Only user input
// trims surrounding space. Stored targets must match byte for byte.
var navigatorHexDigit = [256]bool{
	'0': true, '1': true, '2': true, '3': true, '4': true, '5': true, '6': true, '7': true, '8': true, '9': true,
	'A': true, 'B': true, 'C': true, 'D': true, 'E': true, 'F': true,
	'a': true, 'b': true, 'c': true, 'd': true, 'e': true, 'f': true,
}

func isNavigatorHash(q string) bool {
	if len(q) < 7 || len(q) > 64 {
		return false
	}
	for i := range len(q) {
		if !navigatorHexDigit[q[i]] {
			return false
		}
	}
	return true
}

func navigatorHash(query string) string {
	q := strings.TrimSpace(query)
	if isNavigatorHash(q) {
		return q
	}
	return ""
}

// Return only new rows. The source is read-only and may be omitted if
// the query has already ruled out every candidate.
func navDynamicCandidates(source []navCandidate, query string, s *session, locale ...string) []navCandidate {
	t := localeText(locale)
	if s == nil {
		return nil
	}
	q := strings.TrimSpace(query)
	if q == "" || strings.HasPrefix(q, ">") {
		return nil
	}
	if navigatorHash(q) != "" {
		for i := range source {
			if source[i].Kind == "commit" && source[i].Target == q {
				return nil
			}
		}
		v := navCandidate{Kind: "commit", Title: t("定位提交 ") + q, Detail: s.repo.Path + t(" · 按 Enter 后解析提交 ID"), Target: q, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path}
		v.ID = candidateID(v)
		return []navCandidate{v}
	}
	scorer := newNavigatorScorer(q)
	for i := range source {
		if _, ok := scorer.score(&source[i]); ok {
			return nil
		}
	}
	fallback := make([]navCandidate, 0, 2)
	for _, cmd := range []struct{ id, label string }{{"search-history", "在当前历史中搜索"}, {"search-code", "在当前版本代码中搜索"}} {
		v := navCandidate{Kind: "command", Title: fmt.Sprintf("%s %s", t(cmd.label), q), Detail: s.repo.Path, Target: q, Command: cmd.id, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path}
		v.ID = candidateID(v)
		fallback = append(fallback, v)
	}
	return fallback
}
