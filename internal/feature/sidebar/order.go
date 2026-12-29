package sidebar

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

type sidebarRefRule struct{ recent, starredFirst bool }

// RefOrder exposes identity and row access by value. The page and its
// repository may share a sort without sharing a writable cache pointer.
type RefOrder struct{ *referenceOrder }

func (o RefOrder) Present() bool { return o.referenceOrder != nil }

type referenceOrder struct {
	source, sorted refname.Refs
	rules          map[string]sidebarRefRule
	// These are the only favorites whose membership can affect this order.
	rankable       map[bookmark.Key]bool
	starred        map[bookmark.Key]bool
	favoriteInputs []bookmark.Bookmark
}

func referenceSortRule(state State, group string) sidebarRefRule {
	order := state.Group(group)
	return sidebarRefRule{order.Order == "最近提交" || order.Order == "最近更新", order.StarredFirst}
}

func (o RefOrder) matchingFavorites(favorites []bookmark.Bookmark) map[bookmark.Key]bool {
	stars := map[bookmark.Key]bool{}
	for _, b := range favorites {
		key := b.Key()
		if o.rankable[key] {
			stars[key] = true
		}
	}
	return stars
}

func (o RefOrder) matches(state State, refs []gitread.Ref, favorites []bookmark.Bookmark) bool {
	if !o.source.Matches(refs) {
		return false
	}
	for group, rule := range o.rules {
		if referenceSortRule(state, group) != rule {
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
	return maps.Equal(o.starred, o.matchingFavorites(favorites))
}

// ReferenceOrder uses the latest detached repository index. Pages can
// reuse the backing arrays without sharing their favorite validation state.
func ReferenceOrder(state State, live []gitread.Ref, index *refname.Index, favorites []bookmark.Bookmark, cached, shared RefOrder) (RefOrder, bool) {
	if cached.Present() && cached.matches(state, live, favorites) {
		return cached, false
	}
	if shared.Present() && shared != cached {
		order := *shared.referenceOrder
		if shared.matches(state, live, favorites) {
			return RefOrder{&order}, false
		}
	}
	o := RefOrder{&referenceOrder{source: index.Refs(), rules: map[string]sidebarRefRule{}}}
	for i := range o.source.Len() {
		r := o.source.At(i)
		group := refname.Group(r)
		rule, ok := o.rules[group]
		if !ok {
			rule = referenceSortRule(state, group)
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
	o.sorted = o.source.Sorted(func(x, y gitread.Ref) int {
		gx, gy := refname.Group(x), refname.Group(y)
		if gx != gy {
			return strings.Compare(gx, gy)
		}
		rule := o.rules[gx]
		if rule.starredFirst {
			a, b := o.starred[bookmark.Key{Kind: x.Kind, Target: x.Name}], o.starred[bookmark.Key{Kind: y.Kind, Target: y.Name}]
			if a != b {
				if a {
					return -1
				}
				return 1
			}
		}
		if rule.recent && x.Time != y.Time {
			return cmp.Compare(y.Time, x.Time)
		}
		return strings.Compare(x.Name, y.Name)
	})
	return o, true
}
func (o RefOrder) At(i int) gitread.Ref             { return o.sorted.At(i) }
func (o RefOrder) SharesSorted(other RefOrder) bool { return o.sorted.Shares(other.sorted) }
func (o RefOrder) SharesSource(other RefOrder) bool { return o.source.Shares(other.source) }
func (o RefOrder) Lends(refs []gitread.Ref) bool    { return o.source.Lends(refs) }

func (in Source) Bookmarks(group string) []bookmark.Bookmark {
	raw := in.Stars
	if group == "最近" {
		raw = in.Recent
	}
	out := slices.Clone(raw)
	o := in.State.Group(group)
	visits := map[bookmark.Key]int{}
	for i, b := range in.Recent {
		visits[b.Key()] = i + 1
	}
	stars := map[bookmark.Key]bool{}
	for _, b := range in.Stars {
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
func (in Source) SortedWorktrees() []gitread.Worktree {
	out := slices.Clone(in.Worktrees)
	order := in.State.Group("WORKTREES").Order
	if order == "默认顺序" {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if order == "当前工作区优先" && (x.Path == in.Path) != (y.Path == in.Path) {
			return x.Path == in.Path
		}
		if order != "路径" && filepath.Base(x.Path) != filepath.Base(y.Path) {
			return filepath.Base(x.Path) < filepath.Base(y.Path)
		}
		return x.Path < y.Path
	})
	return out
}
func (in Source) SortedModules() []gitread.File {
	out := slices.Clone(in.Modules)
	order := in.State.Group("SUBMODULES · 工作区 HEAD").Order
	sort.SliceStable(out, func(i, j int) bool {
		if order == "名称" && filepath.Base(out[i].Path) != filepath.Base(out[j].Path) {
			return filepath.Base(out[i].Path) < filepath.Base(out[j].Path)
		}
		return out[i].Path < out[j].Path
	})
	return out
}
func (in Source) VisibleStars(xs []bookmark.Bookmark) []int {
	var out []int
	for i, b := range xs {
		if in.Allows(b.Kind, b.Target) && (in.State.Filter() == "" || strings.Contains(strings.ToLower("★ "+b.Label), strings.ToLower(in.State.Filter()))) {
			out = append(out, i)
		}
	}
	return out
}

func (in Source) Allows(kind, target string) bool {
	switch in.State.Scope() {
	case "仅引用":
		return refname.IsReference(kind) && !in.Hidden[target] && in.Membership.Allows(target)
	case "选定引用":
		return refname.IsReference(kind) && in.Dynamic && !in.Hidden[target] && (in.ReferenceMode == "all" || in.Included[target])
	case "隐藏的":
		return refname.IsReference(kind) && in.Hidden[target]
	default:
		return true
	}
}

// A row's display label may change without changing its bookmark.
func (r Row) Bookmark() bookmark.Bookmark {
	return bookmark.Bookmark{Kind: r.Kind, Target: r.Target, Path: r.Path}
}
func (r Row) Starred(list []bookmark.Bookmark) bool { return bookmark.Index(list, r.Bookmark()) >= 0 }
func (s State) ArrangedFavorites() State            { s.orders = OrderedFavorites(s.orders); return s }

// OrderForPage publishes a repository sort only when neither the page
// order nor the shared order is valid for the current reference list.
func OrderForPage(state State, live []gitread.Ref, index *refname.Index, favorites []bookmark.Bookmark, cached, shared RefOrder, publish func(RefOrder)) RefOrder {
	order, replace := ReferenceOrder(state, live, index, favorites, cached, shared)
	if replace {
		publish(order)
	}
	return order
}

// OrderedFavorites is the settings image of the same change that is
// installed in the live page only after the paired write succeeds.
func OrderedFavorites(orders map[string]Order) map[string]Order {
	next := maps.Clone(orders)
	if next == nil {
		next = map[string]Order{}
	}
	next[Favorites] = Order{Order: Custom}
	return next
}
