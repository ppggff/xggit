package sidebar

import (
	"maps"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
)

// The groups with an order of their own. A remote has one group for itself.
// These names, those of the modes and those of the orders are saved.
const (
	Favorites  = "收藏"
	Recent     = "最近"
	Worktrees  = "WORKTREES"
	Branches   = "BRANCHES"
	Tags       = "TAGS"
	Submodules = "SUBMODULES · 工作区 HEAD"

	remote = "REMOTE / "
)

// What the sidebar shows of the references.
const (
	All        = "全部"
	References = "仅引用"
	Selected   = "选定引用"
	Hidden     = "隐藏的"
)

// Orders of a group.
const (
	Custom       = "自定义顺序"
	Unsorted     = "默认顺序"
	ByName       = "名称"
	ByKind       = "类型"
	ByPath       = "路径"
	ByVisit      = "最近访问"
	ByCommit     = "最近提交"
	ByUpdate     = "最近更新"
	CurrentFirst = "当前工作区优先"
)

const foldersFirst = "文件夹优先"

func isRemote(group string) bool { return strings.HasPrefix(group, remote) }

// HoldsReferences reports the groups of branches and tags.
func HoldsReferences(group string) bool {
	return group == Branches || group == Tags || isRemote(group)
}

// HoldsFolders reports the groups that can list folders before the rest.
func HoldsFolders(group string) bool { return group == Branches || isRemote(group) }

// RanksFavorites reports the groups that can list favorites before the rest.
func RanksFavorites(group string) bool { return HoldsReferences(group) || group == Recent }

// Choices lists the orders that a group can have.
func Choices(group string) []string { return appendChoices(nil, group) }

func appendChoices(out []string, group string) []string {
	switch group {
	case Favorites:
		return append(out, Custom, ByName, ByKind, ByVisit)
	case Recent:
		return append(out, ByVisit, ByName, ByKind)
	case Worktrees:
		return append(out, Unsorted, ByName, ByPath, CurrentFirst)
	case Tags:
		return append(out, ByName, ByUpdate)
	case Submodules:
		return append(out, ByPath, ByName)
	}
	if HoldsReferences(group) {
		return append(out, ByName, ByCommit)
	}
	return out
}

// Group is how a group is sorted: its own order, or the one it follows.
func (s State) Group(group string) Order {
	if v, ok := s.orders[group]; ok && slices.Contains(Choices(group), v.Order) {
		return v
	}
	switch group {
	case Favorites:
		return Order{Order: Custom}
	case Recent:
		return Order{Order: ByVisit}
	case Worktrees:
		return Order{Order: Unsorted}
	case Submodules:
		return Order{Order: ByPath}
	}
	order := ByName
	if strings.HasSuffix(s.sort, ByCommit) {
		order = ByCommit
		if group == Tags {
			order = ByUpdate
		}
	}
	return Order{Order: order, FoldersFirst: s.FoldersFirst()}
}

// The first mode is the fallback for a missing or unknown saved name.
type modeChoice struct{ id, label string }

func modes() []modeChoice {
	return []modeChoice{{"all", All}, {"references", References}, {"selected", Selected}, {"hidden", Hidden}}
}

func (s State) modeChoice() modeChoice {
	choices := modes()
	for _, choice := range choices {
		if choice.label == s.mode {
			return choice
		}
	}
	return choices[0]
}

// Scope returns the saved name, ModeID its stable command value.
func (s State) Scope() string  { return s.modeChoice().label }
func (s State) ModeID() string { return s.modeChoice().id }

func modeFor(id string) (string, bool) {
	for _, choice := range modes() {
		if choice.id == id {
			return choice.label, true
		}
	}
	return "", false
}

func baseOrders() []string { return []string{ByName, ByCommit} }

func baseOrderOf(id string) (name string, first, ok bool) {
	id, first = strings.CutPrefix(id, "folders-")
	name, ok = orderOf(baseOrders(), id)
	return name, first, ok
}

const folderPrefix = foldersFirst + " · "

// FoldersFirst reports whether groups without an order of their own list
// folders before the rest.
func (s State) FoldersFirst() bool { return strings.HasPrefix(s.sort, foldersFirst) }

func (s State) BaseOrder() string {
	return OrderID(strings.TrimPrefix(KnownSort(s.sort), folderPrefix))
}

// KnownSort accepts a saved order with or without the folder prefix.
func KnownSort(value string) string {
	if slices.Contains(baseOrders(), strings.TrimPrefix(value, folderPrefix)) {
		return value
	}
	return ByName
}

// sorted keeps the legacy command IDs that included the folder flag.
func (s State) sorted(order string, folders *bool) (State, bool) {
	first := s.FoldersFirst()
	if order == "" {
		order = s.BaseOrder()
	}
	name, prefixed, ok := baseOrderOf(order)
	if !ok {
		return s, false
	}
	first = first || prefixed
	if folders != nil {
		first = *folders
	}
	if first {
		name = folderPrefix + name
	}
	return s.WithSort(name), true
}

func (s State) sortID() string {
	if s.WithSort(KnownSort(s.sort)).FoldersFirst() {
		return "folders-" + s.BaseOrder()
	}
	return s.BaseOrder()
}

var groups = map[string]string{"favorites": Favorites, "recent": Recent, "worktrees": Worktrees, "branches": Branches, "tags": Tags, "submodules": Submodules}

// Only fixed group names are shared. Every public report owns its rows
// and order choices. Dynamic remote IDs are merged and sorted on demand.
var fixedGroupIDs = slices.Sorted(maps.Keys(groups))

// GroupID is the command ID of a group, or "" when it has no order.
func GroupID(group string) string {
	if isRemote(group) {
		return "remote:" + strings.TrimPrefix(group, remote)
	}
	for id, name := range groups {
		if name == group {
			return id
		}
	}
	return ""
}

// GroupName is the group with a command ID, or "".
func GroupName(id string) string {
	if name, ok := strings.CutPrefix(id, "remote:"); ok && name != "" {
		return remote + name
	}
	return groups[id]
}

// OrderID is the command ID of an order.
func OrderID(order string) string {
	switch order {
	case Custom:
		return "custom"
	case Unsorted:
		return "default"
	case ByName:
		return "name"
	case ByKind:
		return "type"
	case ByPath:
		return "path"
	case ByVisit, ByCommit, ByUpdate:
		return "recent"
	case CurrentFirst:
		return "current"
	}
	return ""
}

// Summary is how a sidebar, or one of its groups, looks in receipts.
type Summary struct {
	Sort         string `json:"sort"`
	Mode         string `json:"mode"`
	FilterKey    string `json:"filterKey"`
	FilterBytes  int    `json:"filterBytes"`
	Group        string `json:"group,omitempty"`
	Order        string `json:"order,omitempty"`
	Override     bool   `json:"override"`
	FoldersFirst bool   `json:"foldersFirst"`
	StarredFirst bool   `json:"starredFirst"`
	Key          string `json:"key"`
}

var PreferencesFact = cmdkernel.NewFact[Summary](260, "sidebar")

func Describe(s State, group string) *Summary {
	v := &Summary{Sort: s.sortID(), Order: s.BaseOrder(), FoldersFirst: s.FoldersFirst(), Mode: s.ModeID(), FilterBytes: len(s.filter), FilterKey: cmdkernel.Key(s.filter), Group: GroupID(group)}
	if group != "" {
		o := s.Group(group)
		_, v.Override = s.orders[group]
		v.Order, v.FoldersFirst, v.StarredFirst = OrderID(o.Order), o.FoldersFirst, o.StarredFirst
	}
	v.Key = cmdkernel.Key(struct {
		Filter, Sort, Mode string
		Groups             map[string]Order
		Filtered           map[string]bool
	}{s.filter, KnownSort(s.sort), s.Scope(), s.orders, s.filterCollapsed})
	return v
}

// GroupReport is one group in ui.state.
type GroupReport struct {
	ID           string   `json:"id"`
	Order        string   `json:"order"`
	Override     bool     `json:"override"`
	FoldersFirst bool     `json:"foldersFirst"`
	StarredFirst bool     `json:"starredFirst"`
	Orders       []string `json:"orders"`
}

// Report is how a sidebar looks in ui.state.
type Report struct {
	Order         string        `json:"order"`
	FoldersFirst  bool          `json:"foldersFirst"`
	Sort          string        `json:"sort"`
	Mode          string        `json:"mode"`
	Key           string        `json:"key"`
	Groups        []GroupReport `json:"groups"`
	GroupCount    int           `json:"groupCount"`
	GroupsOmitted int           `json:"groupsOmitted"`
}

const reported = 128

// NewReport lists the groups that can have an order: the fixed ones, those of
// the remotes with these IDs, and those with an order that is saved for a
// remote no longer there.
func NewReport(s State, remotes []string) *Report {
	summary := Describe(s, "")
	v := &Report{Sort: summary.Sort, Order: summary.Order, FoldersFirst: summary.FoldersFirst, Mode: summary.Mode, Key: summary.Key}
	ids := fixedGroupIDs
	if len(remotes) != 0 || len(s.orders) != 0 {
		ids = make([]string, 0, len(remotes)+len(groups)+len(s.orders))
		ids = append(ids, fixedGroupIDs...)
		ids = append(ids, remotes...)
		for group := range s.orders {
			if id := GroupID(group); id != "" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
	}
	v.GroupCount = len(ids)
	ids = ids[:min(reported, len(ids))]
	v.Groups = make([]GroupReport, 0, len(ids))
	// Most groups offer two choices. The fixed ones need a few more.
	// Clip each row to its length so an append cannot change a neighbor.
	choices := make([]string, 0, 2*len(ids)+len(groups))
	for _, id := range ids {
		group := GroupName(id)
		o := s.Group(group)
		_, override := s.orders[group]
		start := len(choices)
		choices = appendChoices(choices, group)
		orders := choices[start:len(choices):len(choices)]
		for i, choice := range orders {
			orders[i] = OrderID(choice)
		}
		v.Groups = append(v.Groups, GroupReport{ID: id, Order: OrderID(o.Order), Override: override, FoldersFirst: o.FoldersFirst, StarredFirst: o.StarredFirst, Orders: orders})
	}
	v.GroupsOmitted = v.GroupCount - len(v.Groups)
	return v
}
