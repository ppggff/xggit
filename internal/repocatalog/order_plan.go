package repocatalog

import (
	"fmt"
	"sort"
	"strings"
)

// PlanVisibleMove returns an independent catalog candidate. Hidden entries keep
// their positions; only the requested entry and its visible neighbor exchange.
// The owner persists this candidate with its original revision before publishing.
func PlanVisibleMove(c Catalog, key, direction string, visible []string) (Catalog, error) {
	if c.Sort != "custom" {
		return Catalog{}, fmt.Errorf("请先选择自定义顺序")
	}
	if direction != "up" && direction != "down" {
		return Catalog{}, fmt.Errorf("未知仓库移动方向")
	}
	ref, entry, _, err := c.Lookup(key)
	if err != nil {
		return Catalog{}, err
	}
	ids := make([]string, 0, len(visible))
	seen := map[string]bool{}
	for _, id := range visible {
		e, ok := c.Entries[id]
		if !ok || seen[id] {
			return Catalog{}, fmt.Errorf("仓库排序已变化")
		}
		seen[id] = true
		if e.Group == entry.Group {
			ids = append(ids, id)
		}
	}
	index := -1
	for i, id := range ids {
		if id == ref.EntryID {
			index = i
			break
		}
	}
	next := index - 1
	if direction == "down" {
		next = index + 1
	}
	if index < 0 || next < 0 || next >= len(ids) {
		return Catalog{}, fmt.Errorf("已在可见分组首尾")
	}
	group := make([]Entry, 0)
	for _, e := range c.Entries {
		if e.Group == entry.Group {
			group = append(group, e)
		}
	}
	sort.Slice(group, func(i, j int) bool {
		if group[i].Order != group[j].Order {
			return group[i].Order < group[j].Order
		}
		a, b := strings.ToLower(group[i].Name), strings.ToLower(group[j].Name)
		if a != b {
			return a < b
		}
		return group[i].ID < group[j].ID
	})
	first, second := -1, -1
	for i, e := range group {
		if e.ID == ref.EntryID {
			first = i
		}
		if e.ID == ids[next] {
			second = i
		}
	}
	if first < 0 || second < 0 {
		return Catalog{}, fmt.Errorf("仓库排序已变化")
	}
	group[first], group[second] = group[second], group[first]
	out := c.Clone()
	for i, e := range group {
		owned := out.Entries[e.ID]
		owned.Order = i
		out.Entries[e.ID] = owned
	}
	return out, nil
}
