package app

import (
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

func sideBookmark(r sideRow) bookmark.Bookmark {
	return bookmark.Bookmark{Kind: r.Kind, Target: r.Target, Path: r.Path}
}

type sidebarRefRule struct{ recent, starredFirst bool }

type sidebarRefOrder struct {
	source, sorted []gitread.Ref
	rules          map[string]sidebarRefRule
	// These are the only favorites whose membership can affect this order.
	rankable       map[bookmark.Key]bool
	starred        map[bookmark.Key]bool
	favoriteInputs []bookmark.Bookmark
}

func referenceSortRule(s *session, group string) sidebarRefRule {
	order := s.current().sidebar.Group(group)
	return sidebarRefRule{order.Order == "最近提交" || order.Order == "最近更新", order.StarredFirst}
}

func (o *sidebarRefOrder) matchingFavorites(favorites []bookmark.Bookmark) map[bookmark.Key]bool {
	stars := map[bookmark.Key]bool{}
	for _, b := range favorites {
		key := b.Key()
		if o.rankable[key] {
			stars[key] = true
		}
	}
	return stars
}

func (o *sidebarRefOrder) matches(s *session, favorites []bookmark.Bookmark) bool {
	if !slices.Equal(o.source, s.refs) {
		return false
	}
	for group, rule := range o.rules {
		if referenceSortRule(s, group) != rule {
			return false
		}
	}
	if len(o.rankable) == 0 || slices.EqualFunc(o.favoriteInputs, favorites, func(a, b bookmark.Bookmark) bool {
		return a.Key() == b.Key()
	}) {
		return true
	}
	// An edit to unrelated bookmarks or their panel order does not change
	// the membership set used by the reference comparator.
	if !maps.Equal(o.starred, o.matchingFavorites(favorites)) {
		return false
	}
	o.favoriteInputs = slices.Clone(favorites)
	return true
}

// sortedRefs supplies immutable derived data only to the Core row builder.
// Keep it on the original session so detached row projections can share it.
func (a *App) sortedRefs(s *session) []gitread.Ref {
	favorites := a.prefs.Stars[s.repo.Identity()]
	if cached := s.current().sidebarRefOrder; cached != nil && cached.matches(s, favorites) {
		return cached.sorted
	}
	refs := s.referenceLookup()
	if shared := refs.sidebarRefOrder; shared != nil && shared != s.current().sidebarRefOrder {
		// Each page can update its favorite snapshot independently. The
		// sorted values and membership maps are immutable.
		order := *shared
		if order.matches(s, favorites) {
			s.current().sidebarRefOrder = &order
			return order.sorted
		}
	}
	o := &sidebarRefOrder{
		source: refs.Refs(), sorted: refs.Refs(),
		rules: map[string]sidebarRefRule{},
	}
	for _, r := range o.source {
		group := refname.Group(r)
		rule, ok := o.rules[group]
		if !ok {
			rule = referenceSortRule(s, group)
			o.rules[group] = rule
		}
		if rule.starredFirst {
			if o.rankable == nil {
				o.rankable = map[bookmark.Key]bool{}
			}
			o.rankable[bookmark.Key{Kind: r.Kind, Target: r.Name}] = true
		}
	}
	if len(o.rankable) > 0 {
		o.starred = o.matchingFavorites(favorites)
		o.favoriteInputs = slices.Clone(favorites)
	}
	less := func(i, j int) bool {
		x, y := o.sorted[i], o.sorted[j]
		gx, gy := refname.Group(x), refname.Group(y)
		if gx != gy {
			return gx < gy
		}
		rule := o.rules[gx]
		if rule.starredFirst {
			a, b := o.starred[bookmark.Key{Kind: x.Kind, Target: x.Name}], o.starred[bookmark.Key{Kind: y.Kind, Target: y.Name}]
			if a != b {
				return a
			}
		}
		if rule.recent && x.Time != y.Time {
			return x.Time > y.Time
		}
		return x.Name < y.Name
	}
	if !sort.SliceIsSorted(o.sorted, less) {
		o.sorted = slices.Clone(o.source)
		sort.SliceStable(o.sorted, less)
	}
	refs.sidebarRefOrder = o
	s.current().sidebarRefOrder = o
	return o.sorted
}
func (a *App) sortedBookmarks(s *session, group string) []bookmark.Bookmark {
	raw := a.prefs.Stars[s.repo.Identity()]
	if group == "最近" {
		raw = a.prefs.Recent[s.repo.Identity()]
	}
	out := slices.Clone(raw)
	o := s.current().sidebar.Group(group)
	visits := map[bookmark.Key]int{}
	for i, b := range a.prefs.Recent[s.repo.Identity()] {
		visits[b.Key()] = i + 1
	}
	stars := map[bookmark.Key]bool{}
	for _, b := range a.prefs.Stars[s.repo.Identity()] {
		stars[b.Key()] = true
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if o.StarredFirst {
			a, b := stars[x.Key()], stars[y.Key()]
			if a != b {
				return a
			}
		}
		switch o.Order {
		case "名称":
			if x.Label != y.Label {
				return x.Label < y.Label
			}
		case "类型":
			if x.Kind != y.Kind {
				return x.Kind < y.Kind
			}
			if x.Label != y.Label {
				return x.Label < y.Label
			}
		case "最近访问":
			if group == "最近" {
				return false
			}
			a, b := visits[x.Key()], visits[y.Key()]
			if a != b {
				if a == 0 {
					return false
				}
				if b == 0 {
					return true
				}
				return a < b
			}
			return false // Unvisited favorites retain their custom relative order.
		default:
			return false
		}
		// Identical labels keep a deterministic identity order.
		if x.Target != y.Target {
			return x.Target < y.Target
		}
		return x.Path < y.Path
	})
	return out
}
func sortedWorktrees(s *session) []gitread.Worktree {
	out := slices.Clone(s.worktrees)
	order := s.current().sidebar.Group("WORKTREES").Order
	if order == "默认顺序" {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if order == "当前工作区优先" && (x.Path == s.repo.Path) != (y.Path == s.repo.Path) {
			return x.Path == s.repo.Path
		}
		if order != "路径" && filepath.Base(x.Path) != filepath.Base(y.Path) {
			return filepath.Base(x.Path) < filepath.Base(y.Path)
		}
		return x.Path < y.Path
	})
	return out
}
func sortedModules(s *session) []gitread.File {
	out := slices.Clone(s.modules)
	order := s.current().sidebar.Group("SUBMODULES · 工作区 HEAD").Order
	sort.SliceStable(out, func(i, j int) bool {
		if order == "名称" && filepath.Base(out[i].Path) != filepath.Base(out[j].Path) {
			return filepath.Base(out[i].Path) < filepath.Base(out[j].Path)
		}
		return out[i].Path < out[j].Path
	})
	return out
}
func visibleStarIndices(s *session, xs []bookmark.Bookmark) []int {
	var out []int
	for i, b := range xs {
		if sidebarAllows(s, b.Kind, b.Target) && (s.current().sidebar.Filter() == "" || strings.Contains(strings.ToLower("★ "+b.Label), strings.ToLower(s.current().sidebar.Filter()))) {
			out = append(out, i)
		}
	}
	return out
}

func sidebarAllows(s *session, kind, target string) bool {
	switch s.current().sidebar.Scope() {
	case "仅引用":
		return refname.IsReference(kind) && !s.current().timeline.Excludes(target) && (s.current().scopeRefs == nil || s.current().scopeRefs[target])
	case "选定引用":
		return refname.IsReference(kind) && s.current().dynamicReferences() && !s.current().timeline.Excludes(target) && (s.current().timeline.ReferenceMode() == "all" || s.current().timeline.Includes(target))
	case "隐藏的":
		return refname.IsReference(kind) && s.current().timeline.Excludes(target)
	default:
		return true
	}
}
