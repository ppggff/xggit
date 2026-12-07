package app

import (
	"maps"
	"slices"
	"strings"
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
	Sort          string                `json:"sort"`
	Mode          string                `json:"mode"`
	Key           string                `json:"key"`
	Groups        []UISidebarGroupState `json:"groups"`
	GroupCount    int                   `json:"groupCount"`
	GroupsOmitted int                   `json:"groupsOmitted"`
}

func (a *App) favoritesState(s *session) *UIFavoritesState {
	xs := a.prefs.Stars[s.repo.Identity()]
	v := &UIFavoritesState{Count: len(xs), Key: preferenceKey(xs), Items: []UIFavoriteState{}}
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
	summary := sidebarSummary(s, "")
	v := &UISidebarPreferences{Sort: summary.Sort, Mode: summary.Mode, Key: summary.Key, Groups: []UISidebarGroupState{}}
	ids := map[string]bool{"favorites": true, "recent": true, "worktrees": true, "branches": true, "tags": true, "submodules": true}
	for _, group := range s.referenceLookup().remoteGroups {
		ids[group] = true
	}
	for group := range s.current().groupSort {
		if id := sidebarGroupID(group); id != "" {
			ids[id] = true
		}
	}
	keys := slices.Collect(maps.Keys(ids))
	slices.Sort(keys)
	v.GroupCount = len(keys)
	for i, id := range keys {
		if i == 128 {
			break
		}
		group := sidebarGroupName(id)
		o := groupOrder(s, group)
		_, override := s.current().groupSort[group]
		entry := UISidebarGroupState{ID: id, Order: sidebarOrderID(o.Order), Override: override, FoldersFirst: o.FoldersFirst, StarredFirst: o.StarredFirst, Orders: []string{}}
		for _, choice := range groupOrders(group) {
			entry.Orders = append(entry.Orders, sidebarOrderID(choice))
		}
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
		return key == "query" || key == "mode" || key == "sort"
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
