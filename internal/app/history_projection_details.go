package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"xggit/internal/historyview"
)

func (a *App) historyDetails(f *historyFrame, c *ui.Context, v *historyview.Values, palette historyLanePalette) {
	s, p := f.owner, f.page
	var refs *navigationReferences
	for _, condition := range historyConditions(s, p, c.Locale()) {
		if condition.key == "text" && p.query.Kind == "组合" {
			first := len(v.Conditions)
			f.termChips(v, p.query.Terms(), false)
			for _, chip := range v.Conditions[first:] {
				v.FilterMenu = append(v.FilterMenu, historyview.MenuItem{Key: chip.Remove.Key, Label: chip.Remove.Label, Disabled: chip.Remove.Disabled})
			}
			continue
		}
		target := conditionReference(condition)
		icon, label, tip := "search", condition.label, condition.label
		var menus []historyview.MenuItem
		var laneColor ui.Color
		clickID := "search.input"
		args := uiCommandArgs{Target: condition.key}
		if target != "" {
			icon = "branch"
			if strings.HasPrefix(target, "refs/tags/") {
				icon = "tag"
			}
			if strings.HasPrefix(target, "refs/remotes/") {
				icon = "remote"
			}
			label = condition.label
			tip = target
			kind := "commit"
			if refs == nil {
				refs = s.referenceLookup()
			}
			if i, ok := refs.byName[target]; ok {
				ref := refs.refs[i]
				kind = ref.Kind
				if strings.HasPrefix(target, "refs/heads/") || strings.HasPrefix(target, "refs/remotes/") {
					key := ref.OID
					if row, ok := historyProjection(p).index.Lookup(ref.OID); ok {
						key = p.graph.Rows[row].ColorKey()
					}
					laneColor = palette.color(key)
				}
			}
			menus = historyMenuValues(a.navigationReferenceMenu(f.plan, sideRow{Kind: kind, Target: target, Label: refLabel(target)}))
			clickID = "history.locate"
			args.Target = target
		}
		click := f.control(condition.label, icon, clickID, args, false, false)
		remove := f.control(f.tr("移除筛选条件：")+condition.label, "close", "history.condition.remove", uiCommandArgs{Target: condition.key}, false, false)
		menus = append(menus, historyview.MenuItem{Separator: true}, f.item(f.tr("复制条件"), "clipboard.copy", uiCommandArgs{Kind: "condition", Target: condition.key}, false, false), f.item(f.tr("移除此条件"), "history.condition.remove", uiCommandArgs{Target: condition.key}, false, false))
		v.Conditions = append(v.Conditions, historyview.Condition{IsPath: condition.key == "path", Key: click.Key, Label: label, Accessible: condition.label, Tooltip: tip, Icon: icon, LaneColor: laneColor, Remove: remove, Alternative: strings.HasPrefix(condition.key, "filter:"), Applied: condition.key == "text" && !v.LocateMode && !v.LocalSearch && p.query.Kind == p.queryKind && p.query.Text == v.Query.Value && p.query.Regexp == p.searchRegexp, Menu: menus})
		v.FilterMenu = append(v.FilterMenu, f.item(f.tr("移除 · ")+condition.label, "history.condition.remove", uiCommandArgs{Target: condition.key}, false, false))
	}
	if len(v.Conditions) > 0 {
		v.Filters.Label = fmt.Sprintf(f.tr("条件 · %d"), len(v.Conditions))
		label := f.tr("收起已应用条件")
		if p.conditionsHidden {
			label = f.tr("展开已应用条件")
		}
		if len(v.Conditions) > 1 || !v.Conditions[0].Applied {
			v.FilterMenu = append(v.FilterMenu, f.item(label, "layout.panel", uiCommandArgs{Panel: "conditions", Visible: uiBool(p.conditionsHidden)}, false, false))
		}
		v.FilterMenu = append(v.FilterMenu, historyview.MenuItem{Separator: true}, f.item(f.tr("清除以上条件"), "history.condition.remove", uiCommandArgs{Target: "all"}, false, false), historyview.MenuItem{Separator: true}, f.item(f.tr("路径与日期…"), "layout.panel", uiCommandArgs{Panel: "filters", Visible: uiBool(!p.filtersOpen)}, false, false))
	}
	for _, field := range []struct{ name, value, label string }{{"path", p.filterDraft.Path, "清除路径过滤"}, {"since", p.filterDraft.Since, "清除起始日期"}, {"until", p.filterDraft.Until, "清除结束日期"}, {"search-records", p.searchRecords.filter, "清除搜索记录过滤"}} {
		if field.value != "" {
			v.ClearFields = append(v.ClearFields, historyview.NamedControl{Name: field.name, Control: f.control(f.tr(field.label), "close", "search.input", uiCommandArgs{Target: field.name, Query: uiText("")}, false, false)})
		}
	}
	records := slices.Clone(a.prefs.Searches[recordKey(p.repo)])
	for _, starred := range []bool{true, false} {
		for _, record := range records {
			detail := recordScope(record, c.Locale())
			if record.Starred != starred || !strings.Contains(strings.ToLower(f.tr(record.Query.Kind)+" "+record.Query.Kind+" "+record.Query.SearchLabel()+" "+detail), strings.ToLower(p.searchRecords.filter)) {
				continue
			}
			mode, label := "star", "收藏搜索"
			if record.Starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			v.RecordsList = append(v.RecordsList, historyview.Record{Key: record.ID, Title: f.tr(record.Query.Kind) + " · " + record.Query.SearchLabel(), Detail: detail, Tooltip: detail, Replay: f.control(f.tr("执行搜索：")+record.Query.SearchLabel(), "", "search.replay", uiCommandArgs{Target: record.ID}, false, false), Star: f.control(f.tr(label), "star", "search.record.manage", uiCommandArgs{Target: record.ID, Mode: mode}, false, record.Starred), Delete: f.control(f.tr("删除搜索记录"), "trash", "search.record.manage", uiCommandArgs{Target: record.ID, Mode: "delete"}, false, false)})
		}
	}
	count := 0
	for _, record := range records {
		if !record.Starred {
			count++
		}
	}
	v.RecordsClear = f.control(fmt.Sprintf("%s (%d)", f.tr("清除未收藏记录"), count), "", "search.record.manage", uiCommandArgs{Mode: "clear-recent"}, count == 0, false)
}
func (a *App) historyBadgeValues(c *ui.Context, values []refBadge) []historyview.Badge {
	out := make([]historyview.Badge, 0, len(values))
	for _, badge := range values {
		kind := badge.kind
		if badge.upstream != "" {
			kind = "tracking"
		}
		bg, fg := badgeColors(kind)
		if !c.Theme().Dark {
			bg, fg = lightBadgeColors(kind)
		}
		out = append(out, historyview.Badge{Key: badge.historyKey(), Label: badgeLabel(badge), Icon: map[string]string{"tag": "tag", "branch": "branch", "remote": "remote"}[kind], Tooltip: badgeDescription(badge, c.Locale()), Background: a.themeColor("ref."+kind+".background", bg), Color: a.themeColor("ref."+kind+".text", fg)})
	}
	return out
}
