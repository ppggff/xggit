package app

import (
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
)

type UIFavoriteState struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Path   string `json:"path,omitempty"`
	Name   string `json:"name"`
	Index  int    `json:"index"`
}
type UIFavoritesState struct {
	Count   int               `json:"count"`
	Key     string            `json:"key"`
	Items   []UIFavoriteState `json:"items"`
	Omitted int               `json:"omitted"`
}
type UISidebarGroupState struct {
	ID           string   `json:"id"`
	Order        string   `json:"order"`
	Override     bool     `json:"override"`
	FoldersFirst bool     `json:"foldersFirst"`
	StarredFirst bool     `json:"starredFirst"`
	Orders       []string `json:"orders"`
}
type UISidebarPreferences struct {
	Order         string                `json:"order"`
	FoldersFirst  bool                  `json:"foldersFirst"`
	Sort          string                `json:"sort"`
	Mode          string                `json:"mode"`
	Key           string                `json:"key"`
	Groups        []UISidebarGroupState `json:"groups"`
	GroupCount    int                   `json:"groupCount"`
	GroupsOmitted int                   `json:"groupsOmitted"`
}

func (a *App) favoritesState(s *session) *UIFavoritesState {
	xs := a.prefs.Stars[s.repo.Identity()]
	v := &UIFavoritesState{Count: len(xs), Key: cmdkernel.Key(xs), Items: make([]UIFavoriteState, 0, min(128, len(xs)))}
	for i, b := range xs {
		if i == 128 {
			break
		}
		v.Items = append(v.Items, UIFavoriteState{Kind: b.Kind, Target: b.Target, Path: b.Path, Name: b.Label, Index: i})
	}
	v.Omitted = v.Count - len(v.Items)
	return v
}
func sidebarPreferencesState(s *session) *UISidebarPreferences {
	return sidebarPreferencesForRemotes(s, s.referenceLookup().remoteGroups)
}
func sidebarPreferencesForRemotes(s *session, remote []string) *UISidebarPreferences {
	summary := sidebarSummary(s, "")
	v := &UISidebarPreferences{Sort: summary.Sort, Order: summary.Order, FoldersFirst: summary.FoldersFirst, Mode: summary.Mode, Key: summary.Key}
	// Use one list for defaults, live remotes and saved overrides. An
	// override can name a remote that no longer appears in the refs.
	fixed := [...]string{"favorites", "recent", "worktrees", "branches", "tags", "submodules"}
	orders := s.current().sidebar.Orders()
	keys := make([]string, 0, len(fixed)+len(remote)+len(orders))
	keys = append(keys, fixed[:]...)
	keys = append(keys, remote...)
	for group := range orders {
		if id := sidebarGroupID(group); id != "" {
			keys = append(keys, id)
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	v.GroupCount = len(keys)
	v.Groups = make([]UISidebarGroupState, 0, min(128, len(keys)))
	for i, id := range keys {
		if i == 128 {
			break
		}
		group := sidebarGroupName(id)
		o := groupOrder(s, group)
		_, override := orders[group]
		// groupOrders returns a fresh slice of names. Convert the names
		// to their command IDs in this result's own storage.
		choices := groupOrders(group)
		if choices == nil {
			choices = []string{}
		}
		for j, choice := range choices {
			choices[j] = sidebarOrderID(choice)
		}
		entry := UISidebarGroupState{ID: id, Order: sidebarOrderID(o.Order), Override: override, FoldersFirst: o.FoldersFirst, StarredFirst: o.StarredFirst, Orders: choices}
		v.Groups = append(v.Groups, entry)
	}
	v.GroupsOmitted = v.GroupCount - len(v.Groups)
	return v
}

// Form candidates follow its chosen owner, including a background repository.
func (a *App) preferencePanelOwner() *session {
	if a.commands.panel.id == "sidebar.configure" {
		return a.panelOwnerContext()
	}
	key := a.commands.panel.values["repository"]
	if key == "" {
		return a.current()
	}
	var owner *session
	for _, s := range a.sessions.All() {
		if a.catalogSessionMatches(s, key) {
			if owner != nil {
				return nil
			}
			owner = s
		}
	}
	return owner
}

// Avoid submitting hidden target/checkbox drafts as unrelated mutations.
func repositoryPreferenceFormField(id, key string, values map[string]string) bool {
	if (id == "favorite.set" || id == "favorite.move") && key == "path" {
		return values["kind"] == "file" || values["kind"] == "blame"
	}
	if id == "search.record.manage" && key == "target" {
		return values["mode"] != "clear-recent"
	}
	if id != "sidebar.configure" {
		return true
	}
	group := sidebarGroupName(values["group"])
	if key == "repository" || key == "group" {
		return true
	}
	if group == "" {
		return key == "query" || key == "mode" || key == "sort" || key == "foldersFirst"
	}
	if key == "reset" {
		return true
	}
	if values["reset"] == "true" {
		return false
	}
	if key == "sort" {
		return true
	}
	if key == "foldersFirst" {
		return group == "BRANCHES" || strings.HasPrefix(group, "REMOTE / ")
	}
	if key == "starredFirst" {
		return refSortGroup(group) || group == "最近"
	}
	return false
}
