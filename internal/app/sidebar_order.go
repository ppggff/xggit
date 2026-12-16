package app

import (
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"xggit/internal/gitread"
)

type sidebarOrder struct {
	Order                      string
	FoldersFirst, StarredFirst bool
}
type bookmarkKey struct{ Kind, Target, Path string }

func bookmarkIdentity(b Bookmark) bookmarkKey { return bookmarkKey{b.Kind, b.Target, b.Path} }
func sideBookmark(r sideRow) Bookmark         { return Bookmark{Kind: r.Kind, Target: r.Target, Path: r.Path} }
func refGroup(r gitread.Ref) string {
	switch r.Kind {
	case "branch":
		return "BRANCHES"
	case "tag":
		return "TAGS"
	case "remote":
		name, _, _ := strings.Cut(strings.TrimPrefix(r.Name, "refs/remotes/"), "/")
		return "REMOTE / " + name
	}
	return ""
}
func refSortGroup(group string) bool {
	return group == "BRANCHES" || group == "TAGS" || strings.HasPrefix(group, "REMOTE / ")
}
func groupOrders(group string) []string {
	switch group {
	case "收藏":
		return []string{"自定义顺序", "名称", "类型", "最近访问"}
	case "最近":
		return []string{"最近访问", "名称", "类型"}
	case "WORKTREES":
		return []string{"默认顺序", "名称", "路径", "当前工作区优先"}
	case "TAGS":
		return []string{"名称", "最近更新"}
	case "SUBMODULES · 工作区 HEAD":
		return []string{"路径", "名称"}
	}
	if refSortGroup(group) {
		return []string{"名称", "最近提交"}
	}
	return nil
}
func groupOrder(s *session, group string) sidebarOrder {
	if v, ok := s.current().groupSort[group]; ok && slices.Contains(groupOrders(group), v.Order) {
		return v
	}
	switch group {
	case "收藏":
		return sidebarOrder{Order: "自定义顺序"}
	case "最近":
		return sidebarOrder{Order: "最近访问"}
	case "WORKTREES":
		return sidebarOrder{Order: "默认顺序"}
	case "SUBMODULES · 工作区 HEAD":
		return sidebarOrder{Order: "路径"}
	}
	order := "名称"
	if sidebarSortRecent(s.current().sideSort) {
		order = "最近提交"
		if group == "TAGS" {
			order = "最近更新"
		}
	}
	return sidebarOrder{Order: order, FoldersFirst: sidebarFoldersFirst(s.current().sideSort)}
}
func (a *App) saveGroupOrder(s *session, group string, value *sidebarOrder) {
	if s.current().groupSort == nil {
		s.current().groupSort = map[string]sidebarOrder{}
	}
	if value == nil {
		delete(s.current().groupSort, group)
	} else {
		s.current().groupSort[group] = *value
	}
	a.captureSessions()
	a.save()
}

type sidebarRefRule struct{ recent, starredFirst bool }

type sidebarRefOrder struct {
	source, sorted []gitread.Ref
	rules          map[string]sidebarRefRule
	// These are the only favorites whose membership can affect this order.
	rankable       map[bookmarkKey]bool
	starred        map[bookmarkKey]bool
	favoriteInputs []Bookmark
}

func referenceSortRule(s *session, group string) sidebarRefRule {
	order := groupOrder(s, group)
	return sidebarRefRule{order.Order == "最近提交" || order.Order == "最近更新", order.StarredFirst}
}

func (o *sidebarRefOrder) matchingFavorites(favorites []Bookmark) map[bookmarkKey]bool {
	stars := map[bookmarkKey]bool{}
	for _, b := range favorites {
		key := bookmarkIdentity(b)
		if o.rankable[key] {
			stars[key] = true
		}
	}
	return stars
}

func (o *sidebarRefOrder) matches(s *session, favorites []Bookmark) bool {
	if !slices.Equal(o.source, s.refs) {
		return false
	}
	for group, rule := range o.rules {
		if referenceSortRule(s, group) != rule {
			return false
		}
	}
	if len(o.rankable) == 0 || slices.EqualFunc(o.favoriteInputs, favorites, func(a, b Bookmark) bool {
		return bookmarkIdentity(a) == bookmarkIdentity(b)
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
		source: refs.refs, sorted: refs.refs,
		rules: map[string]sidebarRefRule{},
	}
	for _, r := range o.source {
		group := refGroup(r)
		rule, ok := o.rules[group]
		if !ok {
			rule = referenceSortRule(s, group)
			o.rules[group] = rule
		}
		if rule.starredFirst {
			if o.rankable == nil {
				o.rankable = map[bookmarkKey]bool{}
			}
			o.rankable[bookmarkKey{r.Kind, r.Name, ""}] = true
		}
	}
	if len(o.rankable) > 0 {
		o.starred = o.matchingFavorites(favorites)
		o.favoriteInputs = slices.Clone(favorites)
	}
	less := func(i, j int) bool {
		x, y := o.sorted[i], o.sorted[j]
		gx, gy := refGroup(x), refGroup(y)
		if gx != gy {
			return gx < gy
		}
		rule := o.rules[gx]
		if rule.starredFirst {
			a, b := o.starred[bookmarkKey{x.Kind, x.Name, ""}], o.starred[bookmarkKey{y.Kind, y.Name, ""}]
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
func (a *App) sortedBookmarks(s *session, group string) []Bookmark {
	raw := a.prefs.Stars[s.repo.Identity()]
	if group == "最近" {
		raw = a.prefs.Recent[s.repo.Identity()]
	}
	out := slices.Clone(raw)
	o := groupOrder(s, group)
	visits := map[bookmarkKey]int{}
	for i, b := range a.prefs.Recent[s.repo.Identity()] {
		visits[bookmarkIdentity(b)] = i + 1
	}
	stars := map[bookmarkKey]bool{}
	for _, b := range a.prefs.Stars[s.repo.Identity()] {
		stars[bookmarkIdentity(b)] = true
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if o.StarredFirst {
			a, b := stars[bookmarkIdentity(x)], stars[bookmarkIdentity(y)]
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
			a, b := visits[bookmarkIdentity(x)], visits[bookmarkIdentity(y)]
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
	order := groupOrder(s, "WORKTREES").Order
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
	order := groupOrder(s, "SUBMODULES · 工作区 HEAD").Order
	sort.SliceStable(out, func(i, j int) bool {
		if order == "名称" && filepath.Base(out[i].Path) != filepath.Base(out[j].Path) {
			return filepath.Base(out[i].Path) < filepath.Base(out[j].Path)
		}
		return out[i].Path < out[j].Path
	})
	return out
}
func starPosition(xs []Bookmark, b Bookmark) int {
	key := bookmarkIdentity(b)
	return slices.IndexFunc(xs, func(v Bookmark) bool { return bookmarkIdentity(v) == key })
}
func visibleStarIndices(s *session, xs []Bookmark) []int {
	var out []int
	for i, b := range xs {
		if sidebarAllows(s, b.Kind, b.Target) && (s.current().sideFilter == "" || strings.Contains(strings.ToLower("★ "+b.Label), strings.ToLower(s.current().sideFilter))) {
			out = append(out, i)
		}
	}
	return out
}
func (a *App) moveStar(s *session, b Bookmark, action string) {
	xs := a.sortedBookmarks(s, "收藏")
	positions := visibleStarIndices(s, xs)
	i := starPosition(xs, b)
	at := slices.Index(positions, i)
	if at < 0 {
		return
	}
	to := at
	switch action {
	case "up":
		to = max(0, at-1)
	case "down":
		to = min(len(positions)-1, at+1)
	case "first":
		to = 0
	case "last":
		to = len(positions) - 1
	}
	if at == to {
		return
	}
	visible := make([]Bookmark, 0, len(positions))
	for _, pos := range positions {
		visible = append(visible, xs[pos])
	}
	item := visible[at]
	visible = append(visible[:at], visible[at+1:]...)
	visible = slices.Insert(visible, to, item)
	for n, pos := range positions {
		xs[pos] = visible[n]
	}
	a.prefs.Stars[s.repo.Identity()] = xs
	o := sidebarOrder{Order: "自定义顺序"}
	a.saveGroupOrder(s, "收藏", &o)
}

// Keep the stored sort and legacy command IDs compatible while allowing
// the default order and folder priority to be changed independently.
func sidebarBaseOrder(value string) string {
	if sidebarSortRecent(normalizedSidebarSort(value)) {
		return "recent"
	}
	return "name"
}

func updatedSidebarSort(current, order string, foldersFirst *bool) (string, bool) {
	folders := sidebarFoldersFirst(current)
	switch order {
	case "":
		order = sidebarBaseOrder(current)
	case "name", "recent":
	case "folders-name", "folders-recent":
		order = strings.TrimPrefix(order, "folders-")
		folders = true
	default:
		return "", false
	}
	if foldersFirst != nil {
		folders = *foldersFirst
	}
	label := "名称"
	if order == "recent" {
		label = "最近提交"
	}
	if folders {
		label = "文件夹优先 · " + label
	}
	return label, true
}

func normalizedSidebarSort(value string) string {
	if slices.Contains([]string{"名称", "最近提交", "文件夹优先 · 名称", "文件夹优先 · 最近提交"}, value) {
		return value
	}
	return "名称"
}
