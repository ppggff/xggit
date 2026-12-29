package history

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func (controls Controls) Conditions(v *historyview.Values, timeline State, kind pagekind.Kind, recordFilter string, reference func(string) []navigationview.MenuItem) {
	for _, condition := range timeline.PageFilters(kind, controls.Text) {
		if condition.Key == "text" && timeline.Criteria().Kind == "组合" {
			controls.TermChips(timeline, v, timeline.Terms(), false)
			continue
		}
		remove := controls.Control(controls.Text("移除筛选条件：")+condition.Label, "close", "history.condition.remove", MenuInput{Target: condition.Key}, false, false)
		menus := []historyview.MenuItem{controls.Item(controls.Text("复制条件"), "clipboard.copy", MenuInput{Kind: "condition", Target: condition.Key}, false, false), controls.Item(controls.Text("移除此条件"), "history.condition.remove", MenuInput{Target: condition.Key}, false, false)}
		if target := condition.Reference(); target != "" {
			items := []historyview.MenuItem{controls.Item(controls.Text("定位"), "history.locate", MenuInput{Target: target}, false, false)}
			items = append(items, MenuValues(reference(target))...)
			items = append(append(items, historyview.MenuItem{Separator: true}), menus...)
			v.ScopeMenu = append(v.ScopeMenu, historyview.MenuItem{Label: condition.Label, Children: items})
			continue
		}
		click := controls.Control(condition.Label, "search", "search.input", MenuInput{Target: condition.Key}, false, false)
		v.Conditions = append(v.Conditions, historyview.Condition{IsPath: condition.Key == "path", Key: click.Key, Label: condition.Label, Accessible: condition.Label, Tooltip: condition.Label, Icon: "search", Remove: remove, Alternative: strings.HasPrefix(condition.Key, "filter:"), Applied: condition.Key == "text" && !v.LocateMode && !v.LocalSearch && timeline.Criteria().Kind == timeline.Draft().Kind() && timeline.Criteria().Text == v.Query.Value && timeline.Criteria().Regexp == timeline.Draft().Regexp(), Menu: menus})
	}
	if len(v.Conditions) > 0 {
		v.ClearConditions = controls.Control(controls.Text("全部清除"), "", "history.filters.clear", MenuInput{}, false, false)
		v.ClearConditions.Tooltip = controls.Text("清除全部过滤条件，保留历史范围")
	}
	for _, field := range []struct{ name, value, label string }{{"path", timeline.Draft().Filter().Path, "清除路径过滤"}, {"since", timeline.Draft().Filter().Since, "清除起始日期"}, {"until", timeline.Draft().Filter().Until, "清除结束日期"}, {"search-records", recordFilter, "清除搜索记录过滤"}} {
		if field.value != "" {
			v.ClearFields = append(v.ClearFields, historyview.NamedControl{Name: field.name, Control: controls.Control(controls.Text(field.label), "close", "search.input", MenuInput{Target: field.name, Query: cmdexec.Text("")}, false, false)})
		}
	}

}

// RecentSearch is the small read-only part of a search record shown on a
// history page. The search feature still owns the query and its persistence.
type RecentSearch struct {
	ID, Kind, Label, Detail string
	Starred                 bool
}

func (controls Controls) Records(v *historyview.Values, records []RecentSearch, filter string) {
	term := strings.ToLower(filter)
	for _, starred := range []bool{true, false} {
		for _, record := range records {
			detail := record.Detail
			if record.Starred != starred || !strings.Contains(strings.ToLower(controls.Text(gitread.SearchKindLabel(record.Kind))+" "+record.Kind+" "+record.Label+" "+detail), term) {
				continue
			}
			mode, label := "star", "收藏搜索"
			if record.Starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			v.RecordsList = append(v.RecordsList, historyview.Record{Key: record.ID, Title: controls.Text(gitread.SearchKindLabel(record.Kind)) + " · " + record.Label, Detail: detail, Tooltip: detail, Replay: controls.Control(controls.Text("执行搜索：")+record.Label, "", "search.replay", MenuInput{Target: record.ID}, false, false), Star: controls.Control(controls.Text(label), "star", "search.record.manage", MenuInput{Target: record.ID, Mode: mode}, false, record.Starred), Delete: controls.Control(controls.Text("删除搜索记录"), "trash", "search.record.manage", MenuInput{Target: record.ID, Mode: "delete"}, false, false)})
		}
	}
	count := 0
	for _, record := range records {
		if !record.Starred {
			count++
		}
	}
	v.RecordsClear = controls.Control(fmt.Sprintf("%s (%d)", controls.Text("清除未收藏记录"), count), "", "search.record.manage", MenuInput{Mode: "clear-recent"}, count == 0, false)
}

func BadgeValues(values []refname.Badge, text func(string) string, style func(string) historyview.Badge) []historyview.Badge {
	out := make([]historyview.Badge, 0, len(values))
	for _, badge := range values {
		kind := badge.Kind
		if badge.Upstream != "" {
			kind = "tracking"
		}
		colors := style(kind)
		out = append(out, historyview.Badge{Key: badge.Key(), Label: badge.Text(), Icon: map[string]string{"tag": "tag", "branch": "branch", "remote": "remote"}[kind], Tooltip: badge.Description(text), Background: colors.Background, Color: colors.Color})
	}
	return out
}
