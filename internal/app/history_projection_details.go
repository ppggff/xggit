package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/historyview"
)

func (a *App) historyDetails(f *historyFrame, c *ui.Context, v *historyview.Values, palette historyLanePalette) {
	s, p := f.owner, f.page
	var refs *navigationReferences
	for _, condition := range historyConditions(s, p, c.Locale()) {
		if condition.key == "text" && p.query.Kind == "组合" {
			f.termChips(v, p.query.Terms(), false)
			continue
		}
		remove := f.control(f.tr("移除筛选条件：")+condition.label, "close", "history.condition.remove", cmdexec.Args{Target: condition.key}, false, false)
		menus := []historyview.MenuItem{f.item(f.tr("复制条件"), "clipboard.copy", cmdexec.Args{Kind: "condition", Target: condition.key}, false, false), f.item(f.tr("移除此条件"), "history.condition.remove", cmdexec.Args{Target: condition.key}, false, false)}
		if target := conditionReference(condition); target != "" {
			// References are the page scope, shown by the sidebar, not a condition.
			if refs == nil {
				refs = s.referenceLookup()
			}
			kind := "commit"
			if i, ok := refs.byName[target]; ok {
				kind = refs.refs[i].Kind
			}
			items := []historyview.MenuItem{f.item(f.tr("定位"), "history.locate", cmdexec.Args{Target: target}, false, false)}
			items = append(items, historyMenuValues(a.navigationReferenceMenu(f.plan, sideRow{Kind: kind, Target: target, Label: refLabel(target)}))...)
			items = append(append(items, historyview.MenuItem{Separator: true}), menus...)
			v.ScopeMenu = append(v.ScopeMenu, historyview.MenuItem{Label: condition.label, Children: items})
			continue
		}
		click := f.control(condition.label, "search", "search.input", cmdexec.Args{Target: condition.key}, false, false)
		v.Conditions = append(v.Conditions, historyview.Condition{IsPath: condition.key == "path", Key: click.Key, Label: condition.label, Accessible: condition.label, Tooltip: condition.label, Icon: "search", Remove: remove, Alternative: strings.HasPrefix(condition.key, "filter:"), Applied: condition.key == "text" && !v.LocateMode && !v.LocalSearch && p.query.Kind == p.draft.Kind() && p.query.Text == v.Query.Value && p.query.Regexp == p.draft.Regexp(), Menu: menus})
	}
	if len(v.Conditions) > 0 {
		v.ClearConditions = f.control(f.tr("全部清除"), "", "history.filters.clear", cmdexec.Args{}, false, false)
		v.ClearConditions.Tooltip = f.tr("清除全部过滤条件，保留历史范围")
	}
	for _, field := range []struct{ name, value, label string }{{"path", p.draft.Filter().Path, "清除路径过滤"}, {"since", p.draft.Filter().Since, "清除起始日期"}, {"until", p.draft.Filter().Until, "清除结束日期"}, {"search-records", p.searchRecords.filter, "清除搜索记录过滤"}} {
		if field.value != "" {
			v.ClearFields = append(v.ClearFields, historyview.NamedControl{Name: field.name, Control: f.control(f.tr(field.label), "close", "search.input", cmdexec.Args{Target: field.name, Query: cmdexec.Text("")}, false, false)})
		}
	}
	records := slices.Clone(a.prefs.Searches[recordKey(p.repo)])
	for _, starred := range []bool{true, false} {
		for _, record := range records {
			detail := recordScope(record, c.Locale())
			if record.Starred != starred || !strings.Contains(strings.ToLower(f.tr(searchKindLabel(record.Query.Kind))+" "+record.Query.Kind+" "+record.Query.SearchLabel()+" "+detail), strings.ToLower(p.searchRecords.filter)) {
				continue
			}
			mode, label := "star", "收藏搜索"
			if record.Starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			v.RecordsList = append(v.RecordsList, historyview.Record{Key: record.ID, Title: f.tr(searchKindLabel(record.Query.Kind)) + " · " + record.Query.SearchLabel(), Detail: detail, Tooltip: detail, Replay: f.control(f.tr("执行搜索：")+record.Query.SearchLabel(), "", "search.replay", cmdexec.Args{Target: record.ID}, false, false), Star: f.control(f.tr(label), "star", "search.record.manage", cmdexec.Args{Target: record.ID, Mode: mode}, false, record.Starred), Delete: f.control(f.tr("删除搜索记录"), "trash", "search.record.manage", cmdexec.Args{Target: record.ID, Mode: "delete"}, false, false)})
		}
	}
	count := 0
	for _, record := range records {
		if !record.Starred {
			count++
		}
	}
	v.RecordsClear = f.control(fmt.Sprintf("%s (%d)", f.tr("清除未收藏记录"), count), "", "search.record.manage", cmdexec.Args{Mode: "clear-recent"}, count == 0, false)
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
