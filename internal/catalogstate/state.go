// Package catalogstate prepares management panel intentions from detached data.
// It has no storage, repository, UI, or execution authority.
package catalogstate

import (
	"fmt"
	"sort"
	"strings"
)

type State struct {
	Section, ProfileSelected string
	Open                     bool
	Query, Mode, Selected    string
}
type Intent struct {
	ID                             string
	Visible                        bool
	Query                          string
	SetQuery                       bool
	Mode, Repository, Kind, Target string
}
type Plan struct {
	After   State
	Changed bool
}

func Prepare(before State, in Intent) (Plan, error) {
	after := before
	switch in.ID {
	case "catalog.open":
		after.Open = in.Visible
		if in.Visible && after.Selected == "" {
			after.Selected = "new"
		}
	case "catalog.filter":
		if in.SetQuery {
			after.Query = in.Query
		}
		if in.Mode != "" {
			switch in.Mode {
			case "normal", "archived", "all", "favorites":
				after.Mode = in.Mode
			default:
				return Plan{}, fmt.Errorf("未知仓库范围")
			}
		}
	case "catalog.select":
		if in.Repository == "" {
			return Plan{}, fmt.Errorf("请选择仓库条目")
		}
		if in.Mode != "" {
			if in.Mode != "repositories" {
				return Plan{}, fmt.Errorf("选择仓库时管理区域无效")
			}
			after.Section = in.Mode
		}
		after.Selected = in.Repository
	case "catalog.section":
		switch in.Mode {
		case "repositories", "connections", "executions":
			after.Section = in.Mode
		default:
			return Plan{}, fmt.Errorf("未知管理区域")
		}
	case "catalog.profile.select":
		if in.Kind != "connection" && in.Kind != "execution" {
			return Plan{}, fmt.Errorf("未知配置类型")
		}
		if in.Target == "" {
			return Plan{}, fmt.Errorf("请选择配置")
		}
		after.ProfileSelected = in.Kind + "/" + in.Target
	default:
		return Plan{}, fmt.Errorf("未知管理面板命令")
	}
	return Plan{After: after, Changed: after != before}, nil
}

// Entry is a search/order projection, not a writable catalog source/profile.
// Sorting returns IDs and never lends maps or pointers from an owning catalog.
type Entry struct {
	ID, Name, Group, Location string
	Favorite, Archived        bool
	Order                     int
	LastOpened                int64
}

func Visible(entries []Entry, query, mode, order string) []string {
	query = strings.ToLower(query)
	visible := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if mode == "archived" && !e.Archived || mode != "archived" && mode != "all" && e.Archived || mode == "favorites" && !e.Favorite {
			continue
		}
		if strings.Contains(strings.ToLower(e.Name+"\n"+e.Group+"\n"+e.Location), query) {
			visible = append(visible, e)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool {
		x, y := visible[i], visible[j]
		switch order {
		case "name":
		case "custom":
			if x.Group != y.Group {
				return x.Group < y.Group
			}
			if x.Order != y.Order {
				return x.Order < y.Order
			}
		default:
			if x.LastOpened != y.LastOpened {
				return x.LastOpened > y.LastOpened
			}
		}
		if strings.ToLower(x.Name) != strings.ToLower(y.Name) {
			return strings.ToLower(x.Name) < strings.ToLower(y.Name)
		}
		return x.ID < y.ID
	})
	ids := make([]string, len(visible))
	for i, e := range visible {
		ids[i] = e.ID
	}
	return ids
}

// Input fields have one suffix after their owner prefix. A nested repository
// pathname may share that prefix, but belongs to a different component owner.
func RemapInputKey(key, from, to string) string {
	if !strings.HasPrefix(key, from) {
		return key
	}
	field := strings.TrimPrefix(key, from)
	if field == "" || strings.Contains(field, "/") {
		return key
	}
	return to + field
}
